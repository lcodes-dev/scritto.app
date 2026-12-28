package commands

import (
	"context"
	"flag"
	"fmt"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/licencecodes"
	"app/services"
)

// SignLicence makes a licence code by hand, for somebody who didn't buy on Creem.
type SignLicence struct {
	updatesUntil string
}

func (*SignLicence) Name() string { return "licence:sign" }
func (*SignLicence) Description() string {
	return "Sign a licence code for a name, which works on any computer"
}

func (*SignLicence) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "name", Description: "Who the licence is for", Required: true}}
}

func (command *SignLicence) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.updatesUntil, "updates-until", "", "The last `day` with updates, like 2027-12-28; without it, every update")
}

func (command *SignLicence) Run(ctx context.Context, c *console.Console) error {
	grant := licencecodes.Grant{For: c.Args[0]}
	if command.updatesUntil != "" {
		day, err := time.Parse(time.DateOnly, command.updatesUntil)
		if err != nil {
			return fmt.Errorf("--updates-until needs a day like 2027-12-28, not %q", command.updatesUntil)
		}
		grant.UpdatesUntil = day.AddDate(0, 0, 1).Unix() - 1
	}
	code, err := services.From(ctx).LicenceSigningKey.Sign(grant)
	if err != nil {
		return err
	}
	c.Line(code)
	return nil
}
