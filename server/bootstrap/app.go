package bootstrap

import (
	"context"
	"html/template"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/head"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/icons"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"app/themes"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:    routes.Web,
			API:    routes.API,
			Bare:   routes.Webhooks,
			Health: "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{}, web.MiddlewareFunc(themes.ReadPicked))
			m.TrustedProxies = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "127.0.0.1"}
		},
		Head: head.Config{
			Defaults: head.Head{SiteName: "Scritto", Type: "website", TwitterCard: "summary_large_image"},
			Errors:   func(status int) head.Head { return head.Head{Robots: "noindex"} },
		},
		Views: resources.Views,
		ViewFuncs: func(ctx context.Context) template.FuncMap {
			return template.FuncMap{
				"icon":       icons.Icon,
				"theme":      func() themes.Theme { return themes.Current(ctx) },
				"themes":     func() []themes.Theme { return themes.All },
				"comingSoon": func() bool { return services.From(ctx).ComingSoon },
			}
		},
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations.All,
		Commands:   commands.All,
		Services:   laravel.BuildServices(services.New),
	}
}
