package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/creem"
)

type Services struct {
	Creem                *creem.Client
	LicenceSigningKey    string
	MacDownloadAddress   string
	LinuxDownloadAddress string
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		Creem: &creem.Client{
			APIAddress:    env.String("CREEM_API_ADDRESS", "https://api.creem.io"),
			APIKey:        env.String("CREEM_API_KEY", ""),
			ProductID:     env.String("CREEM_PRODUCT_ID", ""),
			WebhookSecret: env.String("CREEM_WEBHOOK_SECRET", ""),
		},
		LicenceSigningKey:    env.String("LICENCE_SIGNING_KEY", ""),
		MacDownloadAddress:   env.String("MAC_DOWNLOAD_ADDRESS", "https://github.com/lcodes-dev/scritto-releases/releases/latest"),
		LinuxDownloadAddress: env.String("LINUX_DOWNLOAD_ADDRESS", "https://github.com/lcodes-dev/scritto-releases/releases/latest"),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
