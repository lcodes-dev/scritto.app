package core

// Signing in to Gmail, Outlook or Google Calendar in the browser (OAuth with
// PKCE and a loopback address): the provider sends the browser back to a tiny server on
// this computer with a code, which is exchanged for a token that can read
// the mail.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const longestSignIn = 10 * time.Minute

// The client ids are set when building, from .env.local:
// -X scritto/core.googleClientID=… and so on. Empty means the sign-in isn't in this build.
var (
	googleClientID     string
	googleClientSecret string
	microsoftClientID  string
)

// BrowserSignInProvider is a provider whose accounts sign in in the browser.
type BrowserSignInProvider struct {
	Provider     string
	Name         string
	IMAPHost     string
	SMTPHost     string
	SMTPPort     int
	signInPage   string
	tokenAddress string
	scopes       string
	clientID     *string
	// clientSecret: Google wants one even from desktop apps, where it can't be kept secret.
	clientSecret *string
	// scopesOnRefresh: Microsoft wants the scopes again when a token is refreshed.
	scopesOnRefresh bool
	// neededScope is the scope Scritto can't work without. Google lets people untick it on
	// its consent page, and then the mail server refuses the token.
	neededScope string
	// neededFor is what neededScope lets Scritto do, for the message when it's missing.
	neededFor string
}

var gmailSignIn = BrowserSignInProvider{
	Provider:     "gmail",
	Name:         "Google",
	IMAPHost:     "imap.gmail.com",
	SMTPHost:     "smtp.gmail.com",
	SMTPPort:     465,
	signInPage:   "https://accounts.google.com/o/oauth2/v2/auth",
	tokenAddress: "https://oauth2.googleapis.com/token",
	scopes:       "https://mail.google.com/ openid email",
	clientID:     &googleClientID,
	clientSecret: &googleClientSecret,
	neededScope:  "https://mail.google.com/",
	neededFor:    "read, compose, send and delete your email",
}

var outlookSignIn = BrowserSignInProvider{
	Provider:        "outlook",
	Name:            "Microsoft",
	IMAPHost:        "outlook.office365.com",
	SMTPHost:        "smtp-mail.outlook.com",
	SMTPPort:        587,
	signInPage:      "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
	tokenAddress:    "https://login.microsoftonline.com/common/oauth2/v2.0/token",
	scopes:          "https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send offline_access openid email",
	clientID:        &microsoftClientID,
	scopesOnRefresh: true,
	neededScope:     "https://outlook.office.com/IMAP.AccessAsUser.All",
	neededFor:       "read and write your mail",
}

// googleCalendarSignIn is for Google calendars only, over CalDAV.
var googleCalendarSignIn = func() BrowserSignInProvider {
	provider := gmailSignIn
	provider.Provider = "google-calendar"
	provider.scopes = "https://www.googleapis.com/auth/calendar openid email"
	provider.neededScope = "https://www.googleapis.com/auth/calendar"
	provider.neededFor = "see, edit, share and delete your calendars"
	provider.IMAPHost = ""
	provider.SMTPHost = ""
	return provider
}()

// gmailWithCalendarSignIn also asks for the Google calendar, which comes in with the mail.
var gmailWithCalendarSignIn = func() BrowserSignInProvider {
	provider := gmailSignIn
	provider.scopes = gmailSignIn.scopes + " " + googleCalendarSignIn.neededScope
	return provider
}()

func browserSignInProviderNamed(provider string) *BrowserSignInProvider {
	for _, known := range []*BrowserSignInProvider{&gmailSignIn, &outlookSignIn, &googleCalendarSignIn} {
		if known.Provider == provider {
			return known
		}
	}
	return nil
}

type SignInInProgress struct {
	*browserRedirect
	Provider   *BrowserSignInProvider
	SignInPage string
	replaced   chan struct{}
}

type codeOrProblem struct {
	code    string
	problem error
}

// ErrSignInReplaced ends a sign-in when the person starts another one.
var ErrSignInReplaced = errors.New("Another sign-in was started.")

func (signIn *SignInInProgress) replace() {
	signIn.server.Close()
	close(signIn.replaced)
}

type SignedInAccount struct {
	EmailAddress string
	RefreshToken string
	// GrantedScopes are those the person allowed, separated by spaces.
	GrantedScopes string
}

type FreshToken struct {
	AccessToken string
	// ExpiresAt is when the access token stops working.
	ExpiresAt time.Time
	// NewRefreshToken: Microsoft hands out a new refresh token each time; it replaces the old one.
	NewRefreshToken *string
}

type signInTokens struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken *string `json:"refresh_token"`
	IDToken      *string `json:"id_token"`
	// Scope is the scopes granted, separated by spaces.
	Scope *string `json:"scope"`
	// ExpiresIn is how many seconds the access token works for.
	ExpiresIn int64 `json:"expires_in"`
}

type signInIdentity struct {
	Email             *string `json:"email"`
	PreferredUsername *string `json:"preferred_username"`
}

func (provider *BrowserSignInProvider) clientIDOrProblem() (string, error) {
	if provider.clientID == nil || *provider.clientID == "" {
		return "", fmt.Errorf("%s sign-in isn't available in this build of Scritto yet.", provider.Name)
	}
	return *provider.clientID, nil
}

func (provider *BrowserSignInProvider) requestTokens(ctx context.Context, request url.Values) (signInTokens, error) {
	var tokens signInTokens
	clientID, err := provider.clientIDOrProblem()
	if err != nil {
		return tokens, err
	}
	request.Set("client_id", clientID)
	if provider.clientSecret != nil && *provider.clientSecret != "" {
		request.Set("client_secret", *provider.clientSecret)
	}
	httpRequest, err := http.NewRequestWithContext(ctx, "POST", provider.tokenAddress, strings.NewReader(request.Encode()))
	if err != nil {
		return tokens, err
	}
	httpRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := serviceClient.Do(httpRequest)
	if err != nil {
		return tokens, fmt.Errorf("%s can't be reached.", provider.Name)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		answer, _ := decodeJSONKeepingNumbers(response.Body)
		return tokens, fmt.Errorf("%s didn't accept the sign-in (%s). Please sign in again.", provider.Name, refusalReason(answer))
	}
	if err := json.NewDecoder(response.Body).Decode(&tokens); err != nil {
		return tokens, err
	}
	return tokens, provider.checkScope(tokens.Scope)
}

func (provider *BrowserSignInProvider) checkScope(granted *string) error {
	if granted == nil {
		return nil
	}
	for _, scope := range strings.Fields(*granted) {
		if scope == provider.neededScope {
			return nil
		}
	}
	return fmt.Errorf("%s didn't let Scritto %s. Sign in again and tick that box on %s's page.",
		provider.Name, provider.neededFor, provider.Name)
}

// browserRedirect waits on a loopback address for the code a sign-in page sends the browser back with.
type browserRedirect struct {
	redirectAddress string
	codeVerifier    string
	state           string
	server          *http.Server
	redirects       chan codeOrProblem
}

// listenForBrowserRedirect serves on listener; heading is what the browser then shows, as "You're signed in".
func listenForBrowserRedirect(listener net.Listener, redirectAddress string, heading string) *browserRedirect {
	redirect := &browserRedirect{redirectAddress: redirectAddress, codeVerifier: randomText(64), state: randomText(24),
		redirects: make(chan codeOrProblem, 1)}
	redirect.server = &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		redirect.receive(response, request, heading)
	})}
	go redirect.server.Serve(listener)
	return redirect
}

// receive takes the code the browser brings back; browsers also ask for things like /favicon.ico.
func (redirect *browserRedirect) receive(response http.ResponseWriter, request *http.Request, heading string) {
	code, found, err := codeFromRedirect(request.URL.Query(), redirect.state)
	if !found {
		http.NotFound(response, request)
		return
	}
	response.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(response, `<html><body style="font-family: sans-serif; padding: 40px"><h2>`+heading+`</h2>`+
		`<p>You can close this tab and go back to Scritto.</p></body></html>`)
	select {
	case redirect.redirects <- codeOrProblem{code: code, problem: err}:
	default:
	}
}

// pageParameters are what the sign-in page is opened with, for a code with PKCE.
func (redirect *browserRedirect) pageParameters(clientID string) url.Values {
	challenge := sha256.Sum256([]byte(redirect.codeVerifier))
	return url.Values{
		"client_id":             {clientID},
		"redirect_uri":          {redirect.redirectAddress},
		"response_type":         {"code"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"state":                 {redirect.state},
	}
}

// waitForCode stops listening once the browser is back, ctx ends or replaced closes (nil: never).
func (redirect *browserRedirect) waitForCode(ctx context.Context, replaced <-chan struct{}) (string, error) {
	defer redirect.server.Close()
	select {
	case result := <-redirect.redirects:
		return result.code, result.problem
	case <-replaced:
		return "", ErrSignInReplaced
	case <-ctx.Done():
		return "", errors.New("The sign-in took too long. Please try again.")
	}
}

// startSignIn opens the loopback address; emailAddress is suggested on the sign-in page, when signing in again.
func startSignIn(provider *BrowserSignInProvider, emailAddress *string) (*SignInInProgress, error) {
	clientID, err := provider.clientIDOrProblem()
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	redirect := listenForBrowserRedirect(listener, fmt.Sprintf("http://127.0.0.1:%d", listener.Addr().(*net.TCPAddr).Port), "You're signed in")
	parameters := redirect.pageParameters(clientID)
	parameters.Set("scope", provider.scopes)
	parameters.Set("access_type", "offline")
	parameters.Set("prompt", "consent")
	if emailAddress != nil {
		parameters.Set("login_hint", *emailAddress)
	}
	return &SignInInProgress{browserRedirect: redirect, Provider: provider, SignInPage: provider.signInPage + "?" + parameters.Encode(),
		replaced: make(chan struct{})}, nil
}

// finishSignIn waits for the browser to come back from the provider's sign-in page.
func finishSignIn(ctx context.Context, signIn *SignInInProgress) (SignedInAccount, error) {
	ctx, cancel := context.WithTimeout(ctx, longestSignIn)
	defer cancel()
	code, err := signIn.waitForCode(ctx, signIn.replaced)
	if err != nil {
		return SignedInAccount{}, err
	}
	tokens, err := signIn.Provider.requestTokens(ctx, url.Values{
		"code":          {code},
		"code_verifier": {signIn.codeVerifier},
		"grant_type":    {"authorization_code"},
		"redirect_uri":  {signIn.redirectAddress},
	})
	if err != nil {
		return SignedInAccount{}, err
	}
	idToken := ""
	if tokens.IDToken != nil {
		idToken = *tokens.IDToken
	}
	identity, err := identityIn(idToken)
	if err != nil {
		return SignedInAccount{}, err
	}
	emailAddress := identity.Email
	if emailAddress == nil {
		emailAddress = identity.PreferredUsername
	}
	if emailAddress == nil {
		return SignedInAccount{}, errors.New("The sign-in didn't say which email address it was for.")
	}
	if tokens.RefreshToken == nil {
		return SignedInAccount{}, errors.New("The sign-in didn't allow Scritto to keep reading the mail.")
	}
	granted := signIn.Provider.scopes
	if tokens.Scope != nil {
		granted = *tokens.Scope
	}
	return SignedInAccount{EmailAddress: *emailAddress, RefreshToken: *tokens.RefreshToken, GrantedScopes: granted}, nil
}

func freshAccessToken(ctx context.Context, provider *BrowserSignInProvider, refreshToken string) (FreshToken, error) {
	request := url.Values{"refresh_token": {refreshToken}, "grant_type": {"refresh_token"}}
	if provider.scopesOnRefresh {
		request.Set("scope", provider.scopes)
	}
	tokens, err := provider.requestTokens(ctx, request)
	if err != nil {
		return FreshToken{}, err
	}
	// Round(0) keeps only the wall clock: Go's own clock stops while a Mac sleeps, so a token kept
	// overnight would still look fresh by it.
	fresh := FreshToken{AccessToken: tokens.AccessToken, ExpiresAt: time.Now().Round(0).Add(time.Duration(tokens.ExpiresIn) * time.Second)}
	if tokens.RefreshToken != nil && *tokens.RefreshToken != refreshToken {
		fresh.NewRefreshToken = tokens.RefreshToken
	}
	return fresh, nil
}

// refusalReason: Google and Microsoft say why in error_description, or else in error.
func refusalReason(answer any) string {
	reason := "no reason given"
	if description, isText := jsonAt(answer, "error_description").(string); isText {
		reason = description
	} else if code, isText := jsonAt(answer, "error").(string); isText {
		reason = code
	}
	// Microsoft adds trace and correlation ids on further lines.
	if lines := textLines(reason); len(lines) > 0 {
		reason = lines[0]
	}
	return strings.TrimSpace(reason)
}

// identityIn reads the identity token's claims without checking its signature:
// it came straight from the provider over TLS.
func identityIn(idToken string) (signInIdentity, error) {
	var identity signInIdentity
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return identity, errors.New("The sign-in sent no identity.")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return identity, err
	}
	return identity, json.Unmarshal(payload, &identity)
}

// codeFromRedirect takes the code from the redirect's query, like "state=...&code=...".
// found is false for a request that isn't the redirect.
func codeFromRedirect(query url.Values, expectedState string) (code string, found bool, err error) {
	if query.Has("error") {
		return "", true, fmt.Errorf("The sign-in was cancelled (%s).", query.Get("error"))
	}
	if !query.Has("code") {
		return "", false, nil
	}
	if !query.Has("state") || query.Get("state") != expectedState {
		return "", true, errors.New("The sign-in came back for another request.")
	}
	return query.Get("code"), true, nil
}

func randomText(length int) string {
	const alphanumeric = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	random := make([]byte, length)
	rand.Read(random)
	for index := range random {
		random[index] = alphanumeric[int(random[index])%len(alphanumeric)]
	}
	return string(random)
}
