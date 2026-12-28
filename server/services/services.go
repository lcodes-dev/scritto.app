package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/creem"
	"app/licencecodes"
	"app/models"
)

type Services struct {
	Creem              *creem.Client
	ProductIDs         map[models.Product]string
	ComingSoon         bool
	LicenceSigningKey  licencecodes.SigningKey
	ReleasesRepository string
}

// New stops a production site that sells from starting without its settings. Elsewhere, and before the launch, what
// needs a missing one fails when it's used.
func New(env *config.Env, app *laravel.App) Services {
	comingSoon := env.Bool("COMING_SOON")
	needed := func(name string) string { return env.String(name) }
	if app.Config().App.Env == config.Production && !comingSoon {
		needed = env.Require
	}
	signingKey, err := licencecodes.ParseSigningKey(needed("LICENCE_SIGNING_KEY"))
	if err != nil {
		// The framework's own error for a wrong setting prints its value, which is a secret here.
		panic(err)
	}
	return Services{
		Creem: &creem.Client{
			APIAddress:    env.String("CREEM_API_ADDRESS", "https://api.creem.io"),
			APIKey:        needed("CREEM_API_KEY"),
			WebhookSecret: needed("CREEM_WEBHOOK_SECRET"),
		},
		ProductIDs: map[models.Product]string{
			models.Standard: needed("CREEM_PRODUCT_ID"),
			models.Lifetime: needed("CREEM_LIFETIME_PRODUCT_ID"),
			models.Renewal:  needed("CREEM_RENEWAL_PRODUCT_ID"),
			models.Upgrade:  needed("CREEM_UPGRADE_PRODUCT_ID"),
		},
		ComingSoon:         comingSoon,
		LicenceSigningKey:  signingKey,
		ReleasesRepository: env.String("RELEASES_REPOSITORY", "lcodes-dev/scritto-releases"),
	}
}

// ProductOf finds which of the site's products has the id on Creem.
func (services *Services) ProductOf(productID string) (models.Product, bool) {
	for product, id := range services.ProductIDs {
		if id != "" && id == productID {
			return product, true
		}
	}
	return "", false
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
