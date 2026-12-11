// Package onnx runs the ONNX models Scritto uses (the bundle model) on the CPU, in Go:
// it reads the model file and works out each node of its graph in order.
package onnx

import (
	"encoding/binary"
	"errors"
	"math"
)

// protoField is one field of a protobuf message: its number, and its value as a number or bytes.
type protoField struct {
	number int
	varint uint64
	bytes  []byte
	fixed  uint64
	kind   int
}

const (
	varintKind  = 0
	fixed64Kind = 1
	bytesKind   = 2
	fixed32Kind = 5
)

var errBadProtobuf = errors.New("onnx: the model file isn't a protobuf the reader knows")

func readVarint(data []byte) (uint64, int, error) {
	value, length := binary.Uvarint(data)
	if length <= 0 {
		return 0, 0, errBadProtobuf
	}
	return value, length, nil
}

// eachField calls visit with each field of a protobuf message, in order.
func eachField(data []byte, visit func(field protoField) error) error {
	for len(data) > 0 {
		key, length, err := readVarint(data)
		if err != nil {
			return err
		}
		data = data[length:]
		field := protoField{number: int(key >> 3), kind: int(key & 7)}
		switch field.kind {
		case varintKind:
			field.varint, length, err = readVarint(data)
			if err != nil {
				return err
			}
			data = data[length:]
		case fixed64Kind:
			if len(data) < 8 {
				return errBadProtobuf
			}
			field.fixed = binary.LittleEndian.Uint64(data)
			data = data[8:]
		case fixed32Kind:
			if len(data) < 4 {
				return errBadProtobuf
			}
			field.fixed = uint64(binary.LittleEndian.Uint32(data))
			data = data[4:]
		case bytesKind:
			size, length, err := readVarint(data)
			if err != nil || uint64(len(data)-length) < size {
				return errBadProtobuf
			}
			field.bytes = data[length : length+int(size)]
			data = data[length+int(size):]
		default:
			return errBadProtobuf
		}
		if err := visit(field); err != nil {
			return err
		}
	}
	return nil
}

// int64s reads a repeated int64 field, packed or one at a time.
func (field protoField) int64s() ([]int64, error) {
	if field.kind == varintKind {
		return []int64{int64(field.varint)}, nil
	}
	values := []int64{}
	data := field.bytes
	for len(data) > 0 {
		value, length, err := readVarint(data)
		if err != nil {
			return nil, err
		}
		values = append(values, int64(value))
		data = data[length:]
	}
	return values, nil
}

// float32s reads a repeated float field, packed or one at a time.
func (field protoField) float32s() []float32 {
	if field.kind == fixed32Kind {
		return []float32{math.Float32frombits(uint32(field.fixed))}
	}
	values := make([]float32, len(field.bytes)/4)
	for index := range values {
		values[index] = math.Float32frombits(binary.LittleEndian.Uint32(field.bytes[index*4:]))
	}
	return values
}
