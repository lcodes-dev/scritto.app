package models

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/auth"
)

// Users sign in with a link sent to their email, so they have no password.
type User struct {
	ID            int64     `json:"id"`
	Email         string    `json:"email"`
	Password      string    `json:"-" db:"-"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}

// Initials are the first letter of the email address, for the account menu.
func (user User) Initials() string {
	return strings.ToUpper(user.Email[:1])
}
