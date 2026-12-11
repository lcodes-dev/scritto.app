package imap

import (
	"encoding/base64"
	"errors"
	"io"
	"strconv"
	"strings"
)

func encodeBase64(text string) string {
	return base64.StdEncoding.EncodeToString([]byte(text))
}

var statusKinds = []string{"OK", "NO", "BAD", "BYE", "PREAUTH"}

// readResponse reads one response, with any literals in it.
func (client *Client) readResponse() (Response, error) {
	var response Response
	tag, err := client.readAtom()
	if err != nil {
		return response, err
	}
	response.Tag = tag
	if tag == "+" {
		response.Text, err = client.readRestOfLine()
		return response, err
	}
	kind, err := client.readAtom()
	if err != nil {
		return response, err
	}
	if number, err := strconv.ParseUint(kind, 10, 32); err == nil && tag == "*" {
		response.Number = uint32(number)
		if kind, err = client.readAtom(); err != nil {
			return response, err
		}
	}
	response.Kind = strings.ToUpper(kind)
	for _, status := range statusKinds {
		if response.Kind == status {
			return client.readStatusText(response)
		}
	}
	for {
		next, err := client.peekPastSpaces()
		if err != nil {
			return response, err
		}
		if next == '\r' || next == '\n' {
			_, err := client.readRestOfLine()
			return response, err
		}
		value, err := client.readValue()
		if err != nil {
			return response, err
		}
		response.Fields = append(response.Fields, value)
	}
}

// readStatusText reads "[CODE ...] text" after OK, NO, BAD or BYE.
func (client *Client) readStatusText(response Response) (Response, error) {
	next, err := client.peekPastSpaces()
	if err != nil {
		return response, err
	}
	if next == '[' {
		client.reader.ReadByte()
		for {
			next, err := client.peekPastSpaces()
			if err != nil {
				return response, err
			}
			if next == ']' {
				client.reader.ReadByte()
				break
			}
			if next == '\r' || next == '\n' {
				break
			}
			value, err := client.readValue()
			if err != nil {
				return response, err
			}
			response.Code = append(response.Code, value)
		}
	}
	text, err := client.readRestOfLine()
	response.Text = strings.TrimSpace(text)
	return response, err
}

func (client *Client) peekPastSpaces() (byte, error) {
	for {
		next, err := client.reader.Peek(1)
		if err != nil {
			return 0, err
		}
		if next[0] != ' ' {
			return next[0], nil
		}
		client.reader.ReadByte()
	}
}

func (client *Client) readRestOfLine() (string, error) {
	line, err := client.reader.ReadString('\n')
	return strings.TrimRight(line, "\r\n"), err
}

// readAtom reads up to the next space or line end.
func (client *Client) readAtom() (string, error) {
	if _, err := client.peekPastSpaces(); err != nil {
		return "", err
	}
	var atom strings.Builder
	for {
		next, err := client.reader.Peek(1)
		if err != nil {
			return atom.String(), err
		}
		if next[0] == ' ' || next[0] == '\r' || next[0] == '\n' {
			return atom.String(), nil
		}
		client.reader.ReadByte()
		atom.WriteByte(next[0])
	}
}

func (client *Client) readValue() (Value, error) {
	next, err := client.peekPastSpaces()
	if err != nil {
		return Value{}, err
	}
	switch next {
	case '(':
		client.reader.ReadByte()
		list := Value{IsList: true, List: []Value{}}
		for {
			next, err := client.peekPastSpaces()
			if err != nil {
				return list, err
			}
			if next == ')' {
				client.reader.ReadByte()
				return list, nil
			}
			if next == '\r' || next == '\n' {
				return list, errors.New("the server's list ended early")
			}
			item, err := client.readValue()
			if err != nil {
				return list, err
			}
			list.List = append(list.List, item)
		}
	case '"':
		client.reader.ReadByte()
		var text []byte
		for {
			character, err := client.reader.ReadByte()
			if err != nil {
				return Value{}, err
			}
			if character == '"' {
				return Value{Text: text, IsText: true}, nil
			}
			if character == '\\' {
				if character, err = client.reader.ReadByte(); err != nil {
					return Value{}, err
				}
			}
			text = append(text, character)
		}
	case '{':
		client.reader.ReadByte()
		sizeText, err := client.reader.ReadString('}')
		if err != nil {
			return Value{}, err
		}
		size, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSuffix(sizeText, "}"), "+"))
		if err != nil {
			return Value{}, errors.New("the server sent a literal without a size")
		}
		if _, err := client.readRestOfLine(); err != nil {
			return Value{}, err
		}
		text := make([]byte, size)
		if _, err := io.ReadFull(client.reader, text); err != nil {
			return Value{}, err
		}
		return Value{Text: text, IsText: true}, nil
	}
	return client.readAtomValue()
}

// readAtomValue reads an atom, keeping a bracketed part such as BODY[] or BODY[HEADER] whole.
func (client *Client) readAtomValue() (Value, error) {
	var atom strings.Builder
	brackets := 0
	for {
		next, err := client.reader.Peek(1)
		if err != nil {
			return Value{}, err
		}
		character := next[0]
		if brackets == 0 && (character == ' ' || character == '(' || character == ')' || character == '\r' || character == '\n') {
			break
		}
		if character == ']' && brackets == 0 {
			break
		}
		if character == '\r' || character == '\n' {
			break
		}
		if character == '[' {
			brackets++
		} else if character == ']' {
			brackets--
		}
		client.reader.ReadByte()
		atom.WriteByte(character)
	}
	if strings.EqualFold(atom.String(), "NIL") {
		return Value{IsNil: true}, nil
	}
	return Value{Atom: atom.String()}, nil
}
