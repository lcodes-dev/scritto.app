package mails

import (
	"context"

	"go.laravel.com/mail"
)

type SignInLink struct {
	Link string
}

func (m SignInLink) Build(context.Context) mail.Message {
	return mail.Message{Subject: "Your link to sign in to Scritto", View: "mails.sign-in-link", Data: m}
}

type SupportMessage struct {
	From           string
	Subject        string
	Computer       string
	ScrittoVersion string
	Message        string
}

func (m SupportMessage) Build(context.Context) mail.Message {
	return mail.Message{
		ReplyTo: []mail.Address{mail.Addr(m.From)},
		Subject: m.Subject,
		Text:    "From: " + m.From + "\nComputer: " + m.Computer + "\nScritto version: " + m.ScrittoVersion + "\n\n" + m.Message,
	}
}
