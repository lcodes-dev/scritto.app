package core

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MailSettings is where an IMAP and SMTP account's mail is, as found for its address or typed.
type MailSettings struct {
	IMAPHost string `json:"imapHost"`
	IMAPPort int    `json:"imapPort"`
	SMTPHost string `json:"smtpHost"`
	SMTPPort int    `json:"smtpPort"`
	// SignInName is the user name when it is not the email address, else "".
	SignInName string `json:"signInName"`
}

func (settings MailSettings) isComplete() bool {
	return settings.IMAPHost != "" && settings.IMAPPort != 0 && settings.SMTPHost != "" && settings.SMTPPort != 0
}

// MailServerProblems is what went wrong signing in to each server; "" where it worked.
type MailServerProblems struct {
	IMAP string `json:"imap"`
	SMTP string `json:"smtp"`
}

func (problems *MailServerProblems) Error() string {
	switch {
	case problems.IMAP != "" && problems.SMTP != "":
		return problems.IMAP + " " + problems.SMTP
	case problems.IMAP != "":
		return problems.IMAP
	}
	return problems.SMTP
}

var knownMailSettings = map[string]MailSettings{
	"gmail.com":      {IMAPHost: "imap.gmail.com", IMAPPort: 993, SMTPHost: "smtp.gmail.com", SMTPPort: 465},
	"google.com":     {IMAPHost: "imap.gmail.com", IMAPPort: 993, SMTPHost: "smtp.gmail.com", SMTPPort: 465},
	"googlemail.com": {IMAPHost: "imap.gmail.com", IMAPPort: 993, SMTPHost: "smtp.gmail.com", SMTPPort: 465},
	"outlook.com":    {IMAPHost: "outlook.office365.com", IMAPPort: 993, SMTPHost: "smtp-mail.outlook.com", SMTPPort: 587},
	"hotmail.com":    {IMAPHost: "outlook.office365.com", IMAPPort: 993, SMTPHost: "smtp-mail.outlook.com", SMTPPort: 587},
	"live.com":       {IMAPHost: "outlook.office365.com", IMAPPort: 993, SMTPHost: "smtp-mail.outlook.com", SMTPPort: 587},
	"icloud.com":     {IMAPHost: "imap.mail.me.com", IMAPPort: 993, SMTPHost: "smtp.mail.me.com", SMTPPort: 587},
	"me.com":         {IMAPHost: "imap.mail.me.com", IMAPPort: 993, SMTPHost: "smtp.mail.me.com", SMTPPort: 587},
	"mac.com":        {IMAPHost: "imap.mail.me.com", IMAPPort: 993, SMTPHost: "smtp.mail.me.com", SMTPPort: 587},
	"yahoo.com":      {IMAPHost: "imap.mail.yahoo.com", IMAPPort: 993, SMTPHost: "smtp.mail.yahoo.com", SMTPPort: 465},
	"aol.com":        {IMAPHost: "imap.aol.com", IMAPPort: 993, SMTPHost: "smtp.aol.com", SMTPPort: 465},
	"fastmail.com":   {IMAPHost: "imap.fastmail.com", IMAPPort: 993, SMTPHost: "smtp.fastmail.com", SMTPPort: 465},
	"zoho.com":       {IMAPHost: "imap.zoho.com", IMAPPort: 993, SMTPHost: "smtp.zoho.com", SMTPPort: 465},
	"gmx.com":        {IMAPHost: "imap.gmx.com", IMAPPort: 993, SMTPHost: "mail.gmx.com", SMTPPort: 465},
	"gmx.net":        {IMAPHost: "imap.gmx.net", IMAPPort: 993, SMTPHost: "mail.gmx.net", SMTPPort: 465},
	"purelymail.com": {IMAPHost: "imap.purelymail.com", IMAPPort: 993, SMTPHost: "smtp.purelymail.com", SMTPPort: 465},
	"libero.it":      {IMAPHost: "imapmail.libero.it", IMAPPort: 993, SMTPHost: "smtp.libero.it", SMTPPort: 465},
}

// autoconfigClient asks the mail provider and Thunderbird's list of providers; settings come only over HTTPS.
var autoconfigClient = &http.Client{Timeout: 8 * time.Second}

// FindMailSettings looks up the servers of an address, as other mail apps do: the providers Scritto
// knows, the domain's autoconfig file, Thunderbird's list of providers, the DNS SRV records, and the
// domain that receives its mail (MX). Last it tries the usual names, imap. and smtp. of the domain.
// It returns false when nothing answered.
func FindMailSettings(ctx context.Context, emailAddress string) (MailSettings, bool) {
	emailAddress = strings.TrimSpace(emailAddress)
	at := strings.LastIndex(emailAddress, "@")
	if at < 1 || at == len(emailAddress)-1 {
		return MailSettings{}, false
	}
	domain := strings.ToLower(emailAddress[at+1:])
	if known, isKnown := knownMailSettings[domain]; isKnown {
		return known, true
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	// Each way runs at once; the first in this order that found settings wins.
	escapedAddress := url.QueryEscape(emailAddress)
	ways := []func() (MailSettings, bool){
		func() (MailSettings, bool) {
			return autoconfigAt(ctx, "https://autoconfig."+domain+"/mail/config-v1.1.xml?emailaddress="+escapedAddress, emailAddress)
		},
		func() (MailSettings, bool) {
			return autoconfigAt(ctx, "https://"+domain+"/.well-known/autoconfig/mail/config-v1.1.xml?emailaddress="+escapedAddress, emailAddress)
		},
		func() (MailSettings, bool) {
			return autoconfigAt(ctx, "https://autoconfig.thunderbird.net/v1.1/"+domain, emailAddress)
		},
		func() (MailSettings, bool) { return settingsFromSRV(ctx, domain) },
		func() (MailSettings, bool) { return settingsOfMailDomain(ctx, domain, emailAddress) },
		func() (MailSettings, bool) { return settingsAnsweringAt(ctx, domain) },
	}
	found := make([]MailSettings, len(ways))
	didFind := make([]bool, len(ways))
	var waiting sync.WaitGroup
	for index, way := range ways {
		waiting.Add(1)
		go func() {
			defer waiting.Done()
			found[index], didFind[index] = way()
		}()
	}
	waiting.Wait()
	for index := range ways {
		if didFind[index] {
			return found[index], true
		}
	}
	return MailSettings{}, false
}

// settingsOfMailDomain is for a domain whose mail a provider receives, as mailserver.purelymail.com does
// for lorenzocattaneo.com: the provider's settings, from Scritto's list, Thunderbird's, or its usual names.
func settingsOfMailDomain(ctx context.Context, domain string, emailAddress string) (MailSettings, bool) {
	exchangers, err := net.DefaultResolver.LookupMX(ctx, domain)
	if err != nil || len(exchangers) == 0 {
		return MailSettings{}, false
	}
	sort.Slice(exchangers, func(i, j int) bool { return exchangers[i].Pref < exchangers[j].Pref })
	exchanger := strings.ToLower(strings.TrimSuffix(exchangers[0].Host, "."))
	for _, providerDomain := range parentDomains(exchanger) {
		if providerDomain == domain {
			continue
		}
		if known, isKnown := knownMailSettings[providerDomain]; isKnown {
			return known, true
		}
		if settings, found := autoconfigAt(ctx, "https://autoconfig.thunderbird.net/v1.1/"+providerDomain, emailAddress); found {
			return settings, true
		}
		if settings, found := settingsAnsweringAt(ctx, providerDomain); found {
			return settings, true
		}
	}
	return MailSettings{}, false
}

// parentDomains of mx1.mail.example.co.uk are co.uk, example.co.uk and mail.example.co.uk: the
// shortest first, as a provider's own domain is usually the last two labels.
func parentDomains(host string) []string {
	labels := strings.Split(host, ".")
	var domains []string
	for first := 1; first <= len(labels)-2; first++ {
		domains = append(domains, strings.Join(labels[first:], "."))
	}
	sort.SliceStable(domains, func(i, j int) bool { return strings.Count(domains[i], ".") < strings.Count(domains[j], ".") })
	return domains
}

// settingsFromSRV reads the _imaps, _imap, _submissions and _submission records of RFC 6186.
func settingsFromSRV(ctx context.Context, domain string) (MailSettings, bool) {
	lookUp := func(service string) (string, int) {
		_, records, err := net.DefaultResolver.LookupSRV(ctx, service, "tcp", domain)
		if err != nil {
			return "", 0
		}
		for _, record := range records {
			host := strings.TrimSuffix(record.Target, ".")
			if host != "" && record.Port != 0 {
				return host, int(record.Port)
			}
		}
		return "", 0
	}
	var settings MailSettings
	if host, port := lookUp("imaps"); host != "" {
		settings.IMAPHost, settings.IMAPPort = host, port
	} else if host, port := lookUp("imap"); host != "" && port == 143 {
		settings.IMAPHost, settings.IMAPPort = host, port
	}
	if host, port := lookUp("submissions"); host != "" && port == 465 {
		settings.SMTPHost, settings.SMTPPort = host, port
	} else if host, port := lookUp("submission"); host != "" && port != 465 {
		settings.SMTPHost, settings.SMTPPort = host, port
	}
	return settings, settings.isComplete()
}

// settingsAnsweringAt tries imap.domain and mail.domain on 993, and smtp.domain and mail.domain on 465
// and 587, keeping the first that takes a connection.
func settingsAnsweringAt(ctx context.Context, domain string) (MailSettings, bool) {
	answers := func(host string, port int) bool {
		dialContext, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		connection, err := (&net.Dialer{}).DialContext(dialContext, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			return false
		}
		connection.Close()
		return true
	}
	var settings MailSettings
	for _, host := range []string{"imap." + domain, "mail." + domain} {
		if answers(host, 993) {
			settings.IMAPHost, settings.IMAPPort = host, 993
			break
		}
	}
	if settings.IMAPHost == "" {
		return settings, false
	}
	for _, host := range []string{"smtp." + domain, "mail." + domain} {
		for _, port := range []int{465, 587} {
			if answers(host, port) {
				settings.SMTPHost, settings.SMTPPort = host, port
				return settings, true
			}
		}
	}
	return settings, false
}

type autoconfigServer struct {
	Type       string `xml:"type,attr"`
	Hostname   string `xml:"hostname"`
	Port       int    `xml:"port"`
	SocketType string `xml:"socketType"`
	Username   string `xml:"username"`
}

type autoconfigFile struct {
	Providers []struct {
		Incoming []autoconfigServer `xml:"incomingServer"`
		Outgoing []autoconfigServer `xml:"outgoingServer"`
	} `xml:"emailProvider"`
}

func autoconfigAt(ctx context.Context, address string, emailAddress string) (MailSettings, bool) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return MailSettings{}, false
	}
	response, err := autoconfigClient.Do(request)
	if err != nil {
		return MailSettings{}, false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Request.URL.Scheme != "https" {
		return MailSettings{}, false
	}
	contents, err := io.ReadAll(io.LimitReader(response.Body, 256*1024))
	if err != nil {
		return MailSettings{}, false
	}
	return readAutoconfig(contents, emailAddress)
}

// readAutoconfig picks the IMAP server with TLS, or STARTTLS on 143, and the SMTP server with TLS on
// 465 or STARTTLS on another port: the ones Scritto connects to securely.
func readAutoconfig(contents []byte, emailAddress string) (MailSettings, bool) {
	var file autoconfigFile
	if err := xml.Unmarshal(contents, &file); err != nil {
		return MailSettings{}, false
	}
	localPart, domain, _ := strings.Cut(emailAddress, "@")
	userName := func(template string) string {
		name := strings.NewReplacer("%EMAILADDRESS%", emailAddress, "%EMAILLOCALPART%", localPart, "%EMAILDOMAIN%", domain).Replace(template)
		if name == "" || strings.EqualFold(name, emailAddress) {
			return ""
		}
		return name
	}
	for _, provider := range file.Providers {
		var settings MailSettings
		imapName, smtpName := "", ""
		for _, server := range provider.Incoming {
			socket := strings.ToUpper(server.SocketType)
			isSecure := socket == "SSL" || (socket == "STARTTLS" && server.Port == 143)
			if strings.EqualFold(server.Type, "imap") && isSecure && server.Hostname != "" {
				settings.IMAPHost, settings.IMAPPort, imapName = server.Hostname, server.Port, userName(server.Username)
				if socket == "SSL" {
					break
				}
			}
		}
		for _, server := range provider.Outgoing {
			socket := strings.ToUpper(server.SocketType)
			isSecure := (socket == "SSL" && server.Port == 465) || (socket == "STARTTLS" && server.Port != 465)
			if strings.EqualFold(server.Type, "smtp") && isSecure && server.Hostname != "" {
				settings.SMTPHost, settings.SMTPPort, smtpName = server.Hostname, server.Port, userName(server.Username)
				break
			}
		}
		if imapName == smtpName {
			settings.SignInName = imapName
		}
		if settings.isComplete() {
			return settings, true
		}
	}
	return MailSettings{}, false
}

// checkMailServers signs in to the IMAP and the SMTP server at once, and says what went wrong with each.
func checkMailServers(ctx context.Context, server MailServer, password string) error {
	problems := &MailServerProblems{}
	var waiting sync.WaitGroup
	waiting.Add(2)
	go func() {
		defer waiting.Done()
		session, err := connectAndSignIn(ctx, server, SignIn{Secret: password})
		if err != nil {
			problems.IMAP = "Getting mail from " + server.IMAPHost + " didn't work: " + err.Error()
			return
		}
		session.Logout()
	}()
	go func() {
		defer waiting.Done()
		checkContext, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if err := checkSMTPSignIn(checkContext, server, SignIn{Secret: password}); err != nil {
			problems.SMTP = "Sending through " + server.SMTPHost + " didn't work: " + smtpProblemText(err)
		}
	}()
	waiting.Wait()
	if problems.IMAP == "" && problems.SMTP == "" {
		return nil
	}
	return problems
}

func smtpProblemText(err error) string {
	var timeout net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()):
		return "it didn't answer. Check the server and port."
	case strings.HasPrefix(err.Error(), "535"), strings.HasPrefix(err.Error(), "534"):
		return "the server didn't accept the sign-in (" + err.Error() + ")."
	}
	return err.Error()
}
