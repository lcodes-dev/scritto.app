// Package creem talks to Creem, which sells Scritto licences and keeps track of
// the computers each licence key is activated on.
package creem

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"

	"go.laravel.com/httpclient"
)

var (
	ErrLicenceKeyNotFound   = errors.New("creem: the licence key doesn't exist")
	ErrComputerLimitReached = errors.New("creem: the licence key is active on as many computers as it allows")
)

type Plan string

const (
	Standard Plan = "standard"
	Lifetime Plan = "lifetime"
)

type Client struct {
	APIAddress    string
	APIKey        string
	ProductIDs    map[Plan]string
	WebhookSecret string
}

type Checkout struct {
	ID          string    `json:"id"`
	Status      string    `json:"status"`
	CheckoutURL string    `json:"checkout_url"`
	Customer    Customer  `json:"customer"`
	Order       Order     `json:"order"`
	LicenceKeys []Licence `json:"license_keys"`
}

type Customer struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

type Order struct {
	AmountPaidInCents int64  `json:"amount_paid"`
	Currency          string `json:"currency"`
}

type Licence struct {
	ID              string            `json:"id"`
	Key             string            `json:"key"`
	Status          string            `json:"status"`
	ActivationLimit *int64            `json:"activation_limit"`
	Instances       []LicenceInstance `json:"instance"`
}

type LicenceInstance struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type CheckoutEvent struct {
	EventType string   `json:"eventType"`
	Checkout  Checkout `json:"object"`
}

func (client *Client) api() *httpclient.Client {
	return httpclient.BaseURL(client.APIAddress).Header("x-api-key", client.APIKey).AcceptJSON()
}

// StartCheckout returns Creem's checkout page for one licence of the plan. Creem asks the
// buyer's email there, and the licence belongs to that address.
func (client *Client) StartCheckout(ctx context.Context, plan Plan, returnAddress string) (Checkout, error) {
	return client.api().EnsureSuccessful().JSON(map[string]any{
		"product_id":  client.ProductIDs[plan],
		"success_url": returnAddress,
	}).PostJSON[Checkout](ctx, "/v1/checkouts")
}

// CustomerPortalAddress is Creem's page with the customer's receipts.
func (client *Client) CustomerPortalAddress(ctx context.Context, customerID string) (string, error) {
	portal, err := client.api().EnsureSuccessful().
		JSON(map[string]string{"customer_id": customerID}).
		PostJSON[struct {
		Link string `json:"customer_portal_link"`
	}](ctx, "/v1/customers/billing")
	return portal.Link, err
}

func (client *Client) FindCheckout(ctx context.Context, checkoutID string) (Checkout, error) {
	return client.api().EnsureSuccessful().QueryParam("checkout_id", checkoutID).GetJSON[Checkout](ctx, "/v1/checkouts")
}

// ActivateLicenceKey returns the licence and the new instance Creem made for
// this computer.
func (client *Client) ActivateLicenceKey(ctx context.Context, licenceKey, computerName string) (Licence, LicenceInstance, error) {
	response, err := client.api().
		JSON(map[string]string{"key": licenceKey, "instance_name": computerName}).
		Post(ctx, "/v1/licenses/activate")
	if err != nil {
		return Licence{}, LicenceInstance{}, err
	}
	switch response.Status {
	case http.StatusNotFound:
		return Licence{}, LicenceInstance{}, ErrLicenceKeyNotFound
	case http.StatusForbidden:
		return Licence{}, LicenceInstance{}, ErrComputerLimitReached
	}
	if err := response.EnsureSuccessful(); err != nil {
		return Licence{}, LicenceInstance{}, err
	}
	licence, err := response.JSON[Licence]()
	if err != nil {
		return Licence{}, LicenceInstance{}, err
	}
	return licence, newestInstanceNamed(licence.Instances, computerName), nil
}

func (client *Client) DeactivateComputer(ctx context.Context, licenceKey, instanceID string) error {
	_, err := client.api().EnsureSuccessful().
		JSON(map[string]string{"key": licenceKey, "instance_id": instanceID}).
		Post(ctx, "/v1/licenses/deactivate")
	return err
}

// Creem lists every instance of the key, oldest first.
func newestInstanceNamed(instances []LicenceInstance, computerName string) LicenceInstance {
	for index := len(instances) - 1; index >= 0; index-- {
		if instances[index].Name == computerName {
			return instances[index]
		}
	}
	return LicenceInstance{}
}

// IsSignedByCreem checks the creem-signature header: an HMAC-SHA256 of the
// raw body with the webhook secret, in hex.
func (client *Client) IsSignedByCreem(body []byte, signature string) bool {
	if client.WebhookSecret == "" {
		return false
	}
	expected := hmac.New(sha256.New, []byte(client.WebhookSecret))
	expected.Write(body)
	return hmac.Equal([]byte(hex.EncodeToString(expected.Sum(nil))), []byte(signature))
}
