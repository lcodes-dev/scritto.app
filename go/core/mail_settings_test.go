package core

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoconfigGivesTheSecureServersAndTheUserName(t *testing.T) {
	file := `<?xml version="1.0"?>
<clientConfig version="1.1"><emailProvider id="example.com">
  <incomingServer type="pop3"><hostname>pop.example.com</hostname><port>995</port><socketType>SSL</socketType></incomingServer>
  <incomingServer type="imap"><hostname>imap.example.com</hostname><port>143</port><socketType>plain</socketType></incomingServer>
  <incomingServer type="imap"><hostname>imap.example.com</hostname><port>993</port><socketType>SSL</socketType><username>%EMAILLOCALPART%</username></incomingServer>
  <outgoingServer type="smtp"><hostname>smtp.example.com</hostname><port>587</port><socketType>STARTTLS</socketType><username>%EMAILLOCALPART%</username></outgoingServer>
</emailProvider></clientConfig>`
	settings, found := readAutoconfig([]byte(file), "anna@example.com")
	expectEqual(t, found, true)
	expectEqual(t, settings, MailSettings{IMAPHost: "imap.example.com", IMAPPort: 993, SMTPHost: "smtp.example.com", SMTPPort: 587, SignInName: "anna"})
}

func TestAutoconfigWithTheEmailAddressAsUserNameNeedsNoUserName(t *testing.T) {
	file := `<clientConfig><emailProvider>
  <incomingServer type="imap"><hostname>imap.example.com</hostname><port>993</port><socketType>SSL</socketType><username>%EMAILADDRESS%</username></incomingServer>
  <outgoingServer type="smtp"><hostname>smtp.example.com</hostname><port>465</port><socketType>SSL</socketType><username>%EMAILADDRESS%</username></outgoingServer>
</emailProvider></clientConfig>`
	settings, _ := readAutoconfig([]byte(file), "anna@example.com")
	expectEqual(t, settings.SignInName, "")
}

func TestKnownProvidersAreFoundWithoutAsking(t *testing.T) {
	settings, found := FindMailSettings(context.Background(), "someone@gmail.com")
	expectEqual(t, found, true)
	expectEqual(t, settings.IMAPHost, "imap.gmail.com")
}

func TestTheDomainsOfAMailServerStartWithTheShortest(t *testing.T) {
	expectEqual(t, strings.Join(parentDomains("mailserver.purelymail.com"), " "), "purelymail.com")
	expectEqual(t, strings.Join(parentDomains("mx1.mail.example.co.uk"), " "), "co.uk example.co.uk mail.example.co.uk")
}

func TestAddingAnIMAPAccountSaysWhichServerRefusedTheSignIn(t *testing.T) {
	mailServer := startFakeMailServer(t, false)
	smtpServer := startFakeSMTPServer(t)
	scritto := must[*Scritto](t)(OpenScritto(filepath.Join(t.TempDir(), "profile")))
	scritto.KeepPasswordsInMemory()
	newAccount := NewPasswordAccount{Provider: "imap", EmailAddress: "me@example.com", Password: "wrong",
		IMAPHost: "127.0.0.1", IMAPPort: mailServer.port, SMTPHost: "127.0.0.1", SMTPPort: smtpServer.port}
	err := scritto.AddPasswordAccount(context.Background(), newAccount)
	var problems *MailServerProblems
	if !errors.As(err, &problems) || problems.IMAP == "" || problems.SMTP == "" {
		t.Fatalf("error %v", err)
	}
	expectEqual(t, must[bool](t)(scritto.HasAccounts()), false)

	newAccount.Password = fakeMailPassword
	newAccount.SMTPPort = mailServer.port
	err = scritto.AddPasswordAccount(context.Background(), newAccount)
	if !errors.As(err, &problems) || problems.IMAP != "" || problems.SMTP == "" {
		t.Fatalf("error %v", err)
	}

	newAccount.SMTPPort = smtpServer.port
	if err := scritto.AddPasswordAccount(context.Background(), newAccount); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, must[bool](t)(scritto.HasAccounts()), true)
}
