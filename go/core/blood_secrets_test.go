package core

import (
	"bytes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"testing"

	"scritto/bloodanswers"
)

// A secrets file and licence codes as Go makes them, for Blood to open and check.
func TestBloodAnswersSecrets(t *testing.T) {
	answers := newAnswers(9)
	key := bytes.Repeat([]byte{3}, 32)
	aead := must[cipher.AEAD](t)(sealer(key))
	nonce := []byte("twelve bytes")
	plain, _ := json.Marshal(map[string]string{"mail": "pàssword \"1\"", "calendar": ""})
	answers.add([]string{"secrets", base64.StdEncoding.EncodeToString(key), base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, plain, nil))}, "pàssword \"1\"")
	for _, text := range []string{"anna@example.com", `{"for":"SCRT-1","computer":"computer-1"}`, `{"for":"trial","computer":"computer-1","until":1796896800}`, `{"for":"x","computer":"other"}`, "{broken"} {
		code := must[string](t)(makeLicenceCode(testSeed, text))
		grant, err := checkLicenceCode(code, "computer-1")
		problem := ""
		if err != nil {
			problem = err.Error()
		}
		answers.add([]string{"licence", code}, grant.ForWhom, problem)
	}
	bloodanswers.Check(t, "core/secrets", answers.cases)
}
