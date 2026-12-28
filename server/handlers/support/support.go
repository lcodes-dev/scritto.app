package support

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/mails"
	"app/models"
)

const Address = "contact@scritto.app"

var Computers = []string{"Mac", "Linux"}

type SupportForm struct {
	Email          string `json:"email" transform:"lowercase"`
	Subject        string `json:"subject"`
	Computer       string `json:"computer"`
	ScrittoVersion string `json:"scritto_version"`
	Message        string `json:"message"`
}

func (form *SupportForm) Rules() validation.Rules {
	return validation.For(form,
		rule.Field(&form.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&form.Subject, rule.Required, rule.Max(200)),
		rule.Field(&form.Computer, rule.Required, rule.In(Computers...)),
		rule.Field(&form.ScrittoVersion, rule.Max(40)),
		rule.Field(&form.Message, rule.Required, rule.Max(10000)),
	)
}

type SupportPage struct {
	SignedInEmail string
	Computers     []string
}

type SentPage struct {
	Form       SupportForm
	SentAt     time.Time
	AnswerByAt time.Time
}

func Show(r *web.Request) *web.Response {
	page := SupportPage{Computers: Computers}
	if user := models.CurrentUser(r); user != nil {
		page.SignedInEmail = user.Email
	}
	return web.View("support", page)
}

func Send(r *web.Request) *web.Response {
	form, err := r.Validate[SupportForm]()
	if err != nil {
		return web.Fail(err)
	}
	message := mails.SupportMessage{
		From:           form.Email,
		Subject:        form.Subject,
		Computer:       form.Computer,
		ScrittoVersion: form.ScrittoVersion,
		Message:        form.Message,
	}
	if err := mail.To(mail.Addr(Address)).Send(r, message); err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)
	return web.View("support-sent", SentPage{Form: form, SentAt: now, AnswerByAt: twoWorkingDaysAfter(now)})
}

func twoWorkingDaysAfter(day time.Time) time.Time {
	for workingDays := 0; workingDays < 2; {
		day = day.AddDate(0, 0, 1)
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			workingDays++
		}
	}
	return day
}
