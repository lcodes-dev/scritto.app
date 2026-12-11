package onnx

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
)

// The element types of ONNX tensors the reader knows.
const (
	floatType = 1
	uint8Type = 2
	int8Type  = 3
	int32Type = 6
	int64Type = 7
	boolType  = 9
)

// node is one step of the graph: an operator, the values it takes and the ones it makes.
type node struct {
	opType     string
	inputs     []string
	outputs    []string
	attributes map[string]attribute
}

type attribute struct {
	integer  int64
	number   float32
	integers []int64
	numbers  []float32
	text     string
	tensor   *Tensor
}

// Model is a graph read from an .onnx file, with its weights.
type Model struct {
	nodes   []node
	weights map[string]*Tensor
	inputs  []string
	outputs []string
}

// Load reads an .onnx model file.
func Load(path string) (*Model, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	model := &Model{weights: map[string]*Tensor{}}
	err = eachField(data, func(field protoField) error {
		if field.number == 7 {
			return model.readGraph(field.bytes)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(model.nodes) == 0 {
		return nil, fmt.Errorf("onnx: %s has no graph", path)
	}
	return model, nil
}

func (model *Model) readGraph(data []byte) error {
	inputs := []string{}
	err := eachField(data, func(field protoField) error {
		switch field.number {
		case 1:
			read, err := readNode(field.bytes)
			if err != nil {
				return err
			}
			model.nodes = append(model.nodes, read)
		case 5:
			name, tensor, err := readTensor(field.bytes)
			if err != nil {
				return err
			}
			model.weights[name] = tensor
		case 11:
			inputs = append(inputs, nameOfValueInfo(field.bytes))
		case 12:
			model.outputs = append(model.outputs, nameOfValueInfo(field.bytes))
		}
		return nil
	})
	for _, input := range inputs {
		if _, isWeight := model.weights[input]; !isWeight {
			model.inputs = append(model.inputs, input)
		}
	}
	return err
}

func nameOfValueInfo(data []byte) string {
	name := ""
	eachField(data, func(field protoField) error {
		if field.number == 1 {
			name = string(field.bytes)
		}
		return nil
	})
	return name
}

func readNode(data []byte) (node, error) {
	read := node{attributes: map[string]attribute{}}
	err := eachField(data, func(field protoField) error {
		switch field.number {
		case 1:
			read.inputs = append(read.inputs, string(field.bytes))
		case 2:
			read.outputs = append(read.outputs, string(field.bytes))
		case 4:
			read.opType = string(field.bytes)
		case 5:
			name, value, err := readAttribute(field.bytes)
			if err != nil {
				return err
			}
			read.attributes[name] = value
		}
		return nil
	})
	return read, err
}

func readAttribute(data []byte) (string, attribute, error) {
	name := ""
	value := attribute{}
	err := eachField(data, func(field protoField) error {
		switch field.number {
		case 1:
			name = string(field.bytes)
		case 2:
			value.number = math.Float32frombits(uint32(field.fixed))
		case 3:
			value.integer = int64(field.varint)
		case 4:
			value.text = string(field.bytes)
		case 5:
			_, tensor, err := readTensor(field.bytes)
			if err != nil {
				return err
			}
			value.tensor = tensor
		case 7:
			value.numbers = append(value.numbers, field.float32s()...)
		case 8:
			integers, err := field.int64s()
			if err != nil {
				return err
			}
			value.integers = append(value.integers, integers...)
		}
		return nil
	})
	return name, value, err
}

func readTensor(data []byte) (string, *Tensor, error) {
	name := ""
	shape := []int{}
	elementType := 0
	var raw []byte
	floats := []float32{}
	integers := []int64{}
	err := eachField(data, func(field protoField) error {
		switch field.number {
		case 1:
			dimensions, err := field.int64s()
			if err != nil {
				return err
			}
			for _, dimension := range dimensions {
				shape = append(shape, int(dimension))
			}
		case 2:
			elementType = int(field.varint)
		case 4:
			floats = append(floats, field.float32s()...)
		case 5, 7:
			values, err := field.int64s()
			if err != nil {
				return err
			}
			integers = append(integers, values...)
		case 8:
			name = string(field.bytes)
		case 9:
			raw = field.bytes
		case 13, 14:
			return fmt.Errorf("onnx: %s keeps its data in another file", name)
		}
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	tensor := &Tensor{Shape: shape}
	count := tensor.size()
	switch elementType {
	case floatType:
		if raw != nil {
			floats = make([]float32, count)
			for index := range floats {
				floats[index] = math.Float32frombits(binary.LittleEndian.Uint32(raw[index*4:]))
			}
		}
		tensor.Floats = floats
	case int64Type, int32Type, boolType:
		if raw != nil {
			size := map[int]int{int64Type: 8, int32Type: 4, boolType: 1}[elementType]
			integers = make([]int64, count)
			for index := range integers {
				switch size {
				case 8:
					integers[index] = int64(binary.LittleEndian.Uint64(raw[index*8:]))
				case 4:
					integers[index] = int64(int32(binary.LittleEndian.Uint32(raw[index*4:])))
				default:
					integers[index] = int64(raw[index])
				}
			}
		}
		tensor.Integers = integers
	case uint8Type, int8Type:
		bytes := make([]int32, count)
		for index := range bytes {
			var value byte
			if raw != nil {
				value = raw[index]
			} else {
				value = byte(integers[index])
			}
			if elementType == int8Type {
				bytes[index] = int32(int8(value))
			} else {
				bytes[index] = int32(value)
			}
		}
		tensor.Bytes = bytes
		tensor.IsSigned = elementType == int8Type
	default:
		return "", nil, fmt.Errorf("onnx: %s has elements of type %d, which the reader doesn't know", name, elementType)
	}
	return name, tensor, nil
}
