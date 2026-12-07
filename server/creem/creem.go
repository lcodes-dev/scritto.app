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

type Client struct {
	APIAddress    string
	APIKey        string
	ProductID     string
	WebhookSecret string
}

type Checkout struct {
	ID          string            `json:"id"`
	Status      string            `json:"status"`
	CheckoutURL string            `json:"checkout_url"`
	Metadata    map[string]string `json:"metadata"`
	LicenceKeys []Licence         `json:"license_keys"`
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

// StartCheckout returns Creem's checkout page for one licence. The buyer's
// user id travels in the metadata so the paid checkout can be given to them.
func (client *Client) StartCheckout(ctx context.Context, buyerEmail, buyerUserID, returnAddress string) (Checkout, error) {
	return client.api().EnsureSuccessful().JSON(map[string]any{
		"product_id":  client.ProductID,
		"customer":    map[string]string{"email": buyerEmail},
		"success_url": returnAddress,
		"metadata":    map[string]string{"user_id": buyerUserID},
	}).PostJSON[Checkout](ctx, "/v1/checkouts")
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
