package core

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

func decodeJSONKeepingNumbers(reader io.Reader) (any, error) {
	decoder := json.NewDecoder(reader)
	decoder.UseNumber()
	var value any
	err := decoder.Decode(&value)
	return value, err
}

// jsonAt follows keys (for objects) and indexes (for lists); nil when something is missing.
func jsonAt(value any, path ...any) any {
	for _, step := range path {
		switch key := step.(type) {
		case string:
			object, isObject := value.(map[string]any)
			if !isObject {
				return nil
			}
			value = object[key]
		case int:
			list, isList := value.([]any)
			if !isList || key >= len(list) {
				return nil
			}
			value = list[key]
		}
	}
	return value
}

func jsonList(value any) []any {
	list, _ := value.([]any)
	return list
}

func jsonText(value any) string {
	switch value := value.(type) {
	case string:
		return value
	case nil:
		return ""
	default:
		encoded, _ := json.Marshal(value)
		return string(encoded)
	}
}

// jsonWholeNumber reads a number that decodeJSONKeepingNumbers kept.
func jsonWholeNumber(value any, otherwise int) int {
	number, _ := value.(json.Number)
	whole, err := number.Int64()
	if err != nil {
		return otherwise
	}
	return int(whole)
}

// jsonDay is the day of a date or a date and time: "2026-12-24".
func jsonDay(value any) *string {
	text, isText := value.(string)
	if !isText || len(text) < 10 {
		return nil
	}
	day := text[:10]
	return &day
}

// encodeJSON writes value as compact JSON, leaving <, > and & as they are.
func encodeJSON(value any) string {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.Encode(value)
	return strings.TrimSuffix(buffer.String(), "\n")
}
