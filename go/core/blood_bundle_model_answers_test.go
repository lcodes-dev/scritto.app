package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"scritto/bloodanswers"
	"scritto/core/onnx"
	"scritto/core/unigram"
)

// What the bundle model answers, for the tests of the Blood port. The model is a small made-up one of the same form,
// from app/tools/make_bundle_model.py.

func TestBloodAnswersBundleModel(t *testing.T) {
	folder := filepath.Join(bloodanswers.AppFolder(t), "answers/data/bundle_model")
	var tokenized []struct{ Text string }
	if err := json.Unmarshal(must[[]byte](t)(os.ReadFile(filepath.Join(folder, "tokens.json"))), &tokenized); err != nil {
		t.Fatal(err)
	}
	tokenizer := must[*unigram.Tokenizer](t)(unigram.Load(filepath.Join(folder, "tokenizer.json")))
	network := must[*onnx.Model](t)(onnx.Load(filepath.Join(folder, "onnx/model_quantized.onnx")))
	model := must[*bundleModel](t)(loadBundleModel(folder))
	tokens, meanings := newAnswers(1), newAnswers(2)
	for _, text := range tokenized {
		ids := tokenizer.Encode(text.Text)
		tokens.add([]string{text.Text}, fmt.Sprint(ids))
		count := len(ids)
		tokenIDs, mask, kinds := make([]int64, count), make([]int64, count), make([]int64, count)
		for index, id := range ids {
			// The last token is masked in every other text, and the kinds alternate, so that both inputs are used.
			tokenIDs[index], mask[index], kinds[index] = int64(id), 1, int64(index%2)
		}
		mask[count-1] = int64(len(tokens.cases) % 2)
		shape := []int{1, count}
		outputs := must[map[string]*onnx.Tensor](t)(network.Run(map[string]*onnx.Tensor{
			"input_ids": onnx.IntegerTensor(shape, tokenIDs), "attention_mask": onnx.IntegerTensor(shape, mask),
			"token_type_ids": onnx.IntegerTensor(shape, kinds),
		}))
		output := outputs["last_hidden_state"]
		some := []string{}
		for index := 0; index < len(output.Floats); index += 97 {
			some = append(some, fmt.Sprintf("%.3f", output.Floats[index]))
		}
		meaning := must[[]float32](t)(model.meaningOf(text.Text))
		meanings.add([]string{text.Text}, output.Shape, some, fmt.Sprintf("%.4f", meaning[:12]), must[string](t)(model.guessBundle(text.Text)))
	}
	bloodanswers.Check(t, "core/bundle_tokens", tokens.cases)
	bloodanswers.CheckClose(t, "core/bundle_meanings", meanings.cases, 0.0025)
}
