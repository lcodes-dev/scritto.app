package commands

import (
	"context"

	"go.laravel.com/console"

	"app/licencecodes"
)

// NewLicenceKey makes the pair of keys that licence codes are signed and checked with.
type NewLicenceKey struct{}

func (*NewLicenceKey) Name() string        { return "licence:new-key" }
func (*NewLicenceKey) Description() string { return "Make the key pair for licence codes" }

func (*NewLicenceKey) Run(ctx context.Context, c *console.Console) error {
	key, err := licencecodes.NewSigningKey()
	if err != nil {
		return err
	}
	c.Line("For the server, and kept secret:")
	c.Linef("LICENCE_SIGNING_KEY=%s", key.Text())
	c.Line("The public key, for release builds of the app:")
	c.Line(key.PublicText())
	return nil
}
