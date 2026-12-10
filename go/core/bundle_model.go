package core

// The on-device model for bundles: multilingual-e5-small, quantized, downloaded in the
// background once Scritto is licensed. Mail the headers didn't put in a bundle is read once
// and goes with the closest kind of example mail. Nothing leaves the computer.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// ModelFile is a file of the model, and the SHA-256 its download must have.
type ModelFile struct {
	Name   string
	SHA256 string
}

// BundleModelAddress is where the model files are downloaded from; a build can point at its own copy.
var BundleModelAddress = "https://huggingface.co/Xenova/multilingual-e5-small/resolve/main"

var bundleModelFiles = []ModelFile{
	{Name: "onnx/model_quantized.onnx", SHA256: "f80102d3f2a1229f387d3c81909990d8945513e347b0eab049f7de3c6f98c193"},
	{Name: "tokenizer.json", SHA256: "0b44a9d7b51c3c62626640cda0e2c2f70fdacdc25bbbd68038369d14ebdf4c39"},
}

const messagesReadAtOnce = 50

// errModelCantRunYet: the Go version downloads the model but can't run it yet; bundles go by the headers.
var errModelCantRunYet = errors.New("the bundle model can't run in this version yet")

// bundleGuesser tells "newsletters", "notifications", or "" for mail from a person.
type bundleGuesser interface {
	guessBundle(text string) (string, error)
}

func loadBundleModel(folder string) (bundleGuesser, error) {
	return nil, errModelCantRunYet
}

func isRightModelFile(file ModelFile, folder string) bool {
	sum, err := sha256OfFile(filepath.Join(folder, file.Name))
	return err == nil && sum == file.SHA256
}

func sha256OfFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:]), nil
}

// downloadModel downloads the files that are missing or not right; each is checked before it is kept.
func downloadModel(ctx context.Context, modelAddress string, files []ModelFile, folder string) error {
	for _, file := range files {
		if isRightModelFile(file, folder) {
			continue
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, modelAddress+"/"+file.Name, nil)
		if err != nil {
			return err
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return err
		}
		content, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			return err
		}
		if response.StatusCode >= 300 {
			return fmt.Errorf("%s: %s", file.Name, response.Status)
		}
		sum := sha256.Sum256(content)
		if hex.EncodeToString(sum[:]) != file.SHA256 {
			return fmt.Errorf("%s didn't download right.", file.Name)
		}
		path := filepath.Join(folder, file.Name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path+".part", content, 0o644); err != nil {
			return err
		}
		if err := os.Rename(path+".part", path); err != nil {
			return err
		}
	}
	return nil
}

type messageToRead struct {
	messageID string
	text      string
}

// messagesToRead is inbox mail the headers left out of bundles and the model hasn't read yet,
// newest first, with its subject and first lines.
func messagesToRead(runner sqlRunner) ([]messageToRead, error) {
	return queryAll(runner, func(rows *sql.Rows) (messageToRead, error) {
		var message messageToRead
		return message, rows.Scan(&message.messageID, &message.text)
	}, `SELECT id, subject || '. ' || preview FROM messages
         WHERE mailbox = 'inbox' AND bundle_guess IS NULL AND checked_by_bundle_model = 0
           AND lower(sender_address) NOT IN (SELECT email_address FROM people_i_wrote_to)
           AND lower(sender_address) NOT IN (SELECT email_address FROM accounts)
         ORDER BY received_at DESC LIMIT ?1`, messagesReadAtOnce)
}

// keepGuess: an empty bundle is mail from a person.
func keepGuess(runner sqlRunner, messageID string, bundle string) error {
	var guess *string
	if bundle != "" {
		guess = &bundle
	}
	_, err := runner.Exec("UPDATE messages SET bundle_guess = ?2, checked_by_bundle_model = 1 WHERE id = ?1", messageID, guess)
	return err
}

// keepBundlingWithTheModel downloads the bundle model in the background as soon as Scritto is
// licensed, then reads the mail the headers didn't bundle, as it arrives.
func (scritto *Scritto) keepBundlingWithTheModel(ctx context.Context) {
	if scritto.bundleModelAddress == "" {
		return
	}
	folder := filepath.Join(filepath.Dir(scritto.vaultFolder), "bundle-model")
	scritto.waitUntilLicensed(ctx)
	scritto.showBundleModelStatus("Downloading in the background, 135 MB")
	for downloadModel(ctx, scritto.bundleModelAddress, bundleModelFiles, folder) != nil {
		scritto.showBundleModelStatus("Couldn't download yet, tries again in an hour")
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
	model, err := loadBundleModel(folder)
	if err != nil {
		scritto.showBundleModelStatus("Couldn't start; bundles go by the headers")
		return
	}
	scritto.showBundleModelStatus("Ready, reads new mail on this computer")
	for ctx.Err() == nil {
		seenChange := scritto.LatestChangeNumber()
		messages, _ := messagesToRead(scritto.screens)
		if len(messages) == 0 {
			scritto.WaitUntilSomethingChanges(ctx, seenChange)
			continue
		}
		for _, message := range messages {
			bundle, _ := model.guessBundle(message.text)
			keepGuess(scritto.changes, message.messageID, bundle)
		}
		scritto.announceChange()
	}
}

func (scritto *Scritto) waitUntilLicensed(ctx context.Context) {
	for ctx.Err() == nil {
		seenChange := scritto.LatestChangeNumber()
		if screen, err := scritto.ReadLicenceScreen(); err == nil && screen.IsLicensed {
			return
		}
		scritto.WaitUntilSomethingChanges(ctx, seenChange)
	}
}

func (scritto *Scritto) showBundleModelStatus(status string) {
	scritto.lock.Lock()
	scritto.bundleModelStatus = status
	scritto.lock.Unlock()
	scritto.announceChange()
}
