package imap

import (
	"bufio"
	"net"
	"strings"
	"testing"
)

// fakeServer answers each command line with the scripted lines for it.
func fakeServer(t *testing.T, greeting string, answers func(tag string, command string) string) *Client {
	t.Helper()
	serverSide, clientSide := net.Pipe()
	go func() {
		defer serverSide.Close()
		serverSide.Write([]byte(greeting))
		reader := bufio.NewReader(serverSide)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			tag, command, _ := strings.Cut(strings.TrimRight(line, "\r\n"), " ")
			if strings.HasSuffix(command, "}") {
				serverSide.Write([]byte("+ go on\r\n"))
				size := 0
				fmtSize := command[strings.LastIndex(command, "{")+1 : len(command)-1]
				for _, digit := range fmtSize {
					size = size*10 + int(digit-'0')
				}
				literal := make([]byte, size)
				reader.Read(literal)
				rest, _ := reader.ReadString('\n')
				command += string(literal) + strings.TrimRight(rest, "\r\n")
			}
			serverSide.Write([]byte(answers(tag, command)))
		}
	}()
	client := &Client{connection: clientSide, reader: bufio.NewReader(clientSide)}
	if _, err := client.readGreeting("test"); err != nil {
		t.Fatal(err)
	}
	return client
}

func TestStartTLSIsUsedWhenTheGreetingOffersIt(t *testing.T) {
	read := func(line string) Response {
		serverSide, clientSide := net.Pipe()
		go func() { serverSide.Write([]byte(line)); serverSide.Close() }()
		client := &Client{connection: clientSide, reader: bufio.NewReader(clientSide)}
		response, err := client.readResponse()
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	if !GreetingOffersStartTLS(read("* OK [CAPABILITY IMAP4rev1 IDLE STARTTLS] Bridge ready\r\n")) {
		t.Error("the bridge offers STARTTLS")
	}
	if GreetingOffersStartTLS(read("* OK [CAPABILITY IMAP4rev1 IDLE] Ready\r\n")) {
		t.Error("the server doesn't offer STARTTLS")
	}
}

func TestFoldersSelectSearchAndFetchAreRead(t *testing.T) {
	client := fakeServer(t, "* OK ready\r\n", func(tag string, command string) string {
		switch {
		case strings.HasPrefix(command, "LOGIN"):
			return tag + " OK signed in\r\n"
		case strings.HasPrefix(command, "LIST"):
			return "* LIST (\\HasNoChildren) \"/\" \"INBOX\"\r\n* LIST (\\HasNoChildren \\Sent) \"/\" {9}\r\nSent Mail\r\n" + tag + " OK\r\n"
		case strings.HasPrefix(command, "SELECT"):
			return "* 3 EXISTS\r\n* OK [UIDVALIDITY 77] ok\r\n* OK [UIDNEXT 12] ok\r\n* OK [HIGHESTMODSEQ 900] ok\r\n" + tag + " OK [READ-WRITE] done\r\n"
		case strings.HasPrefix(command, "UID SEARCH"):
			return "* SEARCH 4 7 11\r\n" + tag + " OK\r\n"
		case strings.HasPrefix(command, "UID FETCH"):
			return "* 1 FETCH (UID 4 FLAGS (\\Seen) ENVELOPE (\"Thu, 3 Dec 2026\" \"Hi \\\"you\\\"\" NIL NIL NIL NIL NIL NIL NIL \"<a@b>\") BODY[] {15}\r\nSubject: Hi\r\n\r\n)\r\n" + tag + " OK\r\n"
		case strings.HasPrefix(command, "APPEND"):
			if strings.Contains(command, "Subject: Sent") {
				return tag + " OK appended\r\n"
			}
			return tag + " NO missing\r\n"
		}
		return tag + " BAD unknown\r\n"
	})
	if err := client.Login("me@example.com", "pass word"); err != nil {
		t.Fatal(err)
	}
	folders, err := client.List()
	if err != nil || len(folders) != 2 || folders[1].Name != "Sent Mail" || folders[1].Attributes[1] != `\Sent` {
		t.Fatalf("%+v %v", folders, err)
	}
	selected, err := client.Select("INBOX", true)
	if err != nil || selected != (SelectedFolder{Exists: 3, UIDValidity: 77, UIDNext: 12, HighestModseq: 900}) {
		t.Fatalf("%+v %v", selected, err)
	}
	uids, err := client.UIDSearch("ALL")
	if err != nil || len(uids) != 3 || uids[2] != 11 {
		t.Fatalf("%v %v", uids, err)
	}
	fetched, err := client.UIDFetch("4", "(UID FLAGS ENVELOPE BODY.PEEK[])")
	if err != nil || len(fetched) != 1 {
		t.Fatalf("%v %v", fetched, err)
	}
	uid, _ := fetched[0].UID()
	body, _ := fetched[0].Body()
	if uid != 4 || !fetched[0].HasFlag(`\Seen`) || fetched[0].MessageIDHeader() != "<a@b>" || string(body) != "Subject: Hi\r\n\r\n" {
		t.Errorf("%d %q %q", uid, fetched[0].MessageIDHeader(), body)
	}
	if err := client.Append("Sent", `(\Seen)`, []byte("Subject: Sent\r\n\r\nHi")); err != nil {
		t.Error(err)
	}
	if _, err := client.Run("NOOP"); err == nil {
		t.Error("BAD should be an error")
	} else if _, isRefused := err.(RefusedError); !isRefused {
		t.Errorf("not a refusal: %v", err)
	}
}
