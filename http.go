package links

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
)

const defaultSessionCookieName = "laravel_links_session"

// SessionStore tracks password-unlocked short link sessions for net/http handlers.
type SessionStore interface {
	IsUnlocked(r *http.Request, sessionKey string) bool
	MarkUnlocked(w http.ResponseWriter, r *http.Request, sessionKey string)
}

// MemorySessionStore is a thread-safe cookie-backed in-memory SessionStore for standalone net/http servers.
type MemorySessionStore struct {
	mu         sync.RWMutex
	cookieName string
	sessions   map[string]map[string]bool
}

// NewMemorySessionStore constructs an empty MemorySessionStore.
func NewMemorySessionStore() *MemorySessionStore {
	return &MemorySessionStore{
		cookieName: defaultSessionCookieName,
		sessions:   make(map[string]map[string]bool),
	}
}

// IsUnlocked reports whether sessionKey is marked authorized for the request's session cookie.
func (s *MemorySessionStore) IsUnlocked(r *http.Request, sessionKey string) bool {
	c, err := r.Cookie(s.cookieName)
	if err != nil || c.Value == "" {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[c.Value][sessionKey]
}

// MarkUnlocked marks sessionKey authorized and sets a session cookie if absent.
func (s *MemorySessionStore) MarkUnlocked(w http.ResponseWriter, r *http.Request, sessionKey string) {
	var sid string
	if c, err := r.Cookie(s.cookieName); err == nil && c.Value != "" {
		sid = c.Value
	} else {
		sid = randomSessionID()
		http.SetCookie(w, &http.Cookie{
			Name:     s.cookieName,
			Value:    sid,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
	}
	s.mu.Lock()
	if s.sessions[sid] == nil {
		s.sessions[sid] = make(map[string]bool)
	}
	s.sessions[sid][sessionKey] = true
	s.mu.Unlock()
}

func randomSessionID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// HandlerOption customizes standard net/http redirect and verification handlers.
type HandlerOption func(*handlerConfig)

type handlerConfig struct {
	sessions       SessionStore
	tenantResolver func(*http.Request) *string
}

// WithSessionStore supplies a custom SessionStore for password-protected links.
func WithSessionStore(store SessionStore) HandlerOption {
	return func(h *handlerConfig) { h.sessions = store }
}

// WithTenantResolver extracts an optional tenant ID from each incoming HTTP request.
func WithTenantResolver(fn func(*http.Request) *string) HandlerOption {
	return func(h *handlerConfig) { h.tenantResolver = fn }
}

func buildHandlerConfig(opts ...HandlerOption) handlerConfig {
	cfg := handlerConfig{
		sessions: NewMemorySessionStore(),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.sessions == nil {
		cfg.sessions = NewMemorySessionStore()
	}
	return cfg
}

// RedirectHandler returns a standard net/http handler implementing SPEC.md section 2.
func RedirectHandler(engine *RedirectionEngine, opts ...HandlerOption) http.Handler {
	hcfg := buildHandlerConfig(opts...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slug := extractSlugFromRequest(r, engine.Config().Prefix, false)
		var tenantID *string
		if hcfg.tenantResolver != nil {
			tenantID = hcfg.tenantResolver(r)
		}

		cached, err := engine.ResolveBySlug(r.Context(), slug, tenantID)
		if err != nil {
			writeResolveError(w, err)
			return
		}

		unlocked := hcfg.sessions.IsUnlocked(r, engine.PasswordSessionKey(cached.UUID))
		destURL, err := engine.ResolveDestinationURL(cached, unlocked)
		if errors.Is(err, ErrPasswordRequired) {
			writeChallengeResponse(w, engine.Config().Prefix, slug, "")
			return
		}
		if err != nil {
			writeResolveError(w, err)
			return
		}

		engine.RecordClickAsync(BuildClickEventFromHTTP(cached, r, engine.Config()))

		if cached.HasPixels() {
			pixelsHTML, renderErr := engine.PixelRenderer().RenderAll(cached.Pixels)
			if renderErr == nil && pixelsHTML != "" {
				page, pageErr := RenderPixelBridgePage(destURL, pixelsHTML, engine.Config().PixelDelayMS)
				if pageErr == nil {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte(page))
					return
				}
			}
		}

		status := cached.RedirectType.Int()
		if status == 0 {
			status = engine.Config().DefaultRedirectType.Int()
		}
		http.Redirect(w, r, destURL, status)
	})
}

// VerifyPasswordHandler returns a standard net/http handler for POST /{prefix}/{slug}/verify.
func VerifyPasswordHandler(engine *RedirectionEngine, opts ...HandlerOption) http.Handler {
	hcfg := buildHandlerConfig(opts...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slug := extractSlugFromRequest(r, engine.Config().Prefix, true)
		var tenantID *string
		if hcfg.tenantResolver != nil {
			tenantID = hcfg.tenantResolver(r)
		}

		cached, err := engine.ResolveBySlug(r.Context(), slug, tenantID)
		if err != nil {
			writeResolveError(w, err)
			return
		}
		if !cached.IsActive() || cached.IsExpired() {
			http.Error(w, ErrLinkExpired.Error(), http.StatusGone)
			return
		}
		if cached.IsLimitReached() {
			http.Error(w, ErrLinkLimitReached.Error(), http.StatusGone)
			return
		}

		_ = r.ParseForm()
		password := r.FormValue("password")
		if err := engine.VerifyPassword(cached, password); err != nil {
			writeChallengeResponse(w, engine.Config().Prefix, slug, "Invalid password.")
			return
		}

		hcfg.sessions.MarkUnlocked(w, r, engine.PasswordSessionKey(cached.UUID))
		http.Redirect(w, r, buildRoutePath(engine.Config().Prefix, slug), http.StatusFound)
	})
}

// NewServeMux registers GET /{prefix}/{slug} and POST /{prefix}/{slug}/verify sharing one SessionStore.
func NewServeMux(engine *RedirectionEngine, opts ...HandlerOption) *http.ServeMux {
	hcfg := buildHandlerConfig(opts...)
	sharedOpts := []HandlerOption{WithSessionStore(hcfg.sessions)}
	if hcfg.tenantResolver != nil {
		sharedOpts = append(sharedOpts, WithTenantResolver(hcfg.tenantResolver))
	}

	prefix := strings.Trim(engine.Config().Prefix, "/")
	base := "/" + prefix
	if prefix == "" {
		base = ""
	}

	mux := http.NewServeMux()
	mux.Handle("GET "+base+"/{slug}", RedirectHandler(engine, sharedOpts...))
	mux.Handle("POST "+base+"/{slug}/verify", VerifyPasswordHandler(engine, sharedOpts...))
	return mux
}

func writeResolveError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrLinkNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, ErrLinkExpired), errors.Is(err, ErrLinkLimitReached):
		http.Error(w, err.Error(), http.StatusGone)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func writeChallengeResponse(w http.ResponseWriter, prefix, slug, errMsg string) {
	actionURL := buildRoutePath(prefix, slug) + "/verify"
	htmlOut, err := RenderPasswordChallengePage(slug, actionURL, errMsg)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(htmlOut))
}

func buildRoutePath(prefix, slug string) string {
	trimmed := strings.Trim(prefix, "/")
	if trimmed == "" {
		return "/" + slug
	}
	return "/" + trimmed + "/" + slug
}

func extractSlugFromRequest(r *http.Request, prefix string, verifySuffix bool) string {
	if s := r.PathValue("slug"); s != "" {
		return s
	}
	path := strings.Trim(r.URL.Path, "/")
	trimmedPrefix := strings.Trim(prefix, "/")
	if trimmedPrefix != "" && strings.HasPrefix(path, trimmedPrefix+"/") {
		path = strings.TrimPrefix(path, trimmedPrefix+"/")
	}
	if verifySuffix {
		path = strings.TrimSuffix(path, "/verify")
	}
	return path
}
