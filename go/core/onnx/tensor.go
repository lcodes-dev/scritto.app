package onnx

// Tensor is a value of the graph: its shape, and its elements as floats, integers, or 8-bit numbers;
// only one of the three is set.
type Tensor struct {
	Shape    []int
	Floats   []float32
	Integers []int64
	// Bytes are the elements of uint8 and int8 tensors; IsSigned tells which.
	Bytes    []int32
	IsSigned bool
}

// FloatTensor and IntegerTensor make tensors of a shape from their elements.
func FloatTensor(shape []int, values []float32) *Tensor {
	return &Tensor{Shape: shape, Floats: values}
}

func IntegerTensor(shape []int, values []int64) *Tensor {
	return &Tensor{Shape: shape, Integers: values}
}

func (tensor *Tensor) size() int {
	return sizeOf(tensor.Shape)
}

func sizeOf(shape []int) int {
	count := 1
	for _, dimension := range shape {
		count *= dimension
	}
	return count
}

func (tensor *Tensor) isFloat() bool { return tensor.Floats != nil }
func (tensor *Tensor) isBytes() bool { return tensor.Bytes != nil }

// asFloats and asIntegers read any tensor's elements as the other kind, as Cast does.
func (tensor *Tensor) asFloats() []float32 {
	if tensor.isFloat() {
		return tensor.Floats
	}
	values := make([]float32, tensor.size())
	for index := range values {
		if tensor.isBytes() {
			values[index] = float32(tensor.Bytes[index])
		} else {
			values[index] = float32(tensor.Integers[index])
		}
	}
	return values
}

func (tensor *Tensor) asIntegers() []int64 {
	if tensor.Integers != nil {
		return tensor.Integers
	}
	values := make([]int64, tensor.size())
	for index := range values {
		if tensor.isBytes() {
			values[index] = int64(tensor.Bytes[index])
		} else {
			values[index] = int64(tensor.Floats[index])
		}
	}
	return values
}

// withShape is the same elements in another shape.
func (tensor *Tensor) withShape(shape []int) *Tensor {
	return &Tensor{Shape: shape, Floats: tensor.Floats, Integers: tensor.Integers, Bytes: tensor.Bytes, IsSigned: tensor.IsSigned}
}

// pick makes a tensor of the same kind from the elements at indexes.
func (tensor *Tensor) pick(shape []int, indexes []int) *Tensor {
	picked := &Tensor{Shape: shape, IsSigned: tensor.IsSigned}
	switch {
	case tensor.isFloat():
		picked.Floats = make([]float32, len(indexes))
		for at, index := range indexes {
			picked.Floats[at] = tensor.Floats[index]
		}
	case tensor.isBytes():
		picked.Bytes = make([]int32, len(indexes))
		for at, index := range indexes {
			picked.Bytes[at] = tensor.Bytes[index]
		}
	default:
		picked.Integers = make([]int64, len(indexes))
		for at, index := range indexes {
			picked.Integers[at] = tensor.Integers[index]
		}
	}
	return picked
}

// stridesOf: how far apart the elements of each dimension are.
func stridesOf(shape []int) []int {
	strides := make([]int, len(shape))
	stride := 1
	for dimension := len(shape) - 1; dimension >= 0; dimension-- {
		strides[dimension] = stride
		stride *= shape[dimension]
	}
	return strides
}

// broadcast lines two shapes up as numpy does, and gives for each element of the result the element of each.
func broadcast(first []int, second []int) ([]int, []int, []int, bool) {
	rank := max(len(first), len(second))
	padded := func(shape []int) []int {
		ones := make([]int, rank-len(shape))
		for dimension := range ones {
			ones[dimension] = 1
		}
		return append(ones, shape...)
	}
	first, second = padded(first), padded(second)
	shape := make([]int, rank)
	for dimension := range shape {
		switch {
		case first[dimension] == second[dimension] || second[dimension] == 1:
			shape[dimension] = first[dimension]
		case first[dimension] == 1:
			shape[dimension] = second[dimension]
		default:
			return nil, nil, nil, false
		}
	}
	return shape, broadcastIndexes(first, shape), broadcastIndexes(second, shape), true
}

func broadcastIndexes(shape []int, to []int) []int {
	strides := stridesOf(shape)
	for dimension := range shape {
		if shape[dimension] == 1 && to[dimension] != 1 {
			strides[dimension] = 0
		}
	}
	indexes := make([]int, sizeOf(to))
	counter := make([]int, len(to))
	index := 0
	for at := range indexes {
		indexes[at] = index
		for dimension := len(to) - 1; dimension >= 0; dimension-- {
			counter[dimension]++
			index += strides[dimension]
			if counter[dimension] < to[dimension] {
				break
			}
			index -= strides[dimension] * counter[dimension]
			counter[dimension] = 0
		}
	}
	return indexes
}
