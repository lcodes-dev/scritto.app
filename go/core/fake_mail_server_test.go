package core

// A small IMAP server for tests. It keeps mail in memory and acts either like a usual IMAP
// server (one folder per message) or like Gmail (labels, with All Mail holding everything
// that isn't in Trash or Spam).

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const fakeMailPassword = "correct horse"
const gmailAllMail = "[Gmail]/All Mail"

type fakeFolder struct {
	name      string
	attribute string
}

type fakeStoredMessage struct {
	messageID    string
	raw          []byte
	labels       map[string]bool
	isRead       bool
	changeNumber uint64
}

type folderMembership struct {
	folder string
	number int
}

type fakeMailServer struct {
	port          int
	lock          sync.Mutex
	actsLikeGmail bool
	folders       []fakeFolder
	messages      []*fakeStoredMessage
	uids          map[folderMembership]uint32
	nextUID       map[string]uint32
	changeNumber  uint64
	// newMail is closed and replaced whenever mail arrives.
	newMail chan struct{}
	// commands are what the server was asked, without tags, as "UID STORE 3 +FLAGS.SILENT (\Seen)".
	commands []string
}

func startFakeMailServer(t *testing.T, actsLikeGmail bool) *fakeMailServer {
	folders := []fakeFolder{{"INBOX", ""}, {"Sent", `\Sent`}, {"Trash", `\Trash`}, {"Junk", `\Junk`}, {"Archive", `\Archive`}}
	if actsLikeGmail {
		folders = []fakeFolder{{"INBOX", ""}, {"[Gmail]", `\Noselect`}, {"[Gmail]/Sent Mail", `\Sent`},
			{"[Gmail]/Trash", `\Trash`}, {"[Gmail]/Spam", `\Junk`}, {gmailAllMail, `\All`}}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	server := &fakeMailServer{
		port:          listener.Addr().(*net.TCPAddr).Port,
		actsLikeGmail: actsLikeGmail,
		folders:       folders,
		uids:          map[folderMembership]uint32{},
		nextUID:       map[string]uint32{},
		changeNumber:  1,
		newMail:       make(chan struct{}),
	}
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go server.serve(connection)
		}
	}()
	return server
}

// deliver puts an email with this Message-ID into a folder.
func (server *fakeMailServer) deliver(folder string, messageID string, subject string) {
	raw := fmt.Sprintf("From: Anna Ferri <anna@example.com>\r\nTo: me@example.com\r\nSubject: %s\r\n"+
		"Date: Thu, 03 Dec 2026 09:00:00 +0000\r\nMessage-ID: <%s>\r\n\r\nHello!\r\n", subject, messageID)
	server.store(folder, []byte(raw))
}

var messageIDInRaw = regexp.MustCompile(`Message-ID: <([^>]*)>`)

func (server *fakeMailServer) store(folder string, raw []byte) {
	messageID := ""
	if match := messageIDInRaw.FindSubmatch(raw); match != nil {
		messageID = string(match[1])
	}
	server.lock.Lock()
	server.changeNumber++
	server.messages = append(server.messages, &fakeStoredMessage{
		messageID: messageID, raw: raw, labels: map[string]bool{folder: true}, changeNumber: server.changeNumber,
	})
	server.numberTheFolders()
	close(server.newMail)
	server.newMail = make(chan struct{})
	server.lock.Unlock()
}

// moveMessage is what another device does: moves a message between folders.
func (server *fakeMailServer) moveMessage(messageID string, fromFolder string, toFolder string) {
	server.lock.Lock()
	defer server.lock.Unlock()
	server.move(server.numberOf(messageID), fromFolder, toFolder)
}

func (server *fakeMailServer) setRead(messageID string, isRead bool) {
	server.lock.Lock()
	defer server.lock.Unlock()
	server.markRead(server.numberOf(messageID), isRead)
}

func (server *fakeMailServer) isRead(messageID string) bool {
	server.lock.Lock()
	defer server.lock.Unlock()
	return server.messages[server.numberOf(messageID)].isRead
}

// foldersOf are the folders a message is in, All Mail included.
func (server *fakeMailServer) foldersOf(messageID string) string {
	server.lock.Lock()
	defer server.lock.Unlock()
	number := server.numberOf(messageID)
	folders := []string{}
	for membership := range server.uids {
		if membership.number == number {
			folders = append(folders, membership.folder)
		}
	}
	sort.Strings(folders)
	return strings.Join(folders, ",")
}

func (server *fakeMailServer) serve(connection net.Conn) {
	defer connection.Close()
	reader := bufio.NewReader(connection)
	write := func(text string) { io.WriteString(connection, text) }
	readLine := func() (string, bool) {
		line, err := reader.ReadString('\n')
		return strings.TrimRight(line, "\r\n"), err == nil
	}
	selectedFolder := ""
	write("* OK fake mail server ready\r\n")
	for {
		line, ok := readLine()
		if !ok {
			return
		}
		words := splitIntoWords(line)
		tag, command := words[0], ""
		if len(words) > 1 {
			command = strings.ToUpper(words[1])
		}
		arguments := words[min(2, len(words)):]
		server.lock.Lock()
		server.commands = append(server.commands, strings.Join(words[1:], " "))
		server.lock.Unlock()
		reply := ""
		switch command {
		case "CAPABILITY":
			reply = "* CAPABILITY IMAP4rev1 IDLE MOVE CONDSTORE UIDPLUS SPECIAL-USE\r\n"
		case "LOGIN":
			if unquote(arguments[1]) != fakeMailPassword {
				write(tag + " NO [AUTHENTICATIONFAILED] wrong password\r\n")
				continue
			}
		case "LIST":
			reply = server.list()
		case "SELECT", "EXAMINE":
			selectedFolder = unquote(arguments[0])
			reply = server.selectFolder(selectedFolder)
		case "CREATE":
			server.lock.Lock()
			server.folders = append(server.folders, fakeFolder{unquote(arguments[0]), ""})
			server.lock.Unlock()
		case "APPEND":
			folder := unquote(arguments[0])
			last := arguments[len(arguments)-1]
			sizeInBytes, _ := strconv.Atoi(strings.Trim(last, "{}+"))
			if !strings.HasSuffix(last, "+}") {
				write("+ go ahead\r\n")
			}
			raw := make([]byte, sizeInBytes)
			io.ReadFull(reader, raw)
			readLine()
			server.store(folder, raw)
		case "UID":
			reply = server.uidCommand(selectedFolder, arguments)
		case "EXPUNGE", "NOOP":
		case "IDLE":
			write("+ idling\r\n")
			server.lock.Lock()
			newMail := server.newMail
			server.lock.Unlock()
			done := make(chan struct{})
			go func() {
				readLine()
				close(done)
			}()
			select {
			case <-newMail:
				server.lock.Lock()
				count := len(server.messagesIn(selectedFolder))
				server.lock.Unlock()
				write(fmt.Sprintf("* %d EXISTS\r\n", count))
				<-done
			case <-done:
			}
		case "LOGOUT":
			write("* BYE\r\n" + tag + " OK LOGOUT completed\r\n")
			return
		default:
			write(tag + " BAD unknown command " + command + "\r\n")
			continue
		}
		write(reply)
		write(tag + " OK " + command + " completed\r\n")
	}
}

// takeCommands are the commands asked since the last call.
func (server *fakeMailServer) takeCommands() []string {
	server.lock.Lock()
	defer server.lock.Unlock()
	commands := server.commands
	server.commands = nil
	return commands
}

// isIdling is whether the last command was IDLE.
func (server *fakeMailServer) isIdling() bool {
	server.lock.Lock()
	defer server.lock.Unlock()
	return len(server.commands) > 0 && server.commands[len(server.commands)-1] == "IDLE"
}

func (server *fakeMailServer) list() string {
	server.lock.Lock()
	defer server.lock.Unlock()
	var reply strings.Builder
	for _, folder := range server.folders {
		fmt.Fprintf(&reply, "* LIST (\\HasNoChildren %s) \"/\" \"%s\"\r\n", folder.attribute, folder.name)
	}
	return reply.String()
}

func (server *fakeMailServer) selectFolder(folder string) string {
	server.lock.Lock()
	defer server.lock.Unlock()
	count := len(server.messagesIn(folder))
	if _, known := server.nextUID[folder]; !known {
		server.nextUID[folder] = 1
	}
	return fmt.Sprintf("* %d EXISTS\r\n* OK [UIDVALIDITY 7] ok\r\n* OK [UIDNEXT %d] ok\r\n* OK [HIGHESTMODSEQ %d] ok\r\n",
		count, server.nextUID[folder], server.changeNumber)
}

type folderMember struct {
	uid    uint32
	number int
}

func (server *fakeMailServer) uidCommand(folder string, arguments []string) string {
	server.lock.Lock()
	defer server.lock.Unlock()
	members := server.messagesIn(folder)
	subcommand := strings.ToUpper(arguments[0])
	if subcommand == "SEARCH" {
		wantedMessageID := ""
		if len(arguments) > 3 {
			wantedMessageID = strings.Trim(unquote(arguments[3]), "<>")
		}
		var reply strings.Builder
		reply.WriteString("* SEARCH")
		for _, member := range members {
			if wantedMessageID == "" || server.messages[member.number].messageID == wantedMessageID {
				fmt.Fprintf(&reply, " %d", member.uid)
			}
		}
		return reply.String() + "\r\n"
	}
	type chosenMember struct {
		sequenceNumber int
		folderMember
	}
	var chosen []chosenMember
	for index, member := range members {
		if uidSetContains(arguments[1], member.uid) {
			chosen = append(chosen, chosenMember{index + 1, member})
		}
	}
	switch subcommand {
	case "FETCH":
		items := strings.ToUpper(arguments[2])
		var changedSince uint64
		if len(arguments) > 3 {
			if fields := strings.Fields(strings.Trim(arguments[3], "()")); len(fields) > 1 {
				changedSince, _ = strconv.ParseUint(fields[1], 10, 64)
			}
		}
		var reply strings.Builder
		for _, member := range chosen {
			message := server.messages[member.number]
			if message.changeNumber <= changedSince {
				continue
			}
			flags := ""
			if message.isRead {
				flags = `\Seen`
			}
			attributes := fmt.Sprintf("UID %d FLAGS (%s) MODSEQ (%d)", member.uid, flags, message.changeNumber)
			if strings.Contains(items, "ENVELOPE") {
				attributes += fmt.Sprintf(` ENVELOPE (NIL NIL NIL NIL NIL NIL NIL NIL NIL "<%s>")`, message.messageID)
			}
			if strings.Contains(items, "BODY.PEEK[]") {
				attributes += fmt.Sprintf(" BODY[] {%d}\r\n%s", len(message.raw), message.raw)
			}
			fmt.Fprintf(&reply, "* %d FETCH (%s)\r\n", member.sequenceNumber, attributes)
		}
		return reply.String()
	case "STORE":
		isRead := strings.HasPrefix(arguments[2], "+")
		marksDeleted := strings.Contains(arguments[3], "Deleted")
		for _, member := range chosen {
			if marksDeleted {
				server.removeLabel(member.number, folder)
			} else {
				server.markRead(member.number, isRead)
			}
		}
	case "MOVE", "COPY":
		toFolder := unquote(arguments[2])
		for _, member := range chosen {
			if subcommand == "MOVE" {
				server.move(member.number, folder, toFolder)
			} else {
				server.copy(member.number, toFolder)
			}
		}
	}
	return ""
}

func (server *fakeMailServer) numberOf(messageID string) int {
	for number, message := range server.messages {
		if message.messageID == messageID {
			return number
		}
	}
	panic("no message " + messageID)
}

// messagesIn are the members of a folder, by UID.
func (server *fakeMailServer) messagesIn(folder string) []folderMember {
	var members []folderMember
	for membership, uid := range server.uids {
		if membership.folder == folder {
			members = append(members, folderMember{uid, membership.number})
		}
	}
	slices.SortFunc(members, func(a, b folderMember) int { return int(a.uid) - int(b.uid) })
	return members
}

func (server *fakeMailServer) markRead(number int, isRead bool) {
	server.changeNumber++
	server.messages[number].isRead = isRead
	server.messages[number].changeNumber = server.changeNumber
}

func (server *fakeMailServer) copy(number int, toFolder string) {
	message := server.messages[number]
	if toFolder != gmailAllMail {
		message.labels[toFolder] = true
	}
	if server.actsLikeGmail && (strings.HasSuffix(toFolder, "Trash") || strings.HasSuffix(toFolder, "Spam")) {
		message.labels = map[string]bool{toFolder: true}
	}
	server.numberTheFolders()
}

func (server *fakeMailServer) move(number int, fromFolder string, toFolder string) {
	server.copy(number, toFolder)
	server.removeLabel(number, fromFolder)
}

func (server *fakeMailServer) removeLabel(number int, folder string) {
	delete(server.messages[number].labels, folder)
	server.numberTheFolders()
}

// numberTheFolders gives new folder memberships a UID and drops the ones that ended.
func (server *fakeMailServer) numberTheFolders() {
	var memberships []folderMembership
	for number, message := range server.messages {
		labels := make([]string, 0, len(message.labels))
		isInAllMail := true
		for label := range message.labels {
			labels = append(labels, label)
			if strings.HasSuffix(label, "Trash") || strings.HasSuffix(label, "Spam") {
				isInAllMail = false
			}
		}
		sort.Strings(labels)
		for _, label := range labels {
			memberships = append(memberships, folderMembership{label, number})
		}
		if server.actsLikeGmail && isInAllMail {
			memberships = append(memberships, folderMembership{gmailAllMail, number})
		}
	}
	for membership := range server.uids {
		if !slices.Contains(memberships, membership) {
			delete(server.uids, membership)
		}
	}
	for _, membership := range memberships {
		if _, known := server.uids[membership]; !known {
			if server.nextUID[membership.folder] == 0 {
				server.nextUID[membership.folder] = 1
			}
			server.uids[membership] = server.nextUID[membership.folder]
			server.nextUID[membership.folder]++
		}
	}
}

func uidSetContains(uidSet string, uid uint32) bool {
	for _, part := range strings.Split(uidSet, ",") {
		first, last, isRange := strings.Cut(part, ":")
		low, _ := strconv.ParseUint(first, 10, 32)
		switch {
		case !isRange:
			if uint32(low) == uid {
				return true
			}
		case last == "*":
			if uid >= uint32(low) {
				return true
			}
		default:
			high, _ := strconv.ParseUint(last, 10, 32)
			if uid >= uint32(low) && uid <= uint32(high) {
				return true
			}
		}
	}
	return false
}

// splitIntoWords keeps "quoted strings" and (lists) whole.
func splitIntoWords(line string) []string {
	var words []string
	var word strings.Builder
	inQuotes, depth := false, 0
	for _, character := range line {
		switch {
		case character == '"':
			inQuotes = !inQuotes
		case (character == '(' || character == '[') && !inQuotes:
			depth++
		case (character == ')' || character == ']') && !inQuotes:
			depth--
		case character == ' ' && !inQuotes && depth == 0:
			if word.Len() > 0 {
				words = append(words, word.String())
				word.Reset()
			}
			continue
		}
		word.WriteRune(character)
	}
	if word.Len() > 0 {
		words = append(words, word.String())
	}
	return words
}

func unquote(word string) string {
	return strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(strings.Trim(word, `"`))
}
