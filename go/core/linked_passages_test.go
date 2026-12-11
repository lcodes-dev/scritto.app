package core

import "testing"

func TestTitleFromPassage(t *testing.T) {
	cases := map[string]string{
		"Prenota qui:\nhttps://www.google.com/url?q=https://prenota.zerocoda.it/prenotazione/?zc_f%3DScelta&source=gmail": "Prenota qui · prenota.zerocoda.it",
		"https://www.example.com/a/very/long/path":    "example.com",
		"Prima disponibilità: 14 Dic 2026, ore 12:10": "Prima disponibilità: 14 Dic 2026, ore 12:10",
		"Hi Lorenzo, Should resellers see the prices with or without VAT? We need to know before the launch next week": "Hi Lorenzo, Should resellers see the prices with or without…",
	}
	for passage, want := range cases {
		if got := TitleFromPassage(passage); got != want {
			t.Errorf("%q: got %q, want %q", passage, got, want)
		}
	}
}
