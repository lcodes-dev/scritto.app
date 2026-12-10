package onnx

import (
	"fmt"
	"math"
	"runtime"
	"sync"
)

// Run works out the model's outputs from its inputs, node by node.
func (model *Model) Run(inputs map[string]*Tensor) (map[string]*Tensor, error) {
	values := map[string]*Tensor{}
	for name, weight := range model.weights {
		values[name] = weight
	}
	for name, input := range inputs {
		values[name] = input
	}
	for _, step := range model.nodes {
		arguments := make([]*Tensor, len(step.inputs))
		for index, name := range step.inputs {
			if name == "" {
				continue
			}
			value, found := values[name]
			if !found {
				return nil, fmt.Errorf("onnx: %s needs %s, which nothing made", step.opType, name)
			}
			arguments[index] = value
		}
		results, err := runNode(step, arguments)
		if err != nil {
			return nil, fmt.Errorf("onnx: %s %s: %w", step.opType, step.outputs[0], err)
		}
		for index, name := range step.outputs {
			if index < len(results) {
				values[name] = results[index]
			}
		}
	}
	outputs := map[string]*Tensor{}
	for _, name := range model.outputs {
		outputs[name] = values[name]
	}
	return outputs, nil
}

func runNode(step node, arguments []*Tensor) ([]*Tensor, error) {
	one := func(result *Tensor, err error) ([]*Tensor, error) {
		if err != nil {
			return nil, err
		}
		return []*Tensor{result}, nil
	}
	switch step.opType {
	case "Constant":
		return []*Tensor{step.attributes["value"].tensor}, nil
	case "Add":
		return one(elementwise(arguments[0], arguments[1], func(a, b float32) float32 { return a + b }, func(a, b int64) int64 { return a + b }))
	case "Sub":
		return one(elementwise(arguments[0], arguments[1], func(a, b float32) float32 { return a - b }, func(a, b int64) int64 { return a - b }))
	case "Mul":
		return one(elementwise(arguments[0], arguments[1], func(a, b float32) float32 { return a * b }, func(a, b int64) int64 { return a * b }))
	case "Div":
		return one(elementwise(arguments[0], arguments[1], func(a, b float32) float32 { return a / b }, func(a, b int64) int64 { return a / b }))
	case "Pow":
		return one(elementwise(arguments[0], arguments[1], func(a, b float32) float32 {
			if b == 2 {
				return a * a
			}
			return float32(math.Pow(float64(a), float64(b)))
		}, nil))
	case "Sqrt":
		return one(eachFloat(arguments[0], func(a float32) float32 { return float32(math.Sqrt(float64(a))) }), nil)
	case "Erf":
		return one(eachFloat(arguments[0], func(a float32) float32 { return float32(math.Erf(float64(a))) }), nil)
	case "Cast":
		if step.attributes["to"].integer == floatType {
			return one(FloatTensor(arguments[0].Shape, arguments[0].asFloats()), nil)
		}
		return one(IntegerTensor(arguments[0].Shape, arguments[0].asIntegers()), nil)
	case "Shape":
		shape := make([]int64, len(arguments[0].Shape))
		for index, dimension := range arguments[0].Shape {
			shape[index] = int64(dimension)
		}
		return one(IntegerTensor([]int{len(shape)}, shape), nil)
	case "Unsqueeze":
		return one(unsqueeze(arguments, step.attributes["axes"].integers), nil)
	case "Reshape":
		return one(reshape(arguments[0], arguments[1].asIntegers()))
	case "Concat":
		return one(concat(arguments, int(step.attributes["axis"].integer)))
	case "Gather":
		return one(gather(arguments[0], arguments[1], int(step.attributes["axis"].integer)))
	case "Slice":
		return one(slice(arguments))
	case "Transpose":
		return one(transpose(arguments[0], step.attributes["perm"].integers), nil)
	case "ReduceMean":
		return one(reduceMeanOfLastAxis(arguments[0], step.attributes["axes"].integers))
	case "Softmax":
		return one(softmaxOfLastAxis(arguments[0], int(step.attributes["axis"].integer)))
	case "MatMul":
		return one(matMul(arguments[0], arguments[1]))
	case "MatMulInteger":
		return one(matMulInteger(arguments))
	case "DequantizeLinear":
		return one(dequantize(arguments))
	case "DynamicQuantizeLinear":
		return dynamicQuantize(arguments[0]), nil
	}
	return nil, fmt.Errorf("the operator isn't one the runner knows")
}

func elementwise(first *Tensor, second *Tensor, onFloats func(a, b float32) float32, onIntegers func(a, b int64) int64) (*Tensor, error) {
	shape, firstIndexes, secondIndexes, fits := broadcast(first.Shape, second.Shape)
	if !fits {
		return nil, fmt.Errorf("shapes %v and %v don't broadcast", first.Shape, second.Shape)
	}
	if !first.isFloat() && !second.isFloat() && onIntegers != nil {
		a, b := first.asIntegers(), second.asIntegers()
		values := make([]int64, len(firstIndexes))
		for index := range values {
			values[index] = onIntegers(a[firstIndexes[index]], b[secondIndexes[index]])
		}
		return IntegerTensor(shape, values), nil
	}
	a, b := first.asFloats(), second.asFloats()
	values := make([]float32, len(firstIndexes))
	for index := range values {
		values[index] = onFloats(a[firstIndexes[index]], b[secondIndexes[index]])
	}
	return FloatTensor(shape, values), nil
}

func eachFloat(tensor *Tensor, change func(a float32) float32) *Tensor {
	values := make([]float32, tensor.size())
	for index, value := range tensor.asFloats() {
		values[index] = change(value)
	}
	return FloatTensor(tensor.Shape, values)
}

func positiveAxis(axis int, rank int) int {
	if axis < 0 {
		return axis + rank
	}
	return axis
}

func unsqueeze(arguments []*Tensor, axes []int64) *Tensor {
	if len(arguments) > 1 && arguments[1] != nil {
		axes = arguments[1].asIntegers()
	}
	tensor := arguments[0]
	rank := len(tensor.Shape) + len(axes)
	added := map[int]bool{}
	for _, axis := range axes {
		added[positiveAxis(int(axis), rank)] = true
	}
	shape := []int{}
	from := 0
	for dimension := 0; dimension < rank; dimension++ {
		if added[dimension] {
			shape = append(shape, 1)
		} else {
			shape = append(shape, tensor.Shape[from])
			from++
		}
	}
	return tensor.withShape(shape)
}

func reshape(tensor *Tensor, wanted []int64) (*Tensor, error) {
	shape := make([]int, len(wanted))
	inferred := -1
	known := 1
	for index, dimension := range wanted {
		switch dimension {
		case 0:
			shape[index] = tensor.Shape[index]
		case -1:
			inferred = index
			continue
		default:
			shape[index] = int(dimension)
		}
		known *= shape[index]
	}
	if inferred >= 0 {
		shape[inferred] = tensor.size() / known
	}
	if sizeOf(shape) != tensor.size() {
		return nil, fmt.Errorf("%v can't become %v", tensor.Shape, wanted)
	}
	return tensor.withShape(shape), nil
}

func concat(tensors []*Tensor, axis int) (*Tensor, error) {
	first := tensors[0]
	axis = positiveAxis(axis, len(first.Shape))
	shape := append([]int{}, first.Shape...)
	shape[axis] = 0
	for _, tensor := range tensors {
		shape[axis] += tensor.Shape[axis]
	}
	outer := sizeOf(shape[:axis])
	if first.isFloat() {
		values := []float32{}
		for block := 0; block < outer; block++ {
			for _, tensor := range tensors {
				part := tensor.size() / outer
				values = append(values, tensor.asFloats()[block*part:(block+1)*part]...)
			}
		}
		return FloatTensor(shape, values), nil
	}
	values := []int64{}
	for block := 0; block < outer; block++ {
		for _, tensor := range tensors {
			part := tensor.size() / outer
			values = append(values, tensor.asIntegers()[block*part:(block+1)*part]...)
		}
	}
	return IntegerTensor(shape, values), nil
}

func gather(data *Tensor, indexes *Tensor, axis int) (*Tensor, error) {
	axis = positiveAxis(axis, len(data.Shape))
	outer := sizeOf(data.Shape[:axis])
	inner := sizeOf(data.Shape[axis+1:])
	length := data.Shape[axis]
	shape := append(append(append([]int{}, data.Shape[:axis]...), indexes.Shape...), data.Shape[axis+1:]...)
	chosen := indexes.asIntegers()
	picked := make([]int, 0, sizeOf(shape))
	for block := 0; block < outer; block++ {
		for _, index := range chosen {
			if index < 0 {
				index += int64(length)
			}
			if index < 0 || index >= int64(length) {
				return nil, fmt.Errorf("index %d is outside 0..%d", index, length)
			}
			start := (block*length + int(index)) * inner
			for offset := 0; offset < inner; offset++ {
				picked = append(picked, start+offset)
			}
		}
	}
	return data.pick(shape, picked), nil
}

func slice(arguments []*Tensor) (*Tensor, error) {
	data := arguments[0]
	starts, ends := arguments[1].asIntegers(), arguments[2].asIntegers()
	axes := make([]int64, len(starts))
	for index := range axes {
		axes[index] = int64(index)
	}
	if len(arguments) > 3 && arguments[3] != nil {
		axes = arguments[3].asIntegers()
	}
	steps := make([]int64, len(starts))
	for index := range steps {
		steps[index] = 1
	}
	if len(arguments) > 4 && arguments[4] != nil {
		steps = arguments[4].asIntegers()
	}
	begin := make([]int, len(data.Shape))
	shape := append([]int{}, data.Shape...)
	for index, axis := range axes {
		dimension := positiveAxis(int(axis), len(data.Shape))
		if steps[index] != 1 {
			return nil, fmt.Errorf("steps other than 1 aren't supported")
		}
		length := int64(data.Shape[dimension])
		clamp := func(at int64) int64 {
			if at < 0 {
				at += length
			}
			return min(max(at, 0), length)
		}
		from, to := clamp(starts[index]), clamp(ends[index])
		begin[dimension] = int(from)
		shape[dimension] = int(max(to-from, 0))
	}
	strides := stridesOf(data.Shape)
	picked := make([]int, 0, sizeOf(shape))
	counter := make([]int, len(shape))
	for range sizeOf(shape) {
		at := 0
		for dimension := range shape {
			at += (begin[dimension] + counter[dimension]) * strides[dimension]
		}
		picked = append(picked, at)
		for dimension := len(shape) - 1; dimension >= 0; dimension-- {
			counter[dimension]++
			if counter[dimension] < shape[dimension] {
				break
			}
			counter[dimension] = 0
		}
	}
	return data.pick(shape, picked), nil
}

func transpose(tensor *Tensor, order []int64) *Tensor {
	rank := len(tensor.Shape)
	if len(order) == 0 {
		for dimension := rank - 1; dimension >= 0; dimension-- {
			order = append(order, int64(dimension))
		}
	}
	strides := stridesOf(tensor.Shape)
	shape := make([]int, rank)
	movedStrides := make([]int, rank)
	for dimension, from := range order {
		shape[dimension] = tensor.Shape[from]
		movedStrides[dimension] = strides[from]
	}
	picked := make([]int, 0, tensor.size())
	counter := make([]int, rank)
	at := 0
	for range tensor.size() {
		picked = append(picked, at)
		for dimension := rank - 1; dimension >= 0; dimension-- {
			counter[dimension]++
			at += movedStrides[dimension]
			if counter[dimension] < shape[dimension] {
				break
			}
			at -= movedStrides[dimension] * counter[dimension]
			counter[dimension] = 0
		}
	}
	return tensor.pick(shape, picked)
}

func isLastAxis(axes []int64, rank int) bool {
	return len(axes) == 1 && positiveAxis(int(axes[0]), rank) == rank-1
}

func reduceMeanOfLastAxis(tensor *Tensor, axes []int64) (*Tensor, error) {
	if !isLastAxis(axes, len(tensor.Shape)) {
		return nil, fmt.Errorf("only the mean of the last axis is supported")
	}
	length := tensor.Shape[len(tensor.Shape)-1]
	shape := append(append([]int{}, tensor.Shape[:len(tensor.Shape)-1]...), 1)
	values := make([]float32, tensor.size()/length)
	for row := range values {
		sum := float32(0)
		for _, value := range tensor.Floats[row*length : (row+1)*length] {
			sum += value
		}
		values[row] = sum / float32(length)
	}
	return FloatTensor(shape, values), nil
}

func softmaxOfLastAxis(tensor *Tensor, axis int) (*Tensor, error) {
	if !isLastAxis([]int64{int64(axis)}, len(tensor.Shape)) {
		return nil, fmt.Errorf("only a softmax over the last axis is supported")
	}
	length := tensor.Shape[len(tensor.Shape)-1]
	values := make([]float32, tensor.size())
	for start := 0; start < len(values); start += length {
		row := tensor.Floats[start : start+length]
		largest := float32(math.Inf(-1))
		for _, value := range row {
			largest = max(largest, value)
		}
		sum := float32(0)
		for index, value := range row {
			values[start+index] = float32(math.Exp(float64(value - largest)))
			sum += values[start+index]
		}
		for index := range row {
			values[start+index] /= sum
		}
	}
	return FloatTensor(tensor.Shape, values), nil
}

// matMul multiplies the last two dimensions; the others are the same in both, or the second has none.
func matMul(first *Tensor, second *Tensor) (*Tensor, error) {
	rank := len(first.Shape)
	rows, inner := first.Shape[rank-2], first.Shape[rank-1]
	columns := second.Shape[len(second.Shape)-1]
	if second.Shape[len(second.Shape)-2] != inner {
		return nil, fmt.Errorf("%v and %v don't multiply", first.Shape, second.Shape)
	}
	batches := sizeOf(first.Shape[:rank-2])
	secondBatches := sizeOf(second.Shape[:len(second.Shape)-2])
	shape := append(append([]int{}, first.Shape[:rank-2]...), rows, columns)
	values := make([]float32, batches*rows*columns)
	a, b := first.asFloats(), second.asFloats()
	for batch := 0; batch < batches; batch++ {
		aStart := batch * rows * inner
		bStart := (batch % secondBatches) * inner * columns
		for row := 0; row < rows; row++ {
			out := values[(batch*rows+row)*columns : (batch*rows+row+1)*columns]
			for k := 0; k < inner; k++ {
				factor := a[aStart+row*inner+k]
				bRow := b[bStart+k*columns : bStart+(k+1)*columns]
				for column, value := range bRow {
					out[column] += factor * value
				}
			}
		}
	}
	return FloatTensor(shape, values), nil
}

// matMulInteger multiplies 8-bit rows by an 8-bit matrix of weights, each less its zero point, into 32-bit sums.
func matMulInteger(arguments []*Tensor) (*Tensor, error) {
	first, second := arguments[0], arguments[1]
	if len(second.Shape) != 2 {
		return nil, fmt.Errorf("only a matrix of weights is supported")
	}
	inner, columns := second.Shape[0], second.Shape[1]
	rows := first.size() / inner
	firstZero := int32(0)
	if len(arguments) > 2 && arguments[2] != nil {
		firstZero = arguments[2].Bytes[0]
	}
	weights := make([]int32, len(second.Bytes))
	copy(weights, second.Bytes)
	if len(arguments) > 3 && arguments[3] != nil {
		zeros := arguments[3].Bytes
		for index := range weights {
			if len(zeros) == 1 {
				weights[index] -= zeros[0]
			} else {
				weights[index] -= zeros[index%columns]
			}
		}
	}
	sums := make([]int32, rows*columns)
	var working sync.WaitGroup
	workers := min(runtime.NumCPU(), rows)
	for worker := 0; worker < workers; worker++ {
		working.Add(1)
		go func() {
			defer working.Done()
			for row := worker; row < rows; row += workers {
				out := sums[row*columns : (row+1)*columns]
				for k, value := range first.Bytes[row*inner : (row+1)*inner] {
					factor := value - firstZero
					if factor == 0 {
						continue
					}
					weightRow := weights[k*columns : (k+1)*columns]
					for column := range out {
						out[column] += factor * weightRow[column]
					}
				}
			}
		}()
	}
	working.Wait()
	values := make([]int64, len(sums))
	for index, sum := range sums {
		values[index] = int64(sum)
	}
	shape := append(append([]int{}, first.Shape[:len(first.Shape)-1]...), columns)
	return IntegerTensor(shape, values), nil
}

func dequantize(arguments []*Tensor) (*Tensor, error) {
	quantized, scale := arguments[0], arguments[1]
	if scale.size() != 1 {
		return nil, fmt.Errorf("only one scale for the whole tensor is supported")
	}
	zero := int32(0)
	if len(arguments) > 2 && arguments[2] != nil {
		zero = arguments[2].Bytes[0]
	}
	values := make([]float32, quantized.size())
	for index, value := range quantized.Bytes {
		values[index] = float32(value-zero) * scale.Floats[0]
	}
	return FloatTensor(quantized.Shape, values), nil
}

// dynamicQuantize turns floats into 0-255, with the scale and zero point that span them and 0.
func dynamicQuantize(tensor *Tensor) []*Tensor {
	smallest, largest := float32(0), float32(0)
	for _, value := range tensor.Floats {
		smallest, largest = min(smallest, value), max(largest, value)
	}
	scale := (largest - smallest) / 255
	zero := float32(0)
	if scale != 0 {
		zero = float32(math.RoundToEven(float64(min(max(-smallest/scale, 0), 255))))
	}
	quantized := make([]int32, tensor.size())
	for index, value := range tensor.Floats {
		level := zero
		if scale != 0 {
			level = float32(math.RoundToEven(float64(value/scale))) + zero
		}
		quantized[index] = int32(min(max(level, 0), 255))
	}
	return []*Tensor{
		{Shape: tensor.Shape, Bytes: quantized},
		FloatTensor([]int{}, []float32{scale}),
		{Shape: []int{}, Bytes: []int32{int32(zero)}},
	}
}
