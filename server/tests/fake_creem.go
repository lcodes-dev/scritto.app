package tests

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

// FakeCreem answers like Creem's API, with the shapes of docs.creem.io, and remembers what was bought and activated.
type FakeCreem struct {
	*httpclienttest.Fake
	t         testing.TB
	client    *laraveltest.Client
	checkouts map[string]map[string]any
	keys      map[string]*fakeKey
	// IsDown makes every request fail.
	IsDown bool
	// SendsInstanceList answers with a list of instances, in place of only the new one.
	SendsInstanceList bool
}

type fakeKey struct {
	status    string
	limit     int
	instances []map[string]any
}

func NewFakeCreem(t testing.TB, client *laraveltest.Client) *FakeCreem {
	creem := &FakeCreem{
		Fake: httpclienttest.New(client), t: t, client: client,
		checkouts: map[string]map[string]any{}, keys: map[string]*fakeKey{},
	}
	creem.Respond("creem.test/*", httpclienttest.AnswerFunc(creem.answer))
	return creem
}

// Pay finishes a checkout as if somebody had paid on Creem, and returns its id. A licence's key is its checkout's id
// between dashes: KEY-ch_1-KEY.
func (creem *FakeCreem) Pay(checkoutID, productID, email string, cents int, metadata map[string]any) string {
	checkout := map[string]any{
		"id": checkoutID, "object": "checkout", "mode": "test", "status": "completed",
		"product":  map[string]any{"id": productID, "name": "Scritto", "price": cents, "currency": "USD"},
		"customer": map[string]any{"id": "cust_" + email, "object": "customer", "email": email, "name": "Anna"},
		"order": map[string]any{
			"id": "ord_" + checkoutID, "object": "order", "product": productID, "customer": "cust_" + email,
			"amount": cents, "amount_paid": cents, "currency": "USD", "status": "paid",
			"created_at": creem.client.Now().UTC().Format(time.RFC3339Nano),
		},
		"metadata": metadata,
	}
	if productID == "prod_scritto" || productID == "prod_lifetime" {
		key := KeyOf(checkoutID)
		creem.keys[key] = &fakeKey{status: "inactive", limit: 3}
		checkout["license_keys"] = []any{map[string]any{
			"id": "lk_" + checkoutID, "object": "license", "product_id": productID, "key": key, "status": "inactive",
			"activation": 0, "activation_limit": 3, "expires_at": nil, "instance": nil,
		}}
	}
	creem.checkouts[checkoutID] = checkout
	return checkoutID
}

func KeyOf(checkoutID string) string { return "KEY-" + checkoutID + "-KEY" }

// Change overwrites a field of a checkout, such as its status.
func (creem *FakeCreem) Change(checkoutID, field string, value any) {
	creem.checkouts[checkoutID][field] = value
}

// TurnOff disables the key on Creem.
func (creem *FakeCreem) TurnOff(key string) { creem.keys[key].status = "disabled" }

// ActiveComputers counts the places that Creem thinks are taken.
func (creem *FakeCreem) ActiveComputers(key string) (count int) {
	for _, instance := range creem.keys[key].instances {
		if instance["status"] == "active" {
			count++
		}
	}
	return count
}

// SendCompleted sends the signed checkout.completed webhook.
func (creem *FakeCreem) SendCompleted(checkoutID string) *webtest.Response {
	return creem.SendWebhook("checkout.completed", creem.checkouts[checkoutID])
}

// SendRefund sends the signed refund.created webhook for some cents of a checkout, or everything for 0.
func (creem *FakeCreem) SendRefund(checkoutID string, cents int) *webtest.Response {
	order := creem.checkouts[checkoutID]["order"].(map[string]any)
	status := "partialRefund"
	if cents == 0 || cents == order["amount_paid"] {
		cents, status = order["amount_paid"].(int), "refunded"
	}
	return creem.SendWebhook("refund.created", map[string]any{
		"id": "ref_" + checkoutID, "object": "refund", "status": "succeeded",
		"refund_amount": cents, "refund_currency": "USD", "reason": "requested_by_customer",
		"transaction": map[string]any{
			"id": "tran_" + checkoutID, "object": "transaction", "amount": order["amount_paid"], "amount_paid": order["amount_paid"],
			"currency": "USD", "type": "payment", "status": status, "refunded_amount": cents, "order": order["id"],
		},
		"checkout":   map[string]any{"id": checkoutID, "object": "checkout", "status": "completed", "metadata": creem.checkouts[checkoutID]["metadata"]},
		"order":      order,
		"customer":   creem.checkouts[checkoutID]["customer"],
		"created_at": creem.client.Now().UnixMilli(),
	})
}

func (creem *FakeCreem) SendWebhook(eventType string, object any) *webtest.Response {
	creem.t.Helper()
	body, err := json.Marshal(map[string]any{"id": "evt_1", "eventType": eventType, "created_at": creem.client.Now().UnixMilli(), "object": object})
	if err != nil {
		creem.t.Fatal(err)
	}
	signature := hmac.New(sha256.New, []byte("webhook-secret"))
	signature.Write(body)
	return creem.client.WithHeader("creem-signature", hex.EncodeToString(signature.Sum(nil))).
		PostBody("/webhooks/creem", "application/json", body)
}

func (creem *FakeCreem) answer(request *httpclienttest.Request) httpclienttest.Answer {
	if creem.IsDown {
		return httpclienttest.FailedConnection()
	}
	address, query, _ := strings.Cut(strings.TrimPrefix(request.URL, "https://creem.test/v1/"), "?")
	if address == "checkouts" && request.Method == http.MethodGet {
		if checkout, found := creem.checkouts[strings.TrimPrefix(query, "checkout_id=")]; found {
			return httpclienttest.JSON(checkout)
		}
		return refusal(http.StatusNotFound, "Checkout not found")
	}
	data := request.Data()
	switch address {
	case "checkouts":
		return httpclienttest.JSON(map[string]any{"id": "ch_new", "object": "checkout", "status": "pending", "product": data["product_id"], "checkout_url": "https://checkout.creem.test/ch_new"})
	case "customers/billing":
		return httpclienttest.JSON(map[string]any{"customer_portal_link": fmt.Sprintf("https://creem.test/portal/%s", data["customer_id"])})
	}

	name, _ := data["key"].(string)
	key, found := creem.keys[name]
	if !found {
		return refusal(http.StatusNotFound, "License key not found")
	}
	var instance map[string]any
	for _, known := range key.instances {
		if known["id"] == data["instance_id"] {
			instance = known
		}
	}
	switch address {
	case "licenses/activate":
		if key.status == "disabled" {
			return refusal(http.StatusBadRequest, "License key is disabled")
		}
		if creem.ActiveComputers(name) >= key.limit {
			return refusal(http.StatusBadRequest, "License key activation limit reached")
		}
		instance = map[string]any{"id": fmt.Sprintf("lki_%s_%d", name, len(key.instances)+1), "object": "license-instance", "name": data["instance_name"], "status": "active"}
		key.instances = append(key.instances, instance)
		key.status = "active"
	case "licenses/deactivate":
		if instance == nil {
			return refusal(http.StatusNotFound, "Instance not found")
		}
		if instance["status"] != "active" {
			return refusal(http.StatusBadRequest, "Instance is already deactivated")
		}
		instance["status"] = "deactivated"
	}
	licence := map[string]any{
		"id": "lk_" + name, "object": "license", "key": name, "status": key.status,
		"activation": creem.ActiveComputers(name), "activation_limit": key.limit, "instance": instance,
	}
	if creem.SendsInstanceList {
		licence["instance"] = key.instances
	}
	return httpclienttest.JSON(licence)
}

func refusal(status int, message string) httpclienttest.Answer {
	return httpclienttest.JSON(map[string]any{
		"trace_id": "trace-1", "status": status, "error": http.StatusText(status), "message": []string{message}, "timestamp": 1706889600000,
	}).WithStatus(status)
}

// FreeOutside deactivates the key's first computer without the site, and gives it another id if there is one.
func (creem *FakeCreem) FreeOutside(key, newID string) {
	instance := creem.keys[key].instances[0]
	instance["status"] = "deactivated"
	if newID != "" {
		instance["id"] = newID
	}
}
