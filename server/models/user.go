package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/model"
)

// Users sign in with a link sent to their email, so they have no password.
type User struct {
	model.Model

	ID            int64     `json:"id"`
	Email         string    `json:"email"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

var _ auth.Authenticatable = User{}

func (user User) AuthIdentifier() string { return strconv.FormatInt(user.ID, 10) }

func (user User) AuthPassword() string { return "" }

func (user User) AuthRememberToken() string {
	if user.RememberToken == nil {
		return ""
	}
	return *user.RememberToken
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
