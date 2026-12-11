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
	"math"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"scritto/core/onnx"
	"scritto/core/unigram"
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

const embeddingSize = 384
const longestTextInTokens = 256

// bundleExamples are examples of each kind of mail, in a few languages; the model knows the rest.
var bundleExamples = []struct {
	bundle   string
	examples []string
}{
	{"newsletters", []string{
		"The Weekly Desk: five stories you missed this week",
		"Our autumn sale starts today, 30% off everything",
		"Issue 142 of the design newsletter: typography, tools and links",
		"New on the blog: how we rebuilt our pricing page",
		"La newsletter di dicembre: novità, eventi e offerte",
		"Ihr wöchentlicher Newsletter mit den besten Angeboten",
		"Les nouveautés du mois et nos offres exclusives",
		"Últimas noticias y promociones de esta semana",
	}},
	{"notifications", []string{
		"Your order has shipped and will arrive on Thursday",
		"Your verification code is 482913",
		"New sign-in to your account from a Mac in Milan",
		"Your invoice for November is ready to download",
		"Anna commented on your pull request",
		"Il tuo pacco è stato consegnato",
		"Ihre Zahlung wurde erfolgreich verarbeitet",
		"Votre mot de passe a été modifié",
		"Recordatorio: tu cita es mañana a las 10:00",
	}},
	{"", []string{
		"Hi Lorenzo, are you free for dinner on Friday? Let me know",
		"Can we move our call to Tuesday afternoon?",
		"Here are my notes from the meeting, what do you think about the second point?",
		"Thanks for the quote, we would like to go ahead with phase two",
		"Ciao, ti mando le foto del weekend, ci sentiamo stasera?",
		"Hallo, hast du am Wochenende Zeit? Ich würde gern vorbeikommen",
		"Salut, est-ce qu'on peut se voir lundi pour en parler ?",
		"Hola, ¿me puedes mandar el contrato firmado cuando puedas?",
	}},
}

// bundleModel compares mail with each kind of mail, as the average meaning of its examples.
type bundleModel struct {
	tokenizer *unigram.Tokenizer
	network   *onnx.Model
	kinds     []kindOfMail
}

type kindOfMail struct {
	bundle  string
	meaning []float32
}

func loadBundleModel(folder string) (*bundleModel, error) {
	tokenizer, err := unigram.Load(filepath.Join(folder, bundleModelFiles[1].Name))
	if err != nil {
		return nil, err
	}
	network, err := onnx.Load(filepath.Join(folder, bundleModelFiles[0].Name))
	if err != nil {
		return nil, err
	}
	model := &bundleModel{tokenizer: tokenizer, network: network}
	for _, kind := range bundleExamples {
		sum := make([]float32, embeddingSize)
		for _, example := range kind.examples {
			meaning, err := model.meaningOf(example)
			if err != nil {
				return nil, err
			}
			for dimension, value := range meaning {
				sum[dimension] += value
			}
		}
		model.kinds = append(model.kinds, kindOfMail{bundle: kind.bundle, meaning: normalized(sum)})
	}
	return model, nil
}

// guessBundle tells "newsletters", "notifications", or "" for mail from a person.
func (model *bundleModel) guessBundle(text string) (string, error) {
	meaning, err := model.meaningOf(text)
	if err != nil {
		return "", err
	}
	closest, closestness := "", float32(math.Inf(-1))
	for _, kind := range model.kinds {
		closeness := float32(0)
		for dimension, value := range kind.meaning {
			closeness += value * meaning[dimension]
		}
		if closeness > closestness {
			closest, closestness = kind.bundle, closeness
		}
	}
	return closest, nil
}

// meaningOf is the text's meaning as e5 gives it: the mean of its tokens, of length one.
func (model *bundleModel) meaningOf(text string) ([]float32, error) {
	ids := model.tokenizer.Encode("query: " + text)
	if len(ids) > longestTextInTokens {
		ids = ids[:longestTextInTokens]
	}
	count := len(ids)
	tokenIDs, ones, zeros := make([]int64, count), make([]int64, count), make([]int64, count)
	for index, id := range ids {
		tokenIDs[index], ones[index] = int64(id), 1
	}
	shape := []int{1, count}
	outputs, err := model.network.Run(map[string]*onnx.Tensor{
		"input_ids":      onnx.IntegerTensor(shape, tokenIDs),
		"attention_mask": onnx.IntegerTensor(shape, ones),
		"token_type_ids": onnx.IntegerTensor(shape, zeros),
	})
	if err != nil {
		return nil, err
	}
	tokens := outputs["last_hidden_state"]
	if tokens == nil || len(tokens.Floats) != count*embeddingSize {
		return nil, errors.New("the bundle model gave no meaning")
	}
	sum := make([]float32, embeddingSize)
	for token := 0; token < count; token++ {
		for dimension := range sum {
			sum[dimension] += tokens.Floats[token*embeddingSize+dimension]
		}
	}
	return normalized(sum), nil
}

func normalized(vector []float32) []float32 {
	length := float32(0)
	for _, value := range vector {
		length += value * value
	}
	length = float32(math.Sqrt(float64(length)))
	for index := range vector {
		vector[index] /= length
	}
	return vector
}

func isRightModelFile(file ModelFile, folder string) bool {
	sum, err := sha256OfFile(filepath.Join(folder, file.Name))
	return err == nil && sum == file.SHA256
}

func sha256OfFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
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
		if err := downloadModelFile(request, file, filepath.Join(folder, file.Name)); err != nil {
			return err
		}
	}
	return nil
}

// downloadModelFile writes the file to path.part while checking its hash, and keeps it only when it is right.
func downloadModelFile(request *http.Request, file ModelFile, path string) error {
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		return fmt.Errorf("%s: %s", file.Name, response.Status)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	partFile, err := os.Create(path + ".part")
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(partFile, hash), response.Body)
	if closeErr := partFile.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != file.SHA256 {
		os.Remove(path + ".part")
		return fmt.Errorf("%s didn't download right.", file.Name)
	}
	return os.Rename(path+".part", path)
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
	folder := filepath.Join(filepath.Dir(scritto.savedMessages.folder), "bundle-model")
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
		if !scritto.guessBundles(model, messages) {
			select {
			case <-ctx.Done():
			case <-time.After(time.Minute):
			}
		}
	}
}

// guessBundles leaves a message the model couldn't read for a later try, and stops at a
// guess that couldn't be kept. False when either happened.
func (scritto *Scritto) guessBundles(model *bundleModel, messages []messageToRead) bool {
	defer scritto.announceChange()
	allKept := true
	for _, message := range messages {
		bundle, err := model.guessBundle(message.text)
		if err != nil {
			allKept = false
			continue
		}
		if err := keepGuess(scritto.changes, message.messageID, bundle); err != nil {
			return false
		}
	}
	return allKept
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
