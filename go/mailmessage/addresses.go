package mailmessage

import "strings"

// Address is one mailbox of an address header.
type Address struct {
	Name    string
	Address string
}

// ParseAddressList reads an address header leniently: groups are flattened,
// comments dropped, encoded names decoded.
func ParseAddressList(text string) []Address {
	var addresses []Address
	for _, item := range splitAddresses(text) {
		if address, found := parseOneAddress(item); found {
			addresses = append(addresses, address)
		}
	}
	return addresses
}

func splitAddresses(text string) []string {
	var items []string
	inQuotes := false
	angleDepth := 0
	commentDepth := 0
	start := 0
	for index := 0; index < len(text); index++ {
		character := text[index]
		switch {
		case character == '\\':
			index++
		case character == '"' && commentDepth == 0:
			inQuotes = !inQuotes
		case inQuotes:
		case character == '(':
			commentDepth++
		case character == ')' && commentDepth > 0:
			commentDepth--
		case commentDepth > 0:
		case character == '<':
			angleDepth++
		case character == '>' && angleDepth > 0:
			angleDepth--
		case angleDepth > 0:
		case character == ':':
			// A group's name ends: what follows are its members.
			if !strings.Contains(text[start:index], "@") {
				start = index + 1
			}
		case character == ',' || character == ';':
			items = append(items, text[start:index])
			start = index + 1
		}
	}
	return append(items, text[start:])
}

func parseOneAddress(item string) (Address, bool) {
	item = strings.TrimSpace(item)
	if item == "" {
		return Address{}, false
	}
	if open := strings.LastIndexByte(item, '<'); open >= 0 {
		close := strings.IndexByte(item[open:], '>')
		address := item[open+1:]
		if close >= 0 {
			address = item[open+1 : open+close]
		}
		name := cleanName(item[:open])
		address = strings.TrimSpace(address)
		if address == "" && name == "" {
			return Address{}, false
		}
		return Address{Name: name, Address: address}, true
	}
	comment := ""
	if open := strings.IndexByte(item, '('); open >= 0 {
		if close := strings.LastIndexByte(item, ')'); close > open {
			comment = item[open+1 : close]
			item = item[:open] + item[close+1:]
		}
	}
	item = strings.TrimSpace(item)
	if !strings.Contains(item, "@") {
		name := cleanName(item)
		if name == "" {
			return Address{}, false
		}
		return Address{Name: name}, true
	}
	return Address{Name: cleanName(comment), Address: unquote(item)}, true
}

func cleanName(name string) string {
	name = strings.TrimSpace(name)
	name = unquote(name)
	return strings.TrimSpace(decodeWords(name))
}
