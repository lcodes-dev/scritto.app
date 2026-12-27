package core

// A small JMAP client (RFC 8620 and 8621), for Fastmail.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

var jmapCapabilities = []string{
	"urn:ietf:params:jmap:core",
	"urn:ietf:params:jmap:mail",
	"urn:ietf:params:jmap:submission",
}

type jmapClient struct {
	ctx             context.Context
	token           string
	apiAddress      string
	downloadAddress string
	uploadAddress   string
	accountID       string
}

// jsonString is the value when it is a string, else "".
func jsonString(value any) string {
	text, _ := value.(string)
	return text
}

// connectJmap reads the session, which says where to call and which account holds the mail.
func connectJmap(ctx context.Context, sessionAddress string, token string) (*jmapClient, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, sessionAddress, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, errors.New("Couldn't reach the mail server.")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusUnauthorized {
		return nil, errors.New("The server didn't accept the API token.")
	}
	if response.StatusCode >= 400 {
		return nil, fmt.Errorf("the mail server answered %s", response.Status)
	}
	session, err := decodeJSONKeepingNumbers(response.Body)
	if err != nil {
		return nil, err
	}
	accountID := jsonString(jsonAt(session, "primaryAccounts", "urn:ietf:params:jmap:mail"))
	if accountID == "" {
		return nil, errors.New("The server has no mail account for this token.")
	}
	return &jmapClient{
		ctx:             ctx,
		token:           token,
		apiAddress:      jsonString(jsonAt(session, "apiUrl")),
		downloadAddress: jsonString(jsonAt(session, "downloadUrl")),
		uploadAddress:   jsonString(jsonAt(session, "uploadUrl")),
		accountID:       accountID,
	}, nil
}

func (client *jmapClient) send(method string, address string, contentType string, body []byte) (*http.Response, error) {
	request, err := http.NewRequestWithContext(client.ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+client.token)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode >= 400 {
		response.Body.Close()
		return nil, fmt.Errorf("the mail server answered %s", response.Status)
	}
	return response, nil
}

// call calls one method on the mail account and returns its answer. The error is a changeRefusedError
// when the server answered that it won't, and another one when it is in trouble or out of reach.
func (client *jmapClient) call(method string, arguments map[string]any) (any, error) {
	arguments["accountId"] = client.accountID
	request, _ := json.Marshal(map[string]any{
		"using":       jmapCapabilities,
		"methodCalls": []any{[]any{method, arguments, "0"}},
	})
	response, err := client.send(http.MethodPost, client.apiAddress, "application/json", request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	answer, err := decodeJSONKeepingNumbers(response.Body)
	if err != nil {
		return nil, err
	}
	first := jsonAt(answer, "methodResponses", 0)
	if jsonAt(first, 0) == "error" {
		kind := jsonString(jsonAt(first, 1, "type"))
		if kind == "" {
			kind = "unknown error"
		}
		if kind == "serverUnavailable" {
			return nil, errors.New("The mail server isn't available right now.")
		}
		return nil, changeRefusedError(fmt.Sprintf("The server refused %s: %s", method, kind))
	}
	return jsonAt(first, 1), nil
}

func (client *jmapClient) downloadMessage(blobID string) ([]byte, error) {
	address := strings.NewReplacer("{accountId}", client.accountID, "{blobId}", blobID, "{name}", "message.eml",
		"{type}", "message/rfc822").Replace(client.downloadAddress)
	response, err := client.send(http.MethodGet, address, "", nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return io.ReadAll(response.Body)
}

// uploadMessage returns the id of the uploaded blob.
func (client *jmapClient) uploadMessage(rawMessage []byte) (string, error) {
	address := strings.ReplaceAll(client.uploadAddress, "{accountId}", client.accountID)
	response, err := client.send(http.MethodPost, address, "message/rfc822", rawMessage)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	uploaded, err := decodeJSONKeepingNumbers(response.Body)
	if err != nil {
		return "", err
	}
	blobID := jsonString(jsonAt(uploaded, "blobId"))
	if blobID == "" {
		return "", errors.New("The server didn't keep the upload.")
	}
	return blobID, nil
}
