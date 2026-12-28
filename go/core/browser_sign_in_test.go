package core

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestTheEmailAddressIsReadFromTheIdentityToken(t *testing.T) {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"me@example.com","sub":"1"}`))
	identity := must[signInIdentity](t)(identityIn("header." + payload + ".signature"))
	expectEqual(t, *identity.Email, "me@example.com")
}

func TestASignInWithoutTheCalendarScopeIsRefused(t *testing.T) {
	onlyEmail := "openid https://www.googleapis.com/auth/userinfo.email"
	withCalendar := onlyEmail + " https://www.googleapis.com/auth/calendar"
	expectEqual(t, googleCalendarSignIn.checkScope(&onlyEmail) != nil, true)
	expectEqual(t, googleCalendarSignIn.checkScope(&withCalendar), nil)
	expectEqual(t, googleCalendarSignIn.checkScope(nil), nil)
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
	query := func(text string) url.Values { return must[url.Values](t)(url.ParseQuery(text)) }
	redirect := query("state=abc&code=4%2F0Ab&scope=email")
	code, found, err := codeFromRedirect(redirect, "abc")
	expectEqual(t, code, "4/0Ab")
	expectEqual(t, found && err == nil, true)
	_, found, err = codeFromRedirect(redirect, "other")
	expectEqual(t, found && err != nil, true)
	_, found, _ = codeFromRedirect(query(""), "abc")
	expectEqual(t, found, false)
	_, found, err = codeFromRedirect(query("error=access_denied&state=abc"), "abc")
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
	if expiry := scritto.accessTokens["account"].ExpiresAt.String(); strings.Contains(expiry, "m=") {
		t.Errorf("the expiry %s goes by Go's own clock, which stops while the computer sleeps", expiry)
	}
	scritto.accessTokens["account"] = FreshToken{AccessToken: "token-1", ExpiresAt: time.Now().Add(50 * time.Second)}
	expectEqual(t, fresh(), "token-2")
	expectEqual(t, fresh(), "token-3")
}

func signInProviderForTests(t *testing.T) *BrowserSignInProvider {
	identity := base64.RawURLEncoding.EncodeToString([]byte(`{"email": "anna@example.com"}`))
	tokenServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		fmt.Fprintf(response, `{"access_token": "access", "refresh_token": "refresh", "id_token": "header.%s.signature"}`, identity)
	}))
	t.Cleanup(tokenServer.Close)
	clientID := "client"
	return &BrowserSignInProvider{Name: "Test", signInPage: "https://example.com/sign-in", tokenAddress: tokenServer.URL, clientID: &clientID}
}

func TestABrowserConnectionThatSendsNothingDoesNotHoldUpTheSignIn(t *testing.T) {
	signIn := must[*SignInInProgress](t)(startSignIn(signInProviderForTests(t), nil))
	silent := must[net.Conn](t)(net.Dial("tcp", strings.TrimPrefix(signIn.redirectAddress, "http://")))
	defer silent.Close()
	go http.Get(signIn.redirectAddress + "/?state=" + signIn.state + "&code=the-code")

	account := must[SignedInAccount](t)(finishSignIn(context.Background(), signIn))
	expectEqual(t, account.EmailAddress, "anna@example.com")
	expectEqual(t, account.RefreshToken, "refresh")
}

func TestStartingAnotherSignInEndsTheOneBefore(t *testing.T) {
	googleClientID = "client"
	t.Cleanup(func() { googleClientID = "" })
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	must[string](t)(scritto.StartBrowserSignIn("google-calendar"))
	first := scritto.browserSignIn
	finished := make(chan error, 1)
	go func() {
		_, err := finishSignIn(context.Background(), first)
		finished <- err
	}()
	must[string](t)(scritto.StartBrowserSignIn("google-calendar"))

	expectEqual(t, <-finished, ErrSignInReplaced)
	_, err := http.Get(first.redirectAddress)
	expectEqual(t, err != nil, true)
}

func TestGmailSignsInWithAnAppPassword(t *testing.T) {
	password := must[string](t)(passwordFor("gmail", " abcd efgh\u00a0ijkl mnop "))
	expectEqual(t, password, "abcdefghijklmnop")
	_, err := passwordFor("gmail", "my usual password")
	expectEqual(t, err != nil, true)
	expectEqual(t, must[string](t)(passwordFor("icloud", "abcd-efgh ")), "abcd-efgh ")

	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	scritto.KeepPasswordsInMemory()
	scritto.secrets.Save("account", password)
	expectEqual(t, must[SignIn](t)(scritto.signInFor(context.Background(), "account", "gmail")), SignIn{Secret: password})
}

func TestGmailAccountsFromBeforeAppPasswordsKeepTheirToken(t *testing.T) {
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	scritto.KeepPasswordsInMemory()
	scritto.secrets.Save("account", "1//09-the-refresh-token-of-the-browser-sign-in")
	scritto.accessTokens["account"] = FreshToken{AccessToken: "token", ExpiresAt: time.Now().Add(time.Hour)}
	expectEqual(t, must[SignIn](t)(scritto.signInFor(context.Background(), "account", "gmail")), SignIn{Secret: "token", IsAccessToken: true})
}
