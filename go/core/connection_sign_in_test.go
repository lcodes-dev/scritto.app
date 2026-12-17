package core

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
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
