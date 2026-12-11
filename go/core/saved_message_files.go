package core

import (
	"errors"
	"strings"
	"sync"

	"scritto/mailmessage"
)

// savedMessagesRemembered is how many saved messages' contents are kept after reading them, so
// a conversation shown again after each change is not parsed again.
const savedMessagesRemembered = 50

// savedMessageFiles reads the saved copies of messages in the vault folder. A saved copy never
// changes, so what the last ones read say is kept.
type savedMessageFiles struct {
	folder string

	lock        sync.Mutex
	remembered  map[string]*savedMessageContents
	oldestFirst []string
}

// savedMessageContents is what a saved message's file says, as a conversation shows it.
type savedMessageContents struct {
	safeBodyHTML          string
	attachmentNames       []string
	addressLines          []AddressLine
	senderDisplayName     string
	replyToAddress        *string
	authenticationResults *string
	senderPassedDMARC     bool
	canBeUnsubscribedFrom bool
}

func newSavedMessageFiles(folder string) *savedMessageFiles {
	return &savedMessageFiles{folder: folder, remembered: map[string]*savedMessageContents{}}
}

func (files *savedMessageFiles) read(rawMessageFile string) (*savedMessageContents, error) {
	files.lock.Lock()
	contents, isRemembered := files.remembered[rawMessageFile]
	files.lock.Unlock()
	if isRemembered {
		return contents, nil
	}
	rawMessage, err := readSavedMessage(files.folder, rawMessageFile)
	if err != nil {
		return nil, err
	}
	parsed, isParsed := mailmessage.Parse(rawMessage)
	if !isParsed {
		return nil, errors.New("the saved message could not be parsed")
	}
	contents = contentsOfSavedMessage(parsed)
	files.remember(rawMessageFile, contents)
	return contents, nil
}

func (files *savedMessageFiles) remember(rawMessageFile string, contents *savedMessageContents) {
	files.lock.Lock()
	defer files.lock.Unlock()
	if _, isRemembered := files.remembered[rawMessageFile]; isRemembered {
		return
	}
	files.remembered[rawMessageFile] = contents
	files.oldestFirst = append(files.oldestFirst, rawMessageFile)
	if len(files.oldestFirst) > savedMessagesRemembered {
		delete(files.remembered, files.oldestFirst[0])
		files.oldestFirst = files.oldestFirst[1:]
	}
}

func contentsOfSavedMessage(parsed *mailmessage.Message) *savedMessageContents {
	contents := &savedMessageContents{
		safeBodyHTML:          safeBodyHTML(parsed),
		attachmentNames:       attachmentNames(parsed),
		addressLines:          addressLines(parsed),
		senderPassedDMARC:     senderPassedDMARC(parsed),
		canBeUnsubscribedFrom: findUnsubscribeWay(parsed) != nil,
	}
	if from := parsed.From(); len(from) > 0 {
		contents.senderDisplayName = from[0].Name
	}
	if replyTo := parsed.ReplyTo(); len(replyTo) > 0 && replyTo[0].Address != "" {
		address := strings.ToLower(replyTo[0].Address)
		contents.replyToAddress = &address
	}
	if results, found := parsed.Headers.GetRaw("Authentication-Results"); found {
		contents.authenticationResults = &results
	}
	return contents
}
