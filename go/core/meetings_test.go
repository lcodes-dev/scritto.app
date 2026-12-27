package core

import (
	"strings"
	"testing"
)

const teamsNotes = `________________________________________________________________________________
Riunione di Microsoft Teams
Partecipa a: https://teams.microsoft.com/meet/39246163394474?p=fnvcWafyM5GyyV5RAN
ID riunione: 392 461 633 944 74
________________________________
Serve aiuto?<https://aka.ms/JoinTeamsMeeting?omkt=it-IT> | Riferimento di sistema<https://teams.microsoft.com/l/meetup-join/19%3ameeting>
Per gli organizzatori: Opzioni riunione<https://teams.microsoft.com/meetingOptions/?organizerId=a9e6>
[https://static.example.it/ext-portale/firma%20mail.jpg]
________________________________________________________________________________
[http://static.example.it/firma_2023.jpg] <https://www.example.it/uc/5xmille>`

func TestTeamsMeetingIsFound(t *testing.T) {
	address, service := findMeeting("Riunione Microsoft Teams", teamsNotes)
	if service != "Microsoft Teams" || address != "https://teams.microsoft.com/meet/39246163394474?p=fnvcWafyM5GyyV5RAN" {
		t.Errorf("found %q %q", service, address)
	}
	if address, _ := findMeeting("Room 4", "Join https://us02web.zoom.us/j/8123?pwd=x."); address != "https://us02web.zoom.us/j/8123?pwd=x" {
		t.Errorf("zoom: %q", address)
	}
	if address, _ := findMeeting("Room 4", "Options https://teams.microsoft.com/meetingOptions/?a=1"); address != "" {
		t.Errorf("an options page isn't the meeting: %q", address)
	}
}

func TestEventNotesAreTidied(t *testing.T) {
	parts := TidyEventNotes(teamsNotes)
	var shown strings.Builder
	links := map[string]string{}
	for _, part := range parts {
		shown.WriteString(part.Text)
		if part.Address != "" {
			links[part.Text] = part.Address
		}
	}
	text := shown.String()
	for _, gone := range []string{"_____", ".jpg", "<https", "[http"} {
		if strings.Contains(text, gone) {
			t.Errorf("%q should be gone from:\n%s", gone, text)
		}
	}
	for label, address := range map[string]string{
		"Serve aiuto?":           "https://aka.ms/JoinTeamsMeeting?omkt=it-IT",
		"Opzioni riunione":       "https://teams.microsoft.com/meetingOptions/?organizerId=a9e6",
		"example.it/uc/5xmille":  "https://www.example.it/uc/5xmille",
		"Riferimento di sistema": "https://teams.microsoft.com/l/meetup-join/19%3ameeting",
	} {
		if links[label] != address {
			t.Errorf("link %q goes to %q, not %q; links %v", label, links[label], address, links)
		}
	}
	if !strings.HasPrefix(text, "Riunione di Microsoft Teams\nPartecipa a: teams.microsoft.com/meet/") {
		t.Errorf("shown as:\n%s", text)
	}
}

func TestEventNotesMayStartWithALink(t *testing.T) {
	for notes, expected := range map[string]NotePart{
		"<https://zoom.us/j/1>":     {Text: "zoom.us/j/1", Address: "https://zoom.us/j/1"},
		"Join<https://zoom.us/j/1>": {Text: "Join", Address: "https://zoom.us/j/1"},
	} {
		parts := TidyEventNotes(notes)
		if len(parts) != 1 || parts[0] != expected {
			t.Errorf("%q shows as %+v", notes, parts)
		}
	}
	expectEqual(t, len(TidyEventNotes("<https://zoom.us/j/1><https://zoom.us/j/2>")), 2)
}
