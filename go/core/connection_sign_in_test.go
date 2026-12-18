package core

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
)

func TestSigningInToAServiceWithPKCEKeepsItsTokens(t *testing.T) {
	tokenServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		request.ParseForm()
		if request.Form.Get("code") != "the-code" || request.Form.Get("code_verifier") == "" || request.Form.Has("client_secret") {
			response.WriteHeader(400)
			fmt.Fprint(response, `{"error":"invalid_grant"}`)
			return
		}
		fmt.Fprint(response, `{"access_token":"access","refresh_token":"refresh","expires_in":86399}`)
	}))
	defer tokenServer.Close()
	signIn, err := startPKCESignIn("linear", "Linear", "https://linear.example/authorize", tokenServer.URL, "client", url.Values{"scope": {"read"}})
	if err != nil {
		t.Fatal(err)
	}
	page, _ := url.Parse(signIn.Page)
	expectEqual(t, page.Query().Get("redirect_uri"), connectionRedirectAddress)
	go http.Get(connectionRedirectAddress + "?code=the-code&state=" + page.Query().Get("state"))
	tokens, err := signIn.finish(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	expectEqual(t, tokens.RefreshToken, "refresh")
	expectEqual(t, authorizationOf("linear", tokens), "Bearer access")
	expectEqual(t, authorizationOf("todoist", tokens), "access")
}

func TestAGitHubSignInIsRefreshedWithoutAClientSecret(t *testing.T) {
	tokenServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		request.ParseForm()
		if request.Form.Get("grant_type") != "refresh_token" || request.Form.Get("refresh_token") != "ghr_old" || request.Form.Has("client_secret") {
			response.WriteHeader(400)
			fmt.Fprint(response, `{"error":"bad_refresh_token"}`)
			return
		}
		fmt.Fprint(response, `{"access_token":"ghu_new","refresh_token":"ghr_new","expires_in":28800}`)
	}))
	defer tokenServer.Close()
	refreshAddresses = func(string) string { return tokenServer.URL }
	defer func() { refreshAddresses = func(address string) string { return address } }()
	fresh, err := refreshConnectionTokens(context.Background(), "github", connectionTokens{AccessToken: "ghu_old", RefreshToken: "ghr_old", ExpiresAt: 1, CanWrite: true})
	if err != nil {
		t.Fatal(err)
	}
	expectEqual(t, fresh.AccessToken, "ghu_new")
	expectEqual(t, fresh.RefreshToken, "ghr_new")
	expectEqual(t, fresh.CanWrite, true)
}

// GitHub takes back a refresh token once it's used: renewals asked for at once must use it only once.
func TestRenewalsAskedForAtOnceUseTheRefreshTokenOnce(t *testing.T) {
	var lock sync.Mutex
	valid, refreshes := "ghr_1", 0
	tokenServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		request.ParseForm()
		lock.Lock()
		defer lock.Unlock()
		if request.Form.Get("refresh_token") != valid {
			response.WriteHeader(400)
			fmt.Fprint(response, `{"error":"bad_refresh_token"}`)
			return
		}
		refreshes++
		valid = fmt.Sprintf("ghr_%d", refreshes+1)
		fmt.Fprintf(response, `{"access_token":"ghu_%d","refresh_token":"%s","expires_in":28800}`, refreshes+1, valid)
	}))
	defer tokenServer.Close()
	refreshAddresses = func(string) string { return tokenServer.URL }
	defer func() { refreshAddresses = func(address string) string { return address } }()
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	scritto.KeepPasswordsInMemory()
	connectionID := must[string](t)(insertConnection(scritto.changes, "github", "https://api.github.com", ""))
	scritto.secrets.Save(connectionID, connectionTokens{AccessToken: "ghu_1", RefreshToken: "ghr_1", ExpiresAt: 1}.kept())
	var wait sync.WaitGroup
	problems := make(chan error, 8)
	for range 8 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			authorization, err := scritto.connectionAuthorization(context.Background(), connectionID, "github")
			if err == nil && authorization != "ghu_2" {
				err = fmt.Errorf("authorization %s", authorization)
			}
			problems <- err
		}()
	}
	wait.Wait()
	close(problems)
	for err := range problems {
		if err != nil {
			t.Fatal(err)
		}
	}
	expectEqual(t, refreshes, 1)
}

func TestASignInGitHubEndedShowsInOverviewAndConnections(t *testing.T) {
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	scritto.KeepPasswordsInMemory()
	connectionID := must[string](t)(insertConnection(scritto.changes, "github", "https://api.github.com", ""))
	scritto.secrets.Save(connectionID, connectionTokens{AccessToken: "ghu_1"}.kept())
	problem := "GitHub ended the sign-in. Connect again."
	if err := recordSyncResult(scritto.changes, connectionID, &problem); err != nil {
		t.Fatal(err)
	}
	today := must[TodayScreen](t)(scritto.ReadTodayScreen())
	expectEqual(t, len(today.SignedOut), 1)
	expectEqual(t, today.SignedOut[0].Name, "GitHub")
	connections := must[ConnectionsScreen](t)(scritto.ReadConnectionsScreen())
	expectEqual(t, connections.Connected[0].NeedsReconnecting, true)
	expectEqual(t, connections.Connected[0].NeedsSignIn, false)
	unreachable := "GitHub can't be reached."
	recordSyncResult(scritto.changes, connectionID, &unreachable)
	expectEqual(t, len(must[TodayScreen](t)(scritto.ReadTodayScreen()).SignedOut), 0)
}
