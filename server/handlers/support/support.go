package support

import (
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/mails"
	"app/models"
)

const Address = "contact@scritto.app"

type SupportPage struct {
	Email   string
	Address string
}

type SupportForm struct {
	Email   string `json:"email" transform:"lowercase"`
	Message string `json:"message"`
}

func (form *SupportForm) Rules() validation.Rules {
	return validation.For(form,
		rule.Field(&form.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&form.Message, rule.Required, rule.Max(10000)),
	)
}

func Show(r *web.Request) *web.Response {
	page := SupportPage{Address: Address}
	if user := models.CurrentUser(r); user != nil {
		page.Email = user.Email
	}
	return web.View("support", page)
}

func Send(r *web.Request) *web.Response {
	form, err := r.Validate[SupportForm]()
	if err != nil {
		return web.Fail(err)
	}
	message := mails.SupportMessage{From: form.Email, Message: form.Message}
	if err := mail.To(mail.Addr(Address)).Send(r, message); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("support").With("status", "Thanks, we got your message and will answer by email.")
}
