package core

// Signing in to GitHub, Linear and Todoist in the browser, instead of pasting a token. None needs a
// secret kept by Scritto: GitHub shows a code to type on its device page, Linear and Todoist come back
// to this computer with a code (PKCE). Jira still asks for a token.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The client ids are set when building, from .env.local; empty means the service connects with a token only.
var (
	githubClientID  string
	linearClientID  string
	todoistClientID string
)

// connectionRedirectAddress is where Linear and Todoist send the browser back; it's registered with each.
const connectionRedirectAddress = "http://127.0.0.1:47615/callback"

// ConnectionSignIn is a sign-in waiting for the person in the browser.
type ConnectionSignIn struct {
	Service string
	// ConnectionID is the connection signing in again, for permission to write; empty for a new one.
	ConnectionID string
	// Page is what the browser opens.
	Page string
	// UserCode is what the person types on GitHub's page.
	UserCode string
	finish   func(ctx context.Context) (connectionTokens, error)
}

// finishTimeout ends a sign-in nobody will finish, freeing the address it listens on.
func (signIn *ConnectionSignIn) finishTimeout() {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	signIn.finish(ctx)
}

// connectionTokens are kept as the connection's secret, after "oauth:", when they came from a sign-in.
type connectionTokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken,omitempty"`
	// ExpiresAt is in Unix seconds; 0 when the token doesn't expire.
	ExpiresAt int64 `json:"expiresAt,omitempty"`
	// CanWrite: the sign-in asked for permission to write, which the first Linear and Todoist sign-ins didn't.
	CanWrite bool `json:"canWrite,omitempty"`
}

const signedInTokenPrefix = "oauth:"

// CanSignInTo is whether this build can sign in to the service in the browser.
func CanSignInTo(service string) bool {
	switch service {
	case "github":
		return githubClientID != ""
	case "linear":
		return linearClientID != ""
	case "todoist":
		return todoistClientID != ""
	}
	return false
}

func startConnectionSignIn(ctx context.Context, service string) (*ConnectionSignIn, error) {
	switch service {
	case "github":
		return startGitHubDeviceSignIn(ctx)
	case "linear":
		return startPKCESignIn(service, "Linear", "https://linear.app/oauth/authorize", "https://api.linear.app/oauth/token",
			linearClientID, url.Values{"scope": {"read,write"}, "prompt": {"consent"}})
	case "todoist":
		return startPKCESignIn(service, "Todoist", "https://app.todoist.com/oauth/authorize", "https://api.todoist.com/oauth/access_token",
			todoistClientID, url.Values{"scope": {"data:read_write"}})
	}
	return nil, fmt.Errorf("%s connects with a token.", service)
}

// startGitHubDeviceSignIn asks GitHub for a code the person types on github.com/login/device.
func startGitHubDeviceSignIn(ctx context.Context) (*ConnectionSignIn, error) {
	answer, err := postForm(ctx, "https://github.com/login/device/code", url.Values{"client_id": {githubClientID}, "scope": {"repo"}})
	if err != nil {
		return nil, fmt.Errorf("GitHub can't be reached.")
	}
	deviceCode := jsonText(jsonAt(answer, "device_code"))
	if deviceCode == "" {
		return nil, fmt.Errorf("GitHub didn't start the sign-in (%s).", jsonText(jsonAt(answer, "error_description")))
	}
	interval := time.Duration(max(jsonNumber(jsonAt(answer, "interval")), 5)) * time.Second
	expiresIn := time.Duration(max(jsonNumber(jsonAt(answer, "expires_in")), 60)) * time.Second
	finish := func(ctx context.Context) (connectionTokens, error) {
		ctx, cancel := context.WithTimeout(ctx, expiresIn)
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return connectionTokens{}, errors.New("The sign-in took too long. Please try again.")
			case <-time.After(interval):
			}
			answer, err := postForm(ctx, "https://github.com/login/oauth/access_token", url.Values{"client_id": {githubClientID},
				"device_code": {deviceCode}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}})
			if err != nil {
				continue
			}
			switch jsonText(jsonAt(answer, "error")) {
			case "":
				return tokensIn(answer), nil
			case "authorization_pending":
			case "slow_down":
				interval += 5 * time.Second
			case "access_denied":
				return connectionTokens{}, errors.New("The sign-in was cancelled on GitHub.")
			default:
				return connectionTokens{}, fmt.Errorf("GitHub didn't accept the sign-in (%s).", jsonText(jsonAt(answer, "error_description")))
			}
		}
	}
	return &ConnectionSignIn{Service: "github", Page: jsonText(jsonAt(answer, "verification_uri")),
		UserCode: jsonText(jsonAt(answer, "user_code")), finish: finish}, nil
}

// startPKCESignIn listens on the registered loopback address for the code the browser brings back.
func startPKCESignIn(service string, name string, signInPage string, tokenAddress string, clientID string, extra url.Values) (*ConnectionSignIn, error) {
	listener, err := net.Listen("tcp", strings.TrimPrefix(strings.TrimSuffix(connectionRedirectAddress, "/callback"), "http://"))
	if err != nil {
		return nil, errors.New("Another sign-in is open. Finish or close it, then try again.")
	}
	codeVerifier := randomText(64)
	state := randomText(24)
	challenge := sha256.Sum256([]byte(codeVerifier))
	parameters := url.Values{
		"client_id":             {clientID},
		"redirect_uri":          {connectionRedirectAddress},
		"response_type":         {"code"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"state":                 {state},
	}
	for key, values := range extra {
		parameters[key] = values
	}
	redirects := make(chan codeOrProblem, 1)
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		code, found, err := codeFromRedirect(request.URL.Query(), state)
		if !found {
			http.NotFound(response, request)
			return
		}
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(response, `<html><body style="font-family: sans-serif; padding: 40px"><h2>%s is connected</h2>`+
			`<p>You can close this tab and go back to Scritto.</p></body></html>`, name)
		select {
		case redirects <- codeOrProblem{code: code, problem: err}:
		default:
		}
	})}
	go server.Serve(listener)
	finish := func(ctx context.Context) (connectionTokens, error) {
		defer server.Close()
		ctx, cancel := context.WithTimeout(ctx, longestSignIn)
		defer cancel()
		var code string
		select {
		case redirect := <-redirects:
			if redirect.problem != nil {
				return connectionTokens{}, redirect.problem
			}
			code = redirect.code
		case <-ctx.Done():
			return connectionTokens{}, errors.New("The sign-in took too long. Please try again.")
		}
		answer, err := postForm(ctx, tokenAddress, url.Values{"client_id": {clientID}, "code": {code}, "code_verifier": {codeVerifier},
			"grant_type": {"authorization_code"}, "redirect_uri": {connectionRedirectAddress}})
		if err != nil {
			return connectionTokens{}, fmt.Errorf("%s can't be reached.", name)
		}
		tokens := tokensIn(answer)
		if tokens.AccessToken == "" {
			return connectionTokens{}, fmt.Errorf("%s didn't accept the sign-in (%s).", name, refusalReason(answer))
		}
		return tokens, nil
	}
	return &ConnectionSignIn{Service: service, Page: signInPage + "?" + parameters.Encode(), finish: finish}, nil
}

// refreshConnectionTokens asks the service for a new access token: Linear's last a day, GitHub's eight hours.
// GitHub needs no client secret here because its tokens come from the device sign-in.
func refreshConnectionTokens(ctx context.Context, service string, tokens connectionTokens) (connectionTokens, error) {
	var name, tokenAddress, clientID string
	switch service {
	case "linear":
		name, tokenAddress, clientID = "Linear", "https://api.linear.app/oauth/token", linearClientID
	case "github":
		name, tokenAddress, clientID = "GitHub", "https://github.com/login/oauth/access_token", githubClientID
	}
	if name == "" || tokens.RefreshToken == "" {
		return tokens, errors.New("The sign-in ran out. Connect again.")
	}
	answer, err := postForm(ctx, refreshAddresses(tokenAddress), url.Values{"client_id": {clientID},
		"refresh_token": {tokens.RefreshToken}, "grant_type": {"refresh_token"}})
	if err != nil {
		return tokens, fmt.Errorf("%s can't be reached.", name)
	}
	fresh := tokensIn(answer)
	if fresh.AccessToken == "" {
		return tokens, fmt.Errorf("%s ended the sign-in. Connect again.", name)
	}
	if fresh.RefreshToken == "" {
		fresh.RefreshToken = tokens.RefreshToken
	}
	fresh.CanWrite = tokens.CanWrite
	return fresh, nil
}

// refreshAddresses lets tests send token refreshes to a fake server.
var refreshAddresses = func(address string) string { return address }

func tokensIn(answer any) connectionTokens {
	tokens := connectionTokens{AccessToken: jsonText(jsonAt(answer, "access_token")), RefreshToken: jsonText(jsonAt(answer, "refresh_token"))}
	if expiresIn := jsonNumber(jsonAt(answer, "expires_in")); expiresIn > 0 {
		tokens.ExpiresAt = time.Now().Unix() + int64(expiresIn)
	}
	return tokens
}

func (tokens connectionTokens) kept() string {
	encoded, _ := json.Marshal(tokens)
	return signedInTokenPrefix + string(encoded)
}

// authorizationOf is the token as the service's API wants it: Linear wants "Bearer" before a signed-in token.
func authorizationOf(service string, tokens connectionTokens) string {
	if service == "linear" {
		return "Bearer " + tokens.AccessToken
	}
	return tokens.AccessToken
}

func postForm(ctx context.Context, address string, form url.Values) (any, error) {
	request, err := http.NewRequestWithContext(ctx, "POST", address, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Scritto")
	response, err := serviceClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return decodeJSONKeepingNumbers(response.Body)
}

func jsonNumber(value any) int {
	var number int
	fmt.Sscan(jsonText(value), &number)
	return number
}

// ProbeConnectionSignIns starts each sign-in as far as it goes without the person: GitHub hands out a
// code, Linear and Todoist show their sign-in page or say what's wrong with the app's registration.
func ProbeConnectionSignIns(ctx context.Context) []string {
	results := []string{}
	for _, service := range []string{"github", "linear", "todoist"} {
		if !CanSignInTo(service) {
			results = append(results, service+": no client id in this build")
			continue
		}
		signIn, err := startConnectionSignIn(ctx, service)
		if err != nil {
			results = append(results, service+": "+err.Error())
			continue
		}
		if service == "github" {
			results = append(results, fmt.Sprintf("github: device code given, page %s", signIn.Page))
			continue
		}
		request, _ := http.NewRequestWithContext(ctx, "GET", signIn.Page, nil)
		request.Header.Set("User-Agent", browserUserAgent)
		client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		response, err := client.Do(request)
		if err != nil {
			results = append(results, service+": can't be reached")
		} else {
			body := make([]byte, 4000)
			read, _ := io.ReadFull(response.Body, body)
			response.Body.Close()
			text := strings.ToLower(string(body[:read]))
			hint := ""
			for _, word := range []string{"invalid", "redirect", "client", "error", "not found"} {
				if index := strings.Index(text, word); index >= 0 && hint == "" {
					hint = strings.Join(strings.Fields(string(body[max(0, index-60):min(read, index+120)])), " ")
				}
			}
			results = append(results, fmt.Sprintf("%s: %d %s %s", service, response.StatusCode, response.Header.Get("Location"), hint))
		}
		signIn.finishTimeout()
	}
	return results
}
