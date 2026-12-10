package unigram

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Needs the downloaded model in the folder SCRITTO_BUNDLE_MODEL_FOLDER names, and the ids Hugging Face's
// tokenizers gives for some texts in SCRITTO_TOKEN_REFERENCE.
func TestTokensAreTheOnesHuggingFaceGives(t *testing.T) {
	folder, references := os.Getenv("SCRITTO_BUNDLE_MODEL_FOLDER"), os.Getenv("SCRITTO_TOKEN_REFERENCE")
	if folder == "" || references == "" {
		t.Skip("no model or reference")
	}
	tokenizer, err := Load(filepath.Join(folder, "tokenizer.json"))
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(references)
	if err != nil {
		t.Fatal(err)
	}
	var cases [][2]json.RawMessage
	if err := json.Unmarshal(content, &cases); err != nil {
		t.Fatal(err)
	}
	for _, reference := range cases {
		var text string
		var ids []int
		json.Unmarshal(reference[0], &text)
		json.Unmarshal(reference[1], &ids)
		if got := tokenizer.Encode(text); !slices.Equal(got, ids) {
			t.Errorf("%s\n got %v\nwant %v", text, got, ids)
		}
	}
}
