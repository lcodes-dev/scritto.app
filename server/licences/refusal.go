package licences

import (
	"net/http"

	"go.laravel.com/web"
)

// A Refusal tells the app why a key doesn't work. The app shows the message, and goes by the reason, which an answer to a
// passing trouble doesn't have.
type Refusal struct {
	Status  int    `json:"-"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

var (
	NoComputer = Refusal{http.StatusBadRequest, "invalid_request",
		"Scritto couldn't tell which computer this is."}
	WrongKey = Refusal{http.StatusNotFound, "unknown_key",
		"This licence key isn't right. Please copy it again from your email."}
	Refunded = Refusal{http.StatusForbidden, "refunded",
		"This licence was refunded, so its key no longer works."}
	TurnedOff = Refusal{http.StatusForbidden, "turned_off",
		"This licence key is no longer active."}
	NoPlaceLeft = Refusal{http.StatusForbidden, "no_place_left",
		"This licence key is already used on as many computers as it allows. You can free one on scritto.app/licences."}
	ComputerRemoved = Refusal{http.StatusForbidden, "computer_removed",
		"This computer was removed from the licence. Type the key again to use it here."}
)

// IsComputer says whether the text can be the hash the app names a computer by.
func IsComputer(text string) bool { return text != "" && len(text) <= 100 }

func (refusal Refusal) Error() string { return refusal.Message }

func (refusal Refusal) StatusCode() int { return refusal.Status }

func (refusal Refusal) Respond(*web.Request) *web.Response {
	return web.JSON(refusal).WithStatus(refusal.Status)
}

// NotCheckedError means that Creem couldn't say whether a key works, so the app should ask again later.
type NotCheckedError struct{ Err error }

func (err NotCheckedError) Error() string {
	return "licences: a key couldn't be checked: " + err.Err.Error()
}

func (err NotCheckedError) Unwrap() error { return err.Err }

func (NotCheckedError) StatusCode() int { return http.StatusBadGateway }

func (err NotCheckedError) Respond(*web.Request) *web.Response {
	return web.JSON(map[string]string{"message": "The licence couldn't be checked just now. Please try again later."}).
		WithStatus(err.StatusCode())
}
