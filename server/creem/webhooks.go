package creem

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

const (
	CheckoutCompleted = "checkout.completed"
	RefundCreated     = "refund.created"
)

// Event is what Creem's webhook sends. Which kind of Object it has depends on the Type.
type Event struct {
	Type   string          `json:"eventType"`
	Object json.RawMessage `json:"object"`
}

type Refund struct {
	Status        string      `json:"status"`
	AmountInCents int64       `json:"refund_amount"`
	Checkout      Reference   `json:"checkout"`
	Order         Reference   `json:"order"`
	Transaction   Transaction `json:"transaction"`
}

type Transaction struct {
	Status            string `json:"status"`
	AmountPaidInCents int64  `json:"amount_paid"`
	RefundedInCents   int64  `json:"refunded_amount"`
}

// IsFull tells a refund of the whole payment from a partial one, also when several partial ones add up to it. One that
// failed or was cancelled gives nothing back.
func (refund Refund) IsFull() bool {
	if refund.Status == "failed" || refund.Status == "canceled" {
		return false
	}
	if refund.Transaction.AmountPaidInCents == 0 {
		return refund.Transaction.Status == "refunded"
	}
	return max(refund.AmountInCents, refund.Transaction.RefundedInCents) >= refund.Transaction.AmountPaidInCents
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
