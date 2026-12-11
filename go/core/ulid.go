package core

import (
	"crypto/rand"
	"sync"
	"time"
)

const crockfordAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var (
	ulidLock           sync.Mutex
	lastUlidTime       int64
	lastUlidRandomness [10]byte
)

// newUlid makes a ULID: sortable by time, then by order made within one millisecond.
func newUlid() string {
	ulidLock.Lock()
	defer ulidLock.Unlock()
	milliseconds := time.Now().UnixMilli()
	if milliseconds == lastUlidTime {
		for index := len(lastUlidRandomness) - 1; index >= 0; index-- {
			lastUlidRandomness[index]++
			if lastUlidRandomness[index] != 0 {
				break
			}
		}
	} else {
		lastUlidTime = milliseconds
		rand.Read(lastUlidRandomness[:])
	}
	var bytes [16]byte
	for index := 0; index < 6; index++ {
		bytes[index] = byte(milliseconds >> (8 * (5 - index)))
	}
	copy(bytes[6:], lastUlidRandomness[:])
	return encodeCrockford(bytes)
}

func encodeCrockford(bytes [16]byte) string {
	var text [26]byte
	// 128 bits as 26 characters of 5 bits, the first holding the top 3.
	bitPosition := -2
	for index := range text {
		value := 0
		for bit := 0; bit < 5; bit++ {
			value <<= 1
			position := bitPosition + bit
			if position >= 0 && bytes[position/8]&(0x80>>(position%8)) != 0 {
				value |= 1
			}
		}
		text[index] = crockfordAlphabet[value]
		bitPosition += 5
	}
	return string(text[:])
}
