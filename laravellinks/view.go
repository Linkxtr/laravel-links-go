package laravellinks

import (
	"html/template"
	"strings"

	links "github.com/Linkxtr/laravel-links-go"
)

// TemplateFuncs returns an html/template.FuncMap exposing `short_url(slug, query...)`.
func TemplateFuncs(cfg links.Config) template.FuncMap {
	normalized := cfg.WithDefaults()
	return template.FuncMap{
		"short_url": func(slug string, query ...string) string {
			path := routePath(normalized.Prefix, slug)
			if normalized.Domain != "" {
				path = "https://" + strings.TrimSuffix(normalized.Domain, "/") + path
			}
			if len(query) > 0 && strings.TrimSpace(query[0]) != "" {
				q := strings.TrimPrefix(strings.TrimSpace(query[0]), "?")
				path += "?" + q
			}
			return path
		},
	}
}
