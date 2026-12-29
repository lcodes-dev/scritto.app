// Package bloodanswers keeps what the Go code answers, for the tests of the app in Blood. That app is in app/ on the
// main branch, so its tests need a checkout of it: SCRITTO_APP is the full path of its app folder. Without it they are
// skipped. app/answers/package.blood says how the answers are used.
package bloodanswers

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// Case is one question to a function and its answer, both as lists of texts.
type Case struct {
	Ask    []string `json:"ask"`
	Answer []string `json:"answer"`
}

// AppFolder is the folder of the app in Blood. The test is skipped when SCRITTO_APP doesn't name it.
func AppFolder(t *testing.T) string {
	t.Helper()
	folder := os.Getenv("SCRITTO_APP")
	if folder == "" {
		t.Skip("set SCRITTO_APP to the app folder of a checkout of the main branch")
	}
	return folder
}

// Check compares the cases with answers/data/<name>.json in the app's folder. With SCRITTO_BLOOD_ANSWERS set it writes the file.
func Check(t *testing.T, name string, cases []Case) {
	t.Helper()
	check(t, name, cases, bytes.Equal)
}

// CheckClose is Check for answers with calculated numbers, which may differ by up to within: Go rounds once less on
// ARM processors, such as a Mac's, so the last decimals aren't the same everywhere.
func CheckClose(t *testing.T, name string, cases []Case, within float64) {
	t.Helper()
	check(t, name, cases, func(kept, written []byte) bool {
		return bytes.Equal(decimal.ReplaceAll(kept, nil), decimal.ReplaceAll(written, nil)) &&
			slices.EqualFunc(decimal.FindAll(kept, -1), decimal.FindAll(written, -1), func(one, other []byte) bool {
				first, _ := strconv.ParseFloat(string(one), 64)
				second, _ := strconv.ParseFloat(string(other), 64)
				return math.Abs(first-second) <= within
			})
	})
}

var decimal = regexp.MustCompile(`-?\d+\.\d+`)

func check(t *testing.T, name string, cases []Case, same func(kept, written []byte) bool) {
	t.Helper()
	file := filepath.Join(AppFolder(t), "answers/data", name+".json")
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
	if !same(kept, written.Bytes()) {
		t.Errorf("%s has other answers than this code gives. Write it again with SCRITTO_BLOOD_ANSWERS=1.", file)
	}
}

func Base64(contents []byte) string { return base64.StdEncoding.EncodeToString(contents) }
