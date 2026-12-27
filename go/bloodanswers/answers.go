// Package bloodanswers keeps what the Go code answers, for the tests of the Blood port. See blood/answers.
package bloodanswers

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Case is one question to a function and its answer, both as lists of texts.
type Case struct {
	Ask    []string `json:"ask"`
	Answer []string `json:"answer"`
}

// Check compares the cases with blood/answers/data/<name>.json. With SCRITTO_BLOOD_ANSWERS set it writes the file.
func Check(t *testing.T, name string, cases []Case) {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	file := filepath.Join(filepath.Dir(thisFile), "../../blood/answers/data", name+".json")
	var written bytes.Buffer
	written.WriteString("[")
	for index, answer := range cases {
		if index > 0 {
			written.WriteString(",")
		}
		// Never null, as Blood reads lists.
		answer.Ask, answer.Answer = append([]string{}, answer.Ask...), append([]string{}, answer.Answer...)
		line, err := json.Marshal(answer)
		if err != nil {
			t.Fatal(err)
		}
		written.WriteString("\n")
		written.Write(line)
	}
	written.WriteString("\n]\n")
	if os.Getenv("SCRITTO_BLOOD_ANSWERS") != "" {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, written.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	kept, err := os.ReadFile(file)
	if err != nil {
		t.Skipf("no answers kept: %v", err)
	}
	if !bytes.Equal(kept, written.Bytes()) {
		t.Errorf("%s has other answers than this code gives. Write it again with SCRITTO_BLOOD_ANSWERS=1.", file)
	}
}

func Base64(contents []byte) string { return base64.StdEncoding.EncodeToString(contents) }
