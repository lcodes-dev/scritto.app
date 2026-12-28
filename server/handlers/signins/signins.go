// Package signins signs people in to their licences with a link sent to the
// email address they bought with, so nobody needs a password for the site.
package signins

import (
	"errors"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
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

const linkLifetime = 15 * time.Minute

// The session keeps the address that asked for a link, so that the link signs in straight away in that browser.
const askedEmailKey = "sign_in_email"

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
	link, err := urls.TemporarySignedRoute(r, "sign-in.link", linkLifetime, "email", form.Email)
	if err != nil {
		return web.Fail(err)
	}
	if err := mail.To(mail.Addr(form.Email)).Send(r, mails.SignInLink{Link: link}); err != nil {
		return web.Fail(err)
	}
	r.Session().Put(askedEmailKey, form.Email)
	return web.RedirectRoute("sign-in.sent")
}

func CheckYourEmail(r *web.Request) *web.Response {
	email := askedEmail(r)
	if email == "" {
		return web.RedirectRoute("login")
	}
	return web.View("sign-in-sent", email)
}

// Open signs in at once in the browser that asked for the link. Anywhere else it asks for one more click, because mail
// programs open links to check them and would use this one up.
func Open(r *web.Request) *web.Response {
	email := r.URL.Query().Get("email")
	switch {
	case !r.HasValidSignature():
		return web.View("sign-in-expired", email)
	case askedEmail(r) != email:
		return web.View("sign-in-confirm", email)
	}
	return Accept(r)
}

// Accept signs in with the link, once.
func Accept(r *web.Request) *web.Response {
	query := r.URL.Query()
	email := query.Get("email")
	if !r.HasValidSignature() {
		return web.View("sign-in-expired", email)
	}
	// The signature also counts in capitals, so without this the link would work a second time.
	signature := strings.ToLower(query.Get("signature"))
	isUnused, err := cache.Add(r, "sign-in-link-used:"+signature, true, linkLifetime)
	if err != nil {
		return web.Fail(err)
	}
	if !isUnused {
		return web.View("sign-in-expired", email)
	}
	user, _, err := model.FirstOrCreate[models.User](r, db.Values{"email": email}, nil)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &user, true); err != nil {
		return web.Fail(err)
	}
	r.Session().Forget(askedEmailKey)
	return auth.RedirectIntendedRoute("licences")
}

func askedEmail(r *web.Request) string {
	return r.Session().ValueOr(askedEmailKey, "")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("home")
}
