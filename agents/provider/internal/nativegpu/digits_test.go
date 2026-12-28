package nativegpu

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestModelReplay(t *testing.T) {
	font := templates()
	if len(font) != 10 {
		t.Fatal("model pin changed")
	}
	batch := make([]string, 64)
	scores := make([]uint32, Values)
	for i := range batch {
		batch[i] = font[i%10]
		for j, s := range font {
			for p := range 35 {
				if batch[i][p] != s[p] {
					scores[10*i+j]++
				}
			}
		}
	}
	a := answer{device{"Test GPU", "1", "test", "0"}, scores}
	labels, err := verify(batch, a)
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range labels {
		if n != i%10 {
			t.Fatal(i, n)
		}
	}
	a.Scores[52]++
	if _, err := verify(batch, a); err == nil {
		t.Fatal("accepted modified score")
	}
	if _, err := verify(batch, answer{a.Device, scores[:100]}); err == nil {
		t.Fatal("truncated result")
	}
}
func TestInputLimitsBeforeLaunch(t *testing.T) {
	for _, batch := range [][]string{nil, {""}, {strings.Repeat("0", 34)}, {strings.Repeat("2", 35)}, make([]string, 65)} {
		if _, err := encode(batch); err == nil {
			t.Fatalf("invalid inputs accepted: %q", batch)
		}
	}
	called := false
	if _, err := Run(context.Background(), []byte(`{"images":["x"]}`), "", "", "", "", func(context.Context) error { called = true; return nil }); err == nil || called {
		t.Fatal("started invalid workload")
	}
	if Worker("cpu", strings.NewReader(`["`+templates()[0]+`"]`), &bytes.Buffer{}) == nil {
		t.Fatal("CPU fallback enabled")
	}
}
func TestDeviceBinding(t *testing.T) {
	gpu := device{"GPU", "1", "cuda", "0"}
	if len(gpu.key()) != 40 {
		t.Fatal("unexpected id")
	}
	before, driver := gpu.key(), gpu.version()
	gpu.Driver = "2"
	if gpu.key() != before || gpu.version() == driver {
		t.Fatal("driver binding")
	}
	gpu.Backend = "opencl"
	if gpu.key() == before {
		t.Fatal("backend binding")
	}
}
