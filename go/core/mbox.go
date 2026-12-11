package core

// Exports an account's mail as one mbox file, the format other mail apps
// import: every message after a "From " line, with lines in the message that
// start with "From " (after any ">") given one more ">" so they don't split it.

import (
	"bufio"
	"bytes"
	"database/sql"
	"io"
	"os"
	"time"
)

// exportMbox returns how many messages were written. Trashed mail is left out.
func exportMbox(runner sqlRunner, vaultFolder string, accountID string, mboxFile string) (int, error) {
	type savedMessage struct {
		senderAddress  string
		receivedAt     int64
		rawMessageFile string
	}
	messages, err := queryAll(runner, func(rows *sql.Rows) (savedMessage, error) {
		var message savedMessage
		return message, rows.Scan(&message.senderAddress, &message.receivedAt, &message.rawMessageFile)
	}, `SELECT sender_address, received_at, raw_message_file FROM messages
         WHERE account_id = ?1 AND mailbox != 'trash' ORDER BY received_at`, accountID)
	if err != nil {
		return 0, err
	}
	file, err := os.Create(mboxFile)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	mbox := bufio.NewWriter(file)
	for _, message := range messages {
		rawMessage, err := readSavedMessage(vaultFolder, message.rawMessageFile)
		if err != nil {
			return 0, err
		}
		writeMboxMessage(mbox, message.senderAddress, message.receivedAt, rawMessage)
	}
	if err := mbox.Flush(); err != nil {
		return 0, err
	}
	return len(messages), file.Close()
}

func writeMboxMessage(mbox io.Writer, senderAddress string, receivedAt int64, rawMessage []byte) {
	date := time.Unix(receivedAt, 0).UTC().Format("Mon Jan _2 15:04:05 2006")
	if senderAddress == "" {
		senderAddress = "MAILER-DAEMON"
	}
	io.WriteString(mbox, "From "+senderAddress+" "+date+"\n")
	for _, line := range splitLinesKeepingEnds(rawMessage) {
		line = bytes.TrimSuffix(line, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		if bytes.HasPrefix(bytes.TrimLeft(line, ">"), []byte("From ")) {
			io.WriteString(mbox, ">")
		}
		mbox.Write(line)
		io.WriteString(mbox, "\n")
	}
	io.WriteString(mbox, "\n")
}

// splitLinesKeepingEnds splits after each "\n", like Rust's split_inclusive.
func splitLinesKeepingEnds(text []byte) [][]byte {
	var lines [][]byte
	for len(text) > 0 {
		end := bytes.IndexByte(text, '\n') + 1
		if end == 0 {
			end = len(text)
		}
		lines = append(lines, text[:end])
		text = text[end:]
	}
	return lines
}
