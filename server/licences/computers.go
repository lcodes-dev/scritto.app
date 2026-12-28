package licences

import (
	"context"
	"errors"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/creem"
	"app/licencecodes"
	"app/models"
	"app/services"
)

// Activate gives the computer one of the licence's places, unless it has one already, and returns its code.
func Activate(ctx context.Context, licenceKey, computer, computerName string) (string, error) {
	licence, err := findByKey(ctx, licenceKey)
	if db.IsNotFound(err) {
		return "", whyUnknown(ctx, licenceKey)
	}
	if err != nil {
		return "", err
	}
	err = whileLocked(ctx, licence.ID, func(ctx context.Context) error {
		if err := model.Load(ctx, &licence, "purchases", "activated_computers"); err != nil {
			return err
		}
		switch {
		case licence.Terms().RefundedAt != nil:
			return Refunded
		case isActivated(licence, computer):
			return nil
		case licence.FreePlaces() == 0:
			return NoPlaceLeft
		}
		return takePlace(ctx, licence, computer, computerName)
	})
	if err != nil {
		return "", err
	}
	return sign(ctx, licence, computer)
}

// Refresh signs a new code for a computer that has a place already, with the date its updates end now.
func Refresh(ctx context.Context, licenceKey, computer string) (string, error) {
	licence, err := findByKey(ctx, licenceKey)
	switch {
	case db.IsNotFound(err):
		return "", WrongKey
	case err != nil:
		return "", err
	case licence.Terms().RefundedAt != nil:
		return "", Refunded
	case !isActivated(licence, computer):
		return "", ComputerRemoved
	}
	return sign(ctx, licence, computer)
}

// RemoveComputer frees the place of one of the licence's computers. The licence must be loaded with it.
func RemoveComputer(ctx context.Context, computer models.ActivatedComputer) error {
	return whileLocked(ctx, computer.LicenceID, func(ctx context.Context) error {
		return deactivate(ctx, *computer.Licence, computer)
	})
}

func deactivate(ctx context.Context, licence models.Licence, computer models.ActivatedComputer) error {
	if err := services.From(ctx).Creem.DeactivateComputer(ctx, licence.LicenceKey, computer.CreemInstanceID); err != nil {
		return err
	}
	return model.Delete(ctx, &computer)
}

func findByKey(ctx context.Context, licenceKey string) (models.Licence, error) {
	return model.Query[models.Licence]().
		WhereEq("licence_key", licenceKey).
		With("purchases", "activated_computers").
		First(ctx)
}

// whyUnknown tells a mistyped key from one that was just bought and that Creem hasn't told the site about yet.
func whyUnknown(ctx context.Context, licenceKey string) error {
	err := services.From(ctx).Creem.CheckLicenceKey(ctx, licenceKey)
	if errors.Is(err, creem.ErrLicenceKeyNotFound) {
		return WrongKey
	}
	if err == nil {
		err = errors.New("licences: a key that exists on Creem was typed in the app, but its purchase isn't saved here")
	}
	return NotCheckedError{err}
}

func isActivated(licence models.Licence, computer string) bool {
	return slices.ContainsFunc(licence.ActivatedComputers, func(activated models.ActivatedComputer) bool {
		return activated.Computer != nil && *activated.Computer == computer
	})
}

func takePlace(ctx context.Context, licence models.Licence, computer, computerName string) error {
	client := services.From(ctx).Creem
	instance, err := client.ActivateLicenceKey(ctx, licence.LicenceKey, computerName)
	switch {
	case errors.Is(err, creem.ErrLicenceKeyNotFound):
		return WrongKey
	case errors.Is(err, creem.ErrLicenceKeyTurnedOff):
		return TurnedOff
	case errors.Is(err, creem.ErrComputerLimitReached):
		return NoPlaceLeft
	case err != nil:
		return NotCheckedError{err}
	}
	err = model.Create(ctx, &models.ActivatedComputer{
		LicenceID: licence.ID, CreemInstanceID: instance.ID, Computer: &computer, ComputerName: computerName,
	})
	if err != nil {
		// Otherwise Creem would count a computer that nobody can see or remove.
		return errors.Join(err, client.DeactivateComputer(ctx, licence.LicenceKey, instance.ID))
	}
	return nil
}

func sign(ctx context.Context, licence models.Licence, computer string) (string, error) {
	grant := licencecodes.Grant{For: licence.LicenceKey, Computer: computer}
	if terms := licence.Terms(); !terms.IsLifetime {
		grant.UpdatesUntil = terms.UpdatesUntil.Unix()
	}
	return services.From(ctx).LicenceSigningKey.Sign(grant)
}
