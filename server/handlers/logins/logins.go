// Package logins signs people in with a link sent to their email address, so
// nobody needs a password for the site.
package logins

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/mails"
	"app/models"
)

type LoginForm struct {
	Email string `json:"email" transform:"lowercase"`
}

func (form *LoginForm) Rules() validation.Rules {
	return validation.For(form, rule.Field(&form.Email, rule.Required, rule.Email, rule.Max(255)))
}

func Create(r *web.Request) *web.Response {
	return web.View("login", nil)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[LoginForm]()
	if err != nil {
		return web.Fail(err)
	}
	link, err := urls.TemporarySignedRoute(r, "login.link", 30*time.Minute, "email", form.Email)
	if err != nil {
		return web.Fail(err)
	}
	if err := mail.To(mail.Addr(form.Email)).Send(r, mails.LoginLink{Link: link}); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("login.sent").With("email", form.Email)
}

func CheckYourEmail(r *web.Request) *web.Response {
	return web.View("login-sent", nil)
}

func Accept(r *web.Request) *web.Response {
	user, _, err := model.FirstOrCreate[models.User](r, db.Values{"email": r.URL.Query().Get("email")}, nil)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, true); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntendedRoute("dashboard")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("home")
}
