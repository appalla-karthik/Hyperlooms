// Package qualification checks the public fixture independently of the GPU
// libraries. This is a correctness check, not proof of device identity.
package qualification

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

const Sample = `{"schemaVersion":1,"features":[[1],[2],[3],[4]],"targets":[2,4,6,8],"epochs":20,"learningRate":0.01}`

func Check(data []byte, backend string) error {
	return CheckPart(data, backend, 2)
}

// The wire representation is an allowlist, not a general JSON input path.
func Part(input []byte) int {
	if string(input) == Sample {
		return 2
	}
	for _, slope := range []int{1, 3, 4} {
		if string(input) == fmt.Sprintf(`{"schemaVersion":1,"features":[[1],[2],[3],[4]],"targets":[%d,%d,%d,%d],"epochs":20,"learningRate":0.01}`, slope, slope*2, slope*3, slope*4) {
			return slope
		}
	}
	return 0
}

func CheckPart(data []byte, backend string, slope int) error {
	invalid := errors.New("GPU sample did not match the 20-round reference")
	if slope < 1 || slope > 4 || (backend != "cuda" && backend != "directml") || len(data) > 16384 || !json.Valid(data) {
		return invalid
	}
	var version, epochs int
	var device string
	var weights []float64
	var bias, loss float64
	fields := map[string]any{"schemaVersion": &version, "device": &device, "epochs": &epochs, "weights": &weights, "bias": &bias, "meanSquaredError": &loss}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if t, err := decoder.Token(); err != nil || t != json.Delim('{') {
		return invalid
	}
	for decoder.More() {
		key, err := decoder.Token()
		name, ok := key.(string)
		if err != nil || !ok || fields[name] == nil || decoder.Decode(fields[name]) != nil {
			return invalid
		}
		delete(fields, name)
	}
	if len(fields) != 0 || version != 1 || device != backend || epochs != 20 || len(weights) != 1 {
		return invalid
	}
	w, b := 0.0, 0.0
	for range 20 {
		dw, db := 0.0, 0.0
		for x := 1.0; x <= 4; x++ {
			residual := w*x + b - float64(slope)*x
			dw += x * residual
			db += residual
		}
		w -= 0.005 * dw
		b -= 0.005 * db
	}
	mse := 0.0
	for x := 1.0; x <= 4; x++ {
		residual := w*x + b - float64(slope)*x
		mse += residual * residual / 4
	}
	if math.Abs(weights[0]-w) > 0.001 || math.Abs(bias-b) > 0.001 || math.Abs(loss-mse) > 0.001 {
		return invalid
	}
	return nil
}
