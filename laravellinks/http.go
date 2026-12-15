package laravellinks

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/web"

	links "github.com/Linkxtr/laravel-links-go"
)

// HandlerOption customizes Laravel web handlers in laravellinks.
type HandlerOption func(*handlerOptions)

type handlerOptions struct {
	tenantResolver func(*web.Request) *string
}

// WithTenantResolver extracts an optional tenant ID from each incoming *web.Request.
func WithTenantResolver(fn func(*web.Request) *string) HandlerOption {
	return func(o *handlerOptions) { o.tenantResolver = fn }
}

type passwordVerifyForm struct {
	Password string `json:"password"`
}

// RedirectHandler creates a Laravel web.Handler for GET /{prefix}/{slug}.
func RedirectHandler(engine *links.RedirectionEngine, opts ...HandlerOption) web.Handler {
	hopts := buildHandlerOpts(opts...)
	return func(r *web.Request) *web.Response {
		slug := r.PathValue("slug")
		var tenantID *string
		if hopts.tenantResolver != nil {
			tenantID = hopts.tenantResolver(r)
		}

		cached, err := engine.ResolveBySlug(r, slug, tenantID)
		if err != nil {
			return failResolve(err)
		}

		unlocked := isSessionUnlocked(r, engine.PasswordSessionKey(cached.UUID))
		destURL, err := engine.ResolveDestinationURL(cached, unlocked)
		if errors.Is(err, links.ErrPasswordRequired) {
			return challengeResponse(engine.Config().Prefix, slug, "")
		}
		if err != nil {
			return failResolve(err)
		}

		event := links.BuildClickEventFromHTTP(cached, r.Request, engine.Config())
		if ip := strings.TrimSpace(r.IP()); ip != "" {
			event.ClientIP = ip
		}
		engine.RecordClickAsync(event)

		if cached.HasPixels() {
			pixelsHTML, renderErr := engine.PixelRenderer().RenderAll(cached.Pixels)
			if renderErr == nil && pixelsHTML != "" {
				page, pageErr := links.RenderPixelBridgePage(destURL, pixelsHTML, engine.Config().PixelDelayMS)
				if pageErr != nil {
					return web.Fail(pageErr)
				}
				return web.HTML(page)
			}
		}

		status := cached.RedirectType.Int()
		if status == 0 {
			status = engine.Config().DefaultRedirectType.Int()
		}
		return web.Redirect(destURL).WithStatus(status)
	}
}

// VerifyPasswordHandler creates a Laravel web.Handler for POST /{prefix}/{slug}/verify.
func VerifyPasswordHandler(engine *links.RedirectionEngine, opts ...HandlerOption) web.Handler {
	hopts := buildHandlerOpts(opts...)
	return func(r *web.Request) *web.Response {
		slug := r.PathValue("slug")
		var tenantID *string
		if hopts.tenantResolver != nil {
			tenantID = hopts.tenantResolver(r)
		}

		cached, err := engine.ResolveBySlug(r, slug, tenantID)
		if err != nil {
			return failResolve(err)
		}
		if !cached.IsActive() || cached.IsExpired() {
			return failResolve(links.ErrLinkExpired)
		}
		if cached.IsLimitReached() {
			return failResolve(links.ErrLinkLimitReached)
		}

		form, _ := r.Bind[passwordVerifyForm]()
		if err := engine.VerifyPassword(cached, form.Password); err != nil {
			return challengeResponse(engine.Config().Prefix, slug, "Invalid password.")
		}

		if r.HasSession() {
			r.Session().Put(engine.PasswordSessionKey(cached.UUID), true)
		}
		return web.Redirect(routePath(engine.Config().Prefix, slug))
	}
}

func buildHandlerOpts(opts ...HandlerOption) handlerOptions {
	var out handlerOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&out)
		}
	}
	return out
}

func isSessionUnlocked(r *web.Request, key string) bool {
	if !r.HasSession() {
		return false
	}
	ok, found := r.Session().Value[bool](key)
	return found && ok
}

func challengeResponse(prefix, slug, errMsg string) *web.Response {
	actionURL := routePath(prefix, slug) + "/verify"
	page, err := links.RenderPasswordChallengePage(slug, actionURL, errMsg)
	if err != nil {
		return web.Fail(err)
	}
	return web.HTML(page).WithStatus(http.StatusForbidden)
}

func failResolve(err error) *web.Response {
	switch {
	case errors.Is(err, links.ErrLinkNotFound):
		return web.Fail(&web.Error{Status: http.StatusNotFound, Message: err.Error(), Err: err})
	case errors.Is(err, links.ErrLinkExpired), errors.Is(err, links.ErrLinkLimitReached):
		return web.Fail(&web.Error{Status: http.StatusGone, Message: err.Error(), Err: err})
	default:
		return web.Fail(err)
	}
}

func routePath(prefix, slug string) string {
	trimmed := strings.Trim(prefix, "/")
	if trimmed == "" {
		return "/" + slug
	}
	return "/" + trimmed + "/" + slug
}
