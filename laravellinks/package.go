package laravellinks

import (
	"context"
	"html/template"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	links "github.com/Linkxtr/laravel-links-go"
)

// Option configures the laravellinks laravel.Package.
type Option func(*packageOptions)

type packageOptions struct {
	cfg            *links.Config
	store          links.LinkStore
	cache          links.LinkCache
	geo            links.GeoDetector
	device         links.DeviceDetector
	maxMindOpener  links.MaxMindOpener
	tenantResolver func(*web.Request) *string
}

// WithConfig overrides the environment-loaded links.Config.
func WithConfig(cfg links.Config) Option {
	return func(o *packageOptions) {
		c := cfg.WithDefaults()
		o.cfg = &c
	}
}

// WithStore sets the links.LinkStore backend (defaults to links.NewMemoryStore()).
func WithStore(store links.LinkStore) Option {
	return func(o *packageOptions) { o.store = store }
}

// WithCache sets a custom links.LinkCache backend (defaults to LaravelLinkCache).
func WithCache(c links.LinkCache) Option {
	return func(o *packageOptions) { o.cache = c }
}

// WithGeoDetector overrides the configured GeoDetector.
func WithGeoDetector(geo links.GeoDetector) Option {
	return func(o *packageOptions) { o.geo = geo }
}

// WithDeviceDetector overrides the default LightweightAgentDetector.
func WithDeviceDetector(dev links.DeviceDetector) Option {
	return func(o *packageOptions) { o.device = dev }
}

// WithMaxMindOpener provides a .mmdb opener hook when LARAVEL_LINKS_GEO_DRIVER=maxmind.
func WithMaxMindOpener(opener links.MaxMindOpener) Option {
	return func(o *packageOptions) { o.maxMindOpener = opener }
}

// WithPackageTenantResolver extracts a tenant ID for auto-registered redirect routes.
func WithPackageTenantResolver(fn func(*web.Request) *string) Option {
	return func(o *packageOptions) { o.tenantResolver = fn }
}

type linksPackage struct {
	opts packageOptions
}

// Services holds the package-owned services registered with go.laravel.com.
type Services struct {
	Config    links.Config
	Engine    *links.RedirectionEngine
	Analytics *links.Analytics
}

// Package returns a laravel.Package that loads LARAVEL_LINKS_* configuration,
// registers *Services (*links.RedirectionEngine, *links.Analytics, links.Config),
// auto-registers public redirect routes, and provides the `short_url` view helper.
func Package(opts ...Option) laravel.Package {
	var po packageOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&po)
		}
	}
	return &linksPackage{opts: po}
}

// Register installs services, routes, and template helpers into app.
func (p *linksPackage) Register(app *laravel.Registrar) error {
	var cfg links.Config
	if p.opts.cfg != nil {
		cfg = *p.opts.cfg
	} else {
		var err error
		cfg, err = LoadConfigFromEnv(app.Env())
		if err != nil {
			return err
		}
	}

	store := p.opts.store
	if store == nil {
		store = links.NewMemoryStore()
	}

	linkCache := p.opts.cache
	if linkCache == nil {
		linkCache = NewLaravelLinkCache(cfg.CacheStore)
	}

	geo := p.opts.geo
	if geo == nil {
		geo = GeoDetectorFromConfig(cfg, p.opts.maxMindOpener)
	}

	device := p.opts.device
	if device == nil {
		device = links.LightweightAgentDetector{}
	}

	engine := links.NewRedirectionEngine(
		store,
		links.WithConfig(cfg),
		links.WithCache(linkCache),
		links.WithGeoDetector(geo),
		links.WithDeviceDetector(device),
	)
	analytics := engine.Analytics()

	app.Services(&Services{
		Config:    cfg,
		Engine:    engine,
		Analytics: analytics,
	})
	app.ViewFuncs(func(_ context.Context) template.FuncMap {
		return TemplateFuncs(cfg)
	})

	if cfg.RoutesEnabled {
		var hopts []HandlerOption
		if p.opts.tenantResolver != nil {
			hopts = append(hopts, WithTenantResolver(p.opts.tenantResolver))
		}
		app.Web(func(route *routing.Router, _ *config.Config) {
			r := route
			if cfg.Domain != "" {
				r = r.Domain(cfg.Domain)
			}
			prefix := strings.Trim(cfg.Prefix, "/")
			base := "/" + prefix
			if prefix == "" {
				base = ""
			}
			r.Get(base+"/{slug}", RedirectHandler(engine, hopts...)).Name("laravel-links.redirect")
			r.Post(base+"/{slug}/verify", VerifyPasswordHandler(engine, hopts...)).Name("laravel-links.password.verify")
		})
	}
	return nil
}

// From retrieves the *links.RedirectionEngine registered on ctx's Laravel application.
func From(ctx context.Context) *links.RedirectionEngine {
	return laravel.ServicesOf[*Services](ctx).Engine
}

// AnalyticsFrom retrieves the *links.Analytics registered on ctx's Laravel application.
func AnalyticsFrom(ctx context.Context) *links.Analytics {
	return laravel.ServicesOf[*Services](ctx).Analytics
}

// ConfigFrom retrieves the links.Config registered on ctx's Laravel application.
func ConfigFrom(ctx context.Context) links.Config {
	return laravel.ServicesOf[*Services](ctx).Config
}
