// Package unigram splits text into the tokens of a Unigram model saved as a Hugging Face tokenizer.json,
// as the XLM-RoBERTa family has it: sentencepiece's normalization, a ▁ before each word, the likeliest
// split of each word into the vocabulary's pieces, and <s> and </s> around them.
package unigram

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Tokenizer turns text into token ids.
type Tokenizer struct {
	pieces          map[string]pieceInVocabulary
	longestPiece    int
	unknownID       int
	unknownScore    float64
	charsMap        *charsMap
	beginID         int
	endID           int
	removeManySpace bool
}

type pieceInVocabulary struct {
	id    int
	score float64
}

type tokenizerFile struct {
	Normalizer struct {
		Type        string `json:"type"`
		Normalizers []struct {
			Type                string `json:"type"`
			PrecompiledCharsmap string `json:"precompiled_charsmap"`
		} `json:"normalizers"`
	} `json:"normalizer"`
	Model struct {
		Type      string               `json:"type"`
		UnknownID int                  `json:"unk_id"`
		Vocab     [][2]json.RawMessage `json:"vocab"`
	} `json:"model"`
	AddedTokens []struct {
		ID      int    `json:"id"`
		Content string `json:"content"`
	} `json:"added_tokens"`
}

// unknownPenalty: a piece not in the vocabulary scores this much below the least likely one.
const unknownPenalty = 10

// Load reads a tokenizer.json.
func Load(path string) (*Tokenizer, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file tokenizerFile
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, err
	}
	if file.Model.Type != "Unigram" {
		return nil, errors.New("unigram: the tokenizer isn't a Unigram one")
	}
	tokenizer := &Tokenizer{pieces: map[string]pieceInVocabulary{}, unknownID: file.Model.UnknownID, beginID: -1, endID: -1}
	lowest := math.Inf(1)
	for id, entry := range file.Model.Vocab {
		var piece string
		var score float64
		if json.Unmarshal(entry[0], &piece) != nil || json.Unmarshal(entry[1], &score) != nil {
			return nil, errors.New("unigram: the vocabulary isn't pieces and scores")
		}
		if _, special := tokenizer.pieces[piece]; !special {
			tokenizer.pieces[piece] = pieceInVocabulary{id: id, score: score}
		}
		tokenizer.longestPiece = max(tokenizer.longestPiece, len(piece))
		lowest = min(lowest, score)
	}
	tokenizer.unknownScore = lowest - unknownPenalty
	for _, token := range file.AddedTokens {
		switch token.Content {
		case "<s>":
			tokenizer.beginID = token.ID
		case "</s>":
			tokenizer.endID = token.ID
		}
	}
	for _, normalizer := range file.Normalizer.Normalizers {
		switch normalizer.Type {
		case "Precompiled":
			compiled, err := base64.StdEncoding.DecodeString(normalizer.PrecompiledCharsmap)
			if err != nil {
				return nil, err
			}
			tokenizer.charsMap, err = readCharsMap(compiled)
			if err != nil {
				return nil, err
			}
		case "Replace":
			tokenizer.removeManySpace = true
		}
	}
	return tokenizer, nil
}

var manySpaces = regexp.MustCompile(` {2,}`)

// Encode gives the ids of the text's tokens, between <s> and </s>.
func (tokenizer *Tokenizer) Encode(text string) []int {
	if tokenizer.charsMap != nil {
		text = tokenizer.charsMap.normalize(text)
	}
	if tokenizer.removeManySpace {
		text = manySpaces.ReplaceAllString(text, " ")
	}
	text = strings.ReplaceAll(text, " ", "▁")
	if !strings.HasPrefix(text, "▁") {
		text = "▁" + text
	}
	ids := []int{}
	if tokenizer.beginID >= 0 {
		ids = append(ids, tokenizer.beginID)
	}
	for _, word := range wordsOf(text) {
		ids = append(ids, tokenizer.likeliestSplit(word)...)
	}
	if tokenizer.endID >= 0 {
		ids = append(ids, tokenizer.endID)
	}
	return ids
}

// wordsOf splits before each ▁, which stays with the word after it.
func wordsOf(text string) []string {
	words := []string{}
	start := 0
	for index := range text {
		if index > start && strings.HasPrefix(text[index:], "▁") {
			words = append(words, text[start:index])
			start = index
		}
	}
	if start < len(text) {
		words = append(words, text[start:])
	}
	return words
}

// likeliestSplit finds the pieces whose scores add up highest, by Viterbi over the word's characters;
// characters no piece covers become one unknown token each run of them.
func (tokenizer *Tokenizer) likeliestSplit(word string) []int {
	type best struct {
		score float64
		start int
		id    int
		found bool
	}
	bests := make([]best, len(word)+1)
	bests[0].found = true
	for start := 0; start < len(word); {
		if !bests[start].found {
			_, size := utf8.DecodeRuneInString(word[start:])
			start += size
			continue
		}
		_, firstSize := utf8.DecodeRuneInString(word[start:])
		coveredFirst := false
		for end := start; end < len(word) && end-start < tokenizer.longestPiece; {
			_, size := utf8.DecodeRuneInString(word[end:])
			end += size
			piece, found := tokenizer.pieces[word[start:end]]
			if !found {
				continue
			}
			if end == start+firstSize {
				coveredFirst = true
			}
			score := bests[start].score + piece.score
			if !bests[end].found || score > bests[end].score {
				bests[end] = best{score: score, start: start, id: piece.id, found: true}
			}
		}
		if !coveredFirst {
			end := start + firstSize
			score := bests[start].score + tokenizer.unknownScore
			if !bests[end].found || score > bests[end].score {
				bests[end] = best{score: score, start: start, id: tokenizer.unknownID, found: true}
			}
		}
		start += firstSize
	}
	ids := []int{}
	for end := len(word); end > 0; end = bests[end].start {
		id := bests[end].id
		if id == tokenizer.unknownID && len(ids) > 0 && ids[len(ids)-1] == tokenizer.unknownID {
			continue
		}
		ids = append(ids, id)
	}
	for left, right := 0, len(ids)-1; left < right; left, right = left+1, right-1 {
		ids[left], ids[right] = ids[right], ids[left]
	}
	return ids
}

// charsMap is sentencepiece's precompiled normalization: a double-array trie of the texts to replace,
// and what each becomes.
type charsMap struct {
	trie        []uint32
	replacement []byte
}

func readCharsMap(compiled []byte) (*charsMap, error) {
	if len(compiled) < 4 {
		return nil, errors.New("unigram: the normalization map is cut short")
	}
	trieSize := int(binary.LittleEndian.Uint32(compiled))
	if len(compiled) < 4+trieSize {
		return nil, errors.New("unigram: the normalization map is cut short")
	}
	trie := make([]uint32, trieSize/4)
	for index := range trie {
		trie[index] = binary.LittleEndian.Uint32(compiled[4+index*4:])
	}
	return &charsMap{trie: trie, replacement: compiled[4+trieSize:]}, nil
}

// longestMatch is the length of the longest text at the start of key that the map replaces, and its replacement.
func (charsMap *charsMap) longestMatch(key string) (int, string) {
	offset := func(unit uint32) uint32 { return (unit >> 10) << ((unit & (1 << 9)) >> 6) }
	label := func(unit uint32) uint32 { return unit & ((1 << 31) | 0xFF) }
	hasLeaf := func(unit uint32) bool { return (unit>>8)&1 == 1 }
	value := func(unit uint32) uint32 { return unit & ((1 << 31) - 1) }
	position := offset(charsMap.trie[0])
	matched, replacementAt := 0, uint32(0)
	for index := 0; index < len(key); index++ {
		position ^= uint32(key[index])
		if int(position) >= len(charsMap.trie) {
			break
		}
		unit := charsMap.trie[position]
		if label(unit) != uint32(key[index]) {
			break
		}
		position ^= offset(unit)
		if hasLeaf(unit) && int(position) < len(charsMap.trie) {
			matched, replacementAt = index+1, value(charsMap.trie[position])
		}
	}
	if matched == 0 || int(replacementAt) >= len(charsMap.replacement) {
		return 0, ""
	}
	end := int(replacementAt)
	for end < len(charsMap.replacement) && charsMap.replacement[end] != 0 {
		end++
	}
	return matched, string(charsMap.replacement[replacementAt:end])
}

func (charsMap *charsMap) normalize(text string) string {
	var normalized strings.Builder
	for index := 0; index < len(text); {
		if length, replacement := charsMap.longestMatch(text[index:]); length > 0 {
			normalized.WriteString(replacement)
			index += length
			continue
		}
		_, size := utf8.DecodeRuneInString(text[index:])
		normalized.WriteString(text[index : index+size])
		index += size
	}
	return normalized.String()
}
