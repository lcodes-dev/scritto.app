// Package imap is the small part of IMAP4rev1 Scritto uses: signing in,
// listing folders, selecting, searching and fetching by UID, changing flags,
// copying, moving, appending and IDLE.
package imap

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

const connectTimeout = 20 * time.Second

// A command that gets no answer in time fails, so a connection lost while the computer slept
// is noticed at once. Fetching message bodies may take longer.
const (
	commandTimeout      = time.Minute
	bodyFetchingTimeout = 5 * time.Minute
)

// Client is one signed-in connection to a server.
type Client struct {
	connection   net.Conn
	reader       *bufio.Reader
	tagNumber    int
	capabilities []string
}

// RefusedError is a NO or BAD answer: the server understood and refused.
type RefusedError struct {
	Status string
	Text   string
}

func (refused RefusedError) Error() string {
	return refused.Status + " " + refused.Text
}

// Response is one line from the server, with its literals.
type Response struct {
	// Tag is "*" for untagged data, "+" for a continuation, or the command's tag.
	Tag string
	// Number is the message number of "* 5 EXISTS" or "* 5 FETCH".
	Number uint32
	// Kind is "OK", "NO", "BAD", "BYE", "CAPABILITY", "LIST", "SEARCH", "EXISTS", "FETCH"...
	Kind string
	// Code is the bracketed code of a status line, such as [UIDVALIDITY 7].
	Code []Value
	Text string
	// Fields are the values after the kind, such as the FETCH list.
	Fields []Value
}

// Value is an atom, a string (quoted or literal), NIL or a list.
type Value struct {
	Atom   string
	Text   []byte
	IsText bool
	IsNil  bool
	IsList bool
	List   []Value
}

func (value Value) String() string {
	if value.IsText {
		return string(value.Text)
	}
	return value.Atom
}

// IsOnThisComputer: a server on this computer (a bridge app, or a test server).
func IsOnThisComputer(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// Connect connects with TLS from the start, or on port 143 with STARTTLS, which the server must
// offer. A server on this computer is reached with STARTTLS when it offers it, else without TLS;
// its certificate is accepted as it is, as the connection never leaves the computer.
func Connect(ctx context.Context, host string, port int) (*Client, error) {
	dialContext, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	address := net.JoinHostPort(host, strconv.Itoa(port))
	connection, err := (&net.Dialer{}).DialContext(dialContext, "tcp", address)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("%s didn't answer on port %d.", host, port)
		}
		return nil, fmt.Errorf("Couldn't reach %s on port %d.", host, port)
	}
	client := &Client{connection: connection, reader: bufio.NewReader(connection)}
	isThisComputer := IsOnThisComputer(host)
	if !isThisComputer && port != 143 {
		secure := tls.Client(connection, &tls.Config{ServerName: host})
		if err := secure.HandshakeContext(dialContext); err != nil {
			connection.Close()
			return nil, fmt.Errorf("Couldn't open a secure connection to %s on port %d.", host, port)
		}
		client.useConnection(secure)
		if _, err := client.readGreeting(host); err != nil {
			connection.Close()
			return nil, err
		}
		return client, nil
	}
	greeting, err := client.readGreeting(host)
	if err != nil {
		connection.Close()
		return nil, err
	}
	offersStartTLS := GreetingOffersStartTLS(greeting)
	if !offersStartTLS && !isThisComputer {
		offersStartTLS, _ = client.Has("STARTTLS")
	}
	if !offersStartTLS {
		if isThisComputer {
			return client, nil
		}
		connection.Close()
		return nil, fmt.Errorf("%s doesn't offer STARTTLS on port %d, so Scritto won't send the password there.", host, port)
	}
	if _, err := client.Run("STARTTLS"); err != nil {
		connection.Close()
		return nil, err
	}
	secure := tls.Client(connection, &tls.Config{ServerName: host, InsecureSkipVerify: isThisComputer})
	if err := secure.HandshakeContext(dialContext); err != nil {
		connection.Close()
		return nil, fmt.Errorf("Couldn't open a secure connection to %s.", host)
	}
	client.useConnection(secure)
	return client, nil
}

func (client *Client) useConnection(connection net.Conn) {
	client.connection = connection
	client.reader = bufio.NewReader(connection)
	client.capabilities = nil
}

func (client *Client) readGreeting(host string) (Response, error) {
	client.connection.SetReadDeadline(time.Now().Add(connectTimeout))
	defer client.connection.SetReadDeadline(time.Time{})
	greeting, err := client.readResponse()
	if err != nil {
		return greeting, fmt.Errorf("%s closed the connection.", host)
	}
	return greeting, nil
}

// GreetingOffersStartTLS: the greeting's capability code names STARTTLS.
func GreetingOffersStartTLS(greeting Response) bool {
	if len(greeting.Code) == 0 || !strings.EqualFold(greeting.Code[0].Atom, "CAPABILITY") {
		return false
	}
	for _, capability := range greeting.Code[1:] {
		if strings.EqualFold(capability.Atom, "STARTTLS") {
			return true
		}
	}
	return false
}

// Login signs in with a password.
func (client *Client) Login(userName string, password string) error {
	_, err := client.Run("LOGIN", Quoted(userName), Quoted(password))
	return signInError(err)
}

// SignInWithAccessToken signs in with a token from a browser sign-in (Gmail, Outlook).
func (client *Client) SignInWithAccessToken(emailAddress string, accessToken string) error {
	answer := "user=" + emailAddress + "\x01auth=Bearer " + accessToken + "\x01\x01"
	_, err := client.runWithContinuation("AUTHENTICATE XOAUTH2", func(Response) string {
		return encodeBase64(answer)
	})
	return signInError(err)
}

func signInError(err error) error {
	if err != nil {
		return fmt.Errorf("The server didn't accept the sign-in: %v", err)
	}
	return nil
}

// Capabilities asks the server what it can do, once per connection.
func (client *Client) Capabilities() ([]string, error) {
	if client.capabilities != nil {
		return client.capabilities, nil
	}
	responses, err := client.Run("CAPABILITY")
	if err != nil {
		return nil, err
	}
	client.capabilities = []string{}
	for _, response := range responses {
		if response.Kind == "CAPABILITY" {
			for _, field := range response.Fields {
				client.capabilities = append(client.capabilities, strings.ToUpper(field.Atom))
			}
		}
	}
	return client.capabilities, nil
}

func (client *Client) Has(capability string) (bool, error) {
	capabilities, err := client.Capabilities()
	if err != nil {
		return false, err
	}
	for _, known := range capabilities {
		if known == capability {
			return true, nil
		}
	}
	return false, nil
}

// Folder is one LIST answer.
type Folder struct {
	Name       string
	Attributes []string
}

func (client *Client) List() ([]Folder, error) {
	responses, err := client.Run(`LIST "" "*"`)
	if err != nil {
		return nil, err
	}
	var folders []Folder
	for _, response := range responses {
		if response.Kind != "LIST" || len(response.Fields) < 3 {
			continue
		}
		folder := Folder{Name: response.Fields[2].String()}
		for _, attribute := range response.Fields[0].List {
			folder.Attributes = append(folder.Attributes, attribute.Atom)
		}
		folders = append(folders, folder)
	}
	return folders, nil
}

func (client *Client) Create(folder string) error {
	_, err := client.Run("CREATE", Quoted(folder))
	return err
}

// SelectedFolder is what SELECT tells about a folder.
type SelectedFolder struct {
	Exists        uint32
	UIDValidity   uint32
	UIDNext       uint32
	HighestModseq uint64
}

// Select opens a folder; with condstore the server reports its change number.
func (client *Client) Select(folder string, condstore bool) (SelectedFolder, error) {
	arguments := []any{Quoted(folder)}
	if condstore {
		arguments = append(arguments, "(CONDSTORE)")
	}
	responses, err := client.Run("SELECT", arguments...)
	var selected SelectedFolder
	if err != nil {
		return selected, err
	}
	for _, response := range responses {
		if response.Kind == "EXISTS" {
			selected.Exists = response.Number
		}
		if len(response.Code) >= 2 {
			number, _ := strconv.ParseUint(response.Code[1].Atom, 10, 64)
			switch strings.ToUpper(response.Code[0].Atom) {
			case "UIDVALIDITY":
				selected.UIDValidity = uint32(number)
			case "UIDNEXT":
				selected.UIDNext = uint32(number)
			case "HIGHESTMODSEQ":
				selected.HighestModseq = number
			}
		}
	}
	return selected, nil
}

// UIDSearch returns the UIDs matching the criteria, such as "ALL".
func (client *Client) UIDSearch(criteria string) ([]uint32, error) {
	responses, err := client.Run("UID SEARCH " + criteria)
	if err != nil {
		return nil, err
	}
	uids := []uint32{}
	for _, response := range responses {
		if response.Kind != "SEARCH" {
			continue
		}
		for _, field := range response.Fields {
			if uid, err := strconv.ParseUint(field.Atom, 10, 32); err == nil {
				uids = append(uids, uint32(uid))
			}
		}
	}
	return uids, nil
}

// Fetched is one FETCH answer's items, by name ("UID", "FLAGS", "ENVELOPE", "BODY[]").
type Fetched struct {
	Items map[string]Value
}

func (fetched Fetched) UID() (uint32, bool) {
	value, found := fetched.Items["UID"]
	if !found {
		return 0, false
	}
	uid, err := strconv.ParseUint(value.Atom, 10, 32)
	return uint32(uid), err == nil
}

func (fetched Fetched) HasFlag(flag string) bool {
	for _, value := range fetched.Items["FLAGS"].List {
		if strings.EqualFold(value.Atom, flag) {
			return true
		}
	}
	return false
}

// MessageIDHeader is the envelope's Message-ID, as written.
func (fetched Fetched) MessageIDHeader() string {
	envelope := fetched.Items["ENVELOPE"].List
	if len(envelope) < 10 || envelope[9].IsNil {
		return ""
	}
	return envelope[9].String()
}

func (fetched Fetched) Body() ([]byte, bool) {
	value, found := fetched.Items["BODY[]"]
	return value.Text, found && !value.IsNil
}

// UIDFetch fetches items, such as "(UID FLAGS)", for a UID set such as "1:*" or "4,7".
func (client *Client) UIDFetch(uidSet string, items string) ([]Fetched, error) {
	responses, err := client.Run("UID FETCH " + uidSet + " " + items)
	if err != nil {
		return nil, err
	}
	var fetched []Fetched
	for _, response := range responses {
		if response.Kind != "FETCH" || len(response.Fields) == 0 {
			continue
		}
		items := map[string]Value{}
		list := response.Fields[0].List
		for index := 0; index+1 < len(list); index += 2 {
			items[strings.ToUpper(list[index].Atom)] = list[index+1]
		}
		fetched = append(fetched, Fetched{Items: items})
	}
	return fetched, nil
}

// UIDStore changes flags, such as "+FLAGS.SILENT (\Seen)".
func (client *Client) UIDStore(uidSet string, change string) error {
	_, err := client.Run("UID STORE " + uidSet + " " + change)
	return err
}

func (client *Client) UIDCopy(uidSet string, folder string) error {
	_, err := client.Run("UID COPY "+uidSet, Quoted(folder))
	return err
}

func (client *Client) UIDMove(uidSet string, folder string) error {
	_, err := client.Run("UID MOVE "+uidSet, Quoted(folder))
	return err
}

func (client *Client) Expunge() error {
	_, err := client.Run("EXPUNGE")
	return err
}

// Append adds a message to a folder, with flags such as "(\Seen)".
func (client *Client) Append(folder string, flags string, message []byte) error {
	_, err := client.Run("APPEND", Quoted(folder), flags, Literal(message))
	return err
}

// Idle waits until the selected folder changes, the wait is over or ctx is done.
// It returns whether the server told of a change.
func (client *Client) Idle(ctx context.Context, longest time.Duration) (bool, error) {
	tag := client.nextTag()
	if err := client.write(tag + " IDLE\r\n"); err != nil {
		return false, err
	}
	for {
		response, err := client.readResponse()
		if err != nil {
			return false, err
		}
		if response.Tag == "+" {
			break
		}
		if response.Tag == tag {
			return false, RefusedError{Status: response.Kind, Text: response.Text}
		}
	}
	stop := context.AfterFunc(ctx, func() { client.connection.SetReadDeadline(time.Now()) })
	defer stop()
	client.connection.SetReadDeadline(time.Now().Add(longest))
	hasNews := false
	for !hasNews {
		response, err := client.readResponse()
		if err != nil {
			var networkError net.Error
			if errors.As(err, &networkError) && networkError.Timeout() {
				break
			}
			return false, err
		}
		hasNews = response.Kind == "EXISTS" || response.Kind == "EXPUNGE" || response.Kind == "FETCH"
	}
	client.connection.SetReadDeadline(time.Time{})
	if err := client.write("DONE\r\n"); err != nil {
		return hasNews, err
	}
	_, err := client.readUntilTagged(tag)
	return hasNews, err
}

func (client *Client) Logout() {
	client.connection.SetDeadline(time.Now().Add(5 * time.Second))
	client.Run("LOGOUT")
	client.connection.Close()
}

func (client *Client) Close() error {
	return client.connection.Close()
}

// Quoted is an argument sent as a quoted string, or as a literal when it can't be quoted.
type Quoted string

// Literal is an argument sent as a literal.
type Literal []byte

func (client *Client) nextTag() string {
	client.tagNumber++
	return "S" + strconv.Itoa(client.tagNumber)
}

// Run sends a command and returns the untagged responses that came before its OK.
// Arguments are plain text, Quoted or Literal.
func (client *Client) Run(command string, arguments ...any) ([]Response, error) {
	timeout := commandTimeout
	if strings.HasPrefix(command, "UID FETCH") && strings.Contains(command, "BODY") {
		timeout = bodyFetchingTimeout
	}
	client.connection.SetReadDeadline(time.Now().Add(timeout))
	defer client.connection.SetReadDeadline(time.Time{})
	tag := client.nextTag()
	line := tag + " " + command
	for _, argument := range arguments {
		var literal []byte
		switch argument := argument.(type) {
		case string:
			line += " " + argument
			continue
		case Quoted:
			if canQuote(string(argument)) {
				line += " " + quote(string(argument))
				continue
			}
			literal = []byte(argument)
		case Literal:
			literal = argument
		}
		if err := client.write(line + " {" + strconv.Itoa(len(literal)) + "}\r\n"); err != nil {
			return nil, err
		}
		if err := client.waitForContinuation(tag); err != nil {
			return nil, err
		}
		if _, err := client.connection.Write(literal); err != nil {
			return nil, err
		}
		line = ""
	}
	if err := client.write(line + "\r\n"); err != nil {
		return nil, err
	}
	return client.readUntilTagged(tag)
}

func (client *Client) runWithContinuation(command string, answer func(Response) string) ([]Response, error) {
	tag := client.nextTag()
	if err := client.write(tag + " " + command + "\r\n"); err != nil {
		return nil, err
	}
	var untagged []Response
	for {
		response, err := client.readResponse()
		if err != nil {
			return untagged, err
		}
		switch response.Tag {
		case "+":
			if err := client.write(answer(response) + "\r\n"); err != nil {
				return untagged, err
			}
			// A second challenge explains a refusal; an empty answer ends the exchange.
			answer = func(Response) string { return "" }
		case tag:
			return untagged, statusError(response)
		default:
			untagged = append(untagged, response)
		}
	}
}

func (client *Client) waitForContinuation(tag string) error {
	for {
		response, err := client.readResponse()
		if err != nil {
			return err
		}
		if response.Tag == "+" {
			return nil
		}
		if response.Tag == tag {
			return statusError(response)
		}
	}
}

func (client *Client) readUntilTagged(tag string) ([]Response, error) {
	var untagged []Response
	for {
		response, err := client.readResponse()
		if err != nil {
			return untagged, err
		}
		if response.Tag == tag {
			return untagged, statusError(response)
		}
		if response.Tag == "*" && response.Kind == "CAPABILITY" {
			client.capabilities = nil
		}
		untagged = append(untagged, response)
	}
}

func statusError(response Response) error {
	if response.Kind == "OK" {
		return nil
	}
	return RefusedError{Status: response.Kind, Text: response.Text}
}

func (client *Client) write(text string) error {
	_, err := client.connection.Write([]byte(text))
	return err
}

func canQuote(text string) bool {
	for _, character := range []byte(text) {
		if character == '\r' || character == '\n' || character == 0 || character > 126 {
			return false
		}
	}
	return true
}

func quote(text string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(text, `\`, `\\`), `"`, `\"`) + `"`
}
