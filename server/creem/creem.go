// Package creem talks to Creem, which sells Scritto licences and keeps track of
// the computers each licence key is activated on.
package creem

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"go.laravel.com/httpclient"
	"go.laravel.com/web"
)

var (
	ErrCheckoutNotFound     = web.Errorf(http.StatusNotFound, "This purchase doesn't exist.")
	ErrLicenceKeyNotFound   = errors.New("creem: the licence key doesn't exist")
	ErrLicenceKeyTurnedOff  = errors.New("creem: the licence key is disabled or has expired")
	ErrComputerLimitReached = errors.New("creem: the licence key is active on as many computers as it allows")
)

type Client struct {
	APIAddress    string
	APIKey        string
	WebhookSecret string
}

func (client *Client) api() *httpclient.Client {
	return httpclient.BaseURL(client.APIAddress).Header("x-api-key", client.APIKey).AcceptJSON().Timeout(10 * time.Second)
}

// CheckoutRequest is what to sell, and where Creem sends the buyer afterwards.
type CheckoutRequest struct {
	ProductID     string
	ReturnAddress string
	// BuyerEmail fills in the checkout page; "" leaves it to the buyer.
	BuyerEmail string
	// LicenceID is the licence to extend; "" for a new one.
	LicenceID string
}

// StartCheckout returns a checkout whose CheckoutURL is Creem's page to pay on.
func (client *Client) StartCheckout(ctx context.Context, request CheckoutRequest) (Checkout, error) {
	body := map[string]any{"product_id": request.ProductID, "success_url": request.ReturnAddress}
	if request.BuyerEmail != "" {
		body["customer"] = map[string]string{"email": request.BuyerEmail}
	}
	if request.LicenceID != "" {
		body["metadata"] = Metadata{LicenceID: request.LicenceID}
	}
	return withoutBody(client.api().JSON(body).PostJSON[Checkout](ctx, "/v1/checkouts"))
}

func (client *Client) FindCheckout(ctx context.Context, checkoutID string) (Checkout, error) {
	checkout, err := withoutBody(client.api().QueryParam("checkout_id", checkoutID).GetJSON[Checkout](ctx, "/v1/checkouts"))
	if isStatus(err, http.StatusNotFound, http.StatusBadRequest) {
		return checkout, ErrCheckoutNotFound
	}
	return checkout, err
}

// CustomerPortalAddress is Creem's page with the customer's receipts.
func (client *Client) CustomerPortalAddress(ctx context.Context, customerID string) (string, error) {
	portal, err := client.api().
		JSON(map[string]string{"customer_id": customerID}).
		PostJSON[struct {
		Link string `json:"customer_portal_link"`
	}](ctx, "/v1/customers/billing")
	return portal.Link, err
}

// ActivateLicenceKey takes one of the key's places and returns the instance Creem made for this computer.
func (client *Client) ActivateLicenceKey(ctx context.Context, licenceKey, computerName string) (Instance, error) {
	response, err := client.api().
		JSON(map[string]string{"key": licenceKey, "instance_name": computerName}).
		Post(ctx, "/v1/licenses/activate")
	if err != nil {
		return Instance{}, err
	}
	switch response.Status {
	case http.StatusNotFound:
		return Instance{}, ErrLicenceKeyNotFound
	case http.StatusBadRequest, http.StatusForbidden:
		return Instance{}, client.whyRefused(ctx, licenceKey, response)
	}
	if err := response.EnsureSuccessful(); err != nil {
		return Instance{}, err
	}
	licence, err := withoutBody(response.JSON[Licence]())
	if err != nil {
		return Instance{}, err
	}
	for _, instance := range slices.Backward(licence.Instances) {
		if instance.Name == computerName && instance.ID != "" && !instance.isDeactivated() {
			return instance, nil
		}
	}
	return Instance{}, errors.New("creem: the activated licence key came back without its new instance")
}

// whyRefused asks for the key's state, because Creem answers 400 when a key is full and also when it is turned off or
// the request is wrong, and tells them apart only in words.
func (client *Client) whyRefused(ctx context.Context, licenceKey string, refused *httpclient.Response) error {
	licence, err := client.validate(ctx, map[string]string{"key": licenceKey})
	switch {
	case err != nil:
		return err
	case licence.isTurnedOff():
		return ErrLicenceKeyTurnedOff
	case licence.ActivationLimit != nil && licence.Activations >= *licence.ActivationLimit:
		return ErrComputerLimitReached
	}
	return refused.EnsureSuccessful()
}

// DeactivateComputer frees the place the instance takes. One that is gone already is fine.
func (client *Client) DeactivateComputer(ctx context.Context, licenceKey, instanceID string) error {
	instance := map[string]string{"key": licenceKey, "instance_id": instanceID}
	response, err := client.api().JSON(instance).Post(ctx, "/v1/licenses/deactivate")
	if err != nil {
		return err
	}
	switch response.Status {
	case http.StatusNotFound:
		return nil
	case http.StatusBadRequest:
		// Creem answers this for an instance that was deactivated before, but also for other mistakes.
		licence, err := client.validate(ctx, instance)
		if err != nil {
			return fmt.Errorf("creem: the computer wasn't deactivated: %w", err)
		}
		if licence.isTurnedOff() || !slices.ContainsFunc(licence.Instances, func(instance Instance) bool {
			return instance.ID == instanceID && !instance.isDeactivated()
		}) {
			return nil
		}
	}
	return response.EnsureSuccessful()
}

// CheckLicenceKey asks whether the key exists, without activating it.
func (client *Client) CheckLicenceKey(ctx context.Context, licenceKey string) error {
	_, err := client.validate(ctx, map[string]string{"key": licenceKey})
	if isStatus(err, http.StatusNotFound) {
		return ErrLicenceKeyNotFound
	}
	return err
}

func (client *Client) validate(ctx context.Context, instance map[string]string) (Licence, error) {
	return withoutBody(client.api().JSON(instance).PostJSON[Licence](ctx, "/v1/licenses/validate"))
}

func isStatus(err error, statuses ...int) bool {
	failed, ok := errors.AsType[*httpclient.StatusError](err)
	return ok && slices.Contains(statuses, failed.Response.Status)
}

// withoutBody leaves the answer's text out of the error when it can't be read, because errors are logged and the text
// can hold a licence key.
func withoutBody[T any](value T, err error) (T, error) {
	if unreadable, ok := errors.AsType[*httpclient.DecodeError](err); ok {
		err = fmt.Errorf("creem: the answer from %s can't be read: %w", unreadable.URL, unreadable.Err)
	}
	return value, err
}
