package core

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTheEmailAddressIsReadFromTheIdentityToken(t *testing.T) {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"me@example.com","sub":"1"}`))
	identity := must[signInIdentity](t)(identityIn("header." + payload + ".signature"))
	expectEqual(t, *identity.Email, "me@example.com")
}

func TestASignInWithoutTheMailScopeIsRefused(t *testing.T) {
	onlyEmail := "openid https://www.googleapis.com/auth/userinfo.email"
	withMail := onlyEmail + " https://mail.google.com/"
	expectEqual(t, gmailSignIn.checkScope(&onlyEmail) != nil, true)
	expectEqual(t, gmailSignIn.checkScope(&withMail), nil)
	expectEqual(t, gmailSignIn.checkScope(nil), nil)
}

func TestARefusalSaysWhyInOneLine(t *testing.T) {
	microsoft := map[string]any{
		"error":             "invalid_grant",
		"error_description": "AADSTS70000: The grant expired.\r\nTrace ID: 1\r\nCorrelation ID: 2",
	}
	expectEqual(t, refusalReason(microsoft), "AADSTS70000: The grant expired.")
	expectEqual(t, refusalReason(map[string]any{"error": "invalid_client"}), "invalid_client")
}

func TestTheCodeIsTakenFromTheRedirectOnlyWhenTheStateMatches(t *testing.T) {
	request := "GET /?state=abc&code=4%2F0Ab&scope=email HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n"
	code, found, err := codeFromRedirect(request, "abc")
	expectEqual(t, code, "4/0Ab")
	expectEqual(t, found && err == nil, true)
	_, found, err = codeFromRedirect(request, "other")
	expectEqual(t, found && err != nil, true)
	_, found, _ = codeFromRedirect("GET /favicon.ico HTTP/1.1\r\n", "abc")
	expectEqual(t, found, false)
	_, found, err = codeFromRedirect("GET /?error=access_denied&state=abc HTTP/1.1\r\n", "abc")
	expectEqual(t, found && err != nil, true)
}

func TestAnAccessTokenIsUsedUntilAMinuteBeforeItExpires(t *testing.T) {
	refreshes := 0
	tokenServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		refreshes++
		expiresIn := 3600
		if refreshes == 2 {
			expiresIn = 30
		}
		fmt.Fprintf(response, `{"access_token": "token-%d", "expires_in": %d}`, refreshes, expiresIn)
	}))
	defer tokenServer.Close()
	clientID := "client"
	provider := BrowserSignInProvider{Name: "Test", tokenAddress: tokenServer.URL, clientID: &clientID}
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	scritto.KeepPasswordsInMemory()
	scritto.secrets.Save("account", "refresh-token")
	fresh := func() string {
		return must[string](t)(scritto.freshAccessToken(context.Background(), &provider, "account"))
	}
	expectEqual(t, fresh(), "token-1")
	expectEqual(t, fresh(), "token-1")
	scritto.accessTokens["account"] = FreshToken{AccessToken: "token-1", ExpiresAt: time.Now().Add(50 * time.Second)}
	expectEqual(t, fresh(), "token-2")
	expectEqual(t, fresh(), "token-3")
}
