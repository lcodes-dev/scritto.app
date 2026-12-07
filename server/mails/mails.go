package mails

import "go.laravel.com/mail"

type LoginLink struct {
	Link string
}

func (m LoginLink) Build() mail.Message {
	return mail.Message{Subject: "Your link to sign in to Scritto", View: "mails.login-link", Data: m}
}

type SupportMessage struct {
	From    string
	Message string
}

func (m SupportMessage) Build() mail.Message {
	return mail.Message{
		ReplyTo: []mail.Address{mail.Addr(m.From)},
		Subject: "Support message from " + m.From,
		Text:    m.Message,
	}
}
