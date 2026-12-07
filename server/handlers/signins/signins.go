// Package signins signs people in to their licences with a link sent to the
// email address they bought with, so nobody needs a password for the site.
package signins

import (
	"errors"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/mails"
	"app/models"
)

const LinkLifetime = 15 * time.Minute

type SignInForm struct {
	Email string `json:"email" transform:"lowercase"`
}

func (form *SignInForm) Rules() validation.Rules {
	return validation.For(form, rule.Field(&form.Email, rule.Required, rule.Email, rule.Max(255)))
}

func Create(r *web.Request) *web.Response {
	return web.View("sign-in", nil)
}

// Store emails a sign-in link, at most once every 30 seconds for an address.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[SignInForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := rate.Attempt(r, "sign-in-link:"+form.Email, rate.Per(1, 30*time.Second)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "We just sent a link. Please wait a few seconds before asking again."))
		}
		return web.Fail(err)
	}
	link, err := urls.TemporarySignedRoute(r, "sign-in.link", LinkLifetime, "email", form.Email)
	if err != nil {
		return web.Fail(err)
	}
	if err := mail.To(mail.Addr(form.Email)).Send(r, mails.SignInLink{Link: link}); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("sign-in.sent").With("email", form.Email)
}

func CheckYourEmail(r *web.Request) *web.Response {
	return web.View("sign-in-sent", nil)
}

func Accept(r *web.Request) *web.Response {
	email := r.URL.Query().Get("email")
	if !r.HasValidSignature() {
		return web.View("sign-in-expired", email)
	}
	user, _, err := model.FirstOrCreate[models.User](r, db.Values{"email": email}, nil)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, true); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntendedRoute("licences")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("home")
}
