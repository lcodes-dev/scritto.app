package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/creem"
)

type Services struct {
	Creem              *creem.Client
	ComingSoon         bool
	LicenceSigningKey  string
	ReleasesRepository string
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		Creem: &creem.Client{
			APIAddress: env.String("CREEM_API_ADDRESS", "https://api.creem.io"),
			APIKey:     env.String("CREEM_API_KEY", ""),
			ProductIDs: map[creem.Plan]string{
				creem.Standard: env.String("CREEM_PRODUCT_ID", ""),
				creem.Lifetime: env.String("CREEM_LIFETIME_PRODUCT_ID", ""),
			},
			WebhookSecret: env.String("CREEM_WEBHOOK_SECRET", ""),
		},
		ComingSoon:         env.Bool("COMING_SOON", false),
		LicenceSigningKey:  env.String("LICENCE_SIGNING_KEY", ""),
		ReleasesRepository: env.String("RELEASES_REPOSITORY", "lcodes-dev/scritto-releases"),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
