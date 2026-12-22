package windowsdirectml

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

//go:embed recipe.py
var approvedRecipe string

//go:embed intel620.py
var intelRecipe string

const IntelRepository = "builtin.hyperlooms/windows-directml-uhd620-linear-v1"

func TrialDigest(model string) string {
	if model == Intel620Model {
		hash := sha256.Sum256([]byte(intelRecipe))
		return "sha256:" + hex.EncodeToString(hash[:])
	}
	return BuiltinDigest()
}

const maxArtifactBytes = 1_048_576

const BuiltinRepository = "builtin.hyperlooms/windows-directml-linear-regression-v1"

func BuiltinDigest() string {
	hash := sha256.Sum256([]byte(approvedRecipe))
	return "sha256:" + hex.EncodeToString(hash[:])
}

type SmokeResult struct {
	SchemaVersion   int    `json:"schemaVersion"`
	Backend         string `json:"backend"`
	VerifiedValues  int    `json:"verifiedValues"`
	AdapterIndex    int    `json:"adapterIndex"`
	AdapterName     string `json:"adapterName"`
	TorchVersion    string `json:"torchVersion"`
	DirectMLVersion string `json:"directmlVersion"`
}

type recipeResult struct {
	SchemaVersion    int       `json:"schemaVersion"`
	Device           string    `json:"device"`
	Epochs           int       `json:"epochs"`
	Weights          []float64 `json:"weights"`
	Bias             float64   `json:"bias"`
	MeanSquaredError float64   `json:"meanSquaredError"`
}

// Smoke performs one fixed, local DirectML tensor operation. It does not enroll
// the host, verify isolation, or authorize a remote workload.
func Smoke(ctx context.Context) (SmokeResult, error) {
	return smokeWith(ctx, approvedRecipe)
}

func smokeWith(ctx context.Context, script string) (SmokeResult, error) {
	output, err := runPython(ctx, script, "--smoke", nil, time.Minute)
	if err != nil {
		return SmokeResult{}, err
	}
	return parseSmoke(output)
}

func parseSmoke(output []byte) (SmokeResult, error) {
	var result SmokeResult
	if err := strictJSON(output, &result); err != nil || result.SchemaVersion != 1 ||
		result.Backend != "directml" || result.VerifiedValues != 256 || result.AdapterName == "" ||
		result.AdapterIndex < 0 || result.TorchVersion == "" || result.DirectMLVersion == "" {
		return SmokeResult{}, errors.New("DirectML smoke returned an invalid result")
	}
	return result, nil
}

// RunLocalApprovedRecipe executes only the embedded linear-regression recipe
// against bounded JSON. This is a diagnostic runner contract, NOT a sandbox or
// a remote-command handler. Never call it on data from an untrusted requester.
func RunLocalApprovedRecipe(ctx context.Context, input []byte) ([]byte, error) {
	if len(input) == 0 || len(input) > maxArtifactBytes {
		return nil, errors.New("recipe input must be 1 byte to 1 MiB")
	}
	output, err := runPython(ctx, approvedRecipe, "--run", input, 3*time.Minute)
	if err != nil {
		return nil, err
	}
	if err := validateRecipeResult(output); err != nil {
		return nil, err
	}
	return output, nil
}

// ExecuteLease is the private Windows test-lane adapter for an already
// certificate-bound, fenced command. It is native code, not a sandbox for
// arbitrary Python or untrusted workloads.
func ExecuteLease(ctx context.Context, input []byte, expectedGPUUUID, repository, digest string,
	maxRuntime time.Duration, onStarted func(context.Context) error) ([]byte, error) {
	if repository != BuiltinRepository || digest != BuiltinDigest() {
		return nil, errors.New("Windows DirectML recipe identity is not pinned to this agent")
	}
	return executeChecked(ctx, approvedRecipe, input, expectedGPUUUID, maxRuntime, onStarted)
}

// ExecuteHostedLease keeps the integrated GPU path out of the general mTLS runner.
func ExecuteHostedLease(ctx context.Context, input []byte, expectedGPUUUID, repository, digest string,
	maxRuntime time.Duration, onStarted func(context.Context) error) ([]byte, error) {
	if repository == IntelRepository && digest == TrialDigest(Intel620Model) {
		if len(input) > 32768 {
			return nil, errors.New("Intel trial sample exceeds 32 KiB")
		}
		return executeChecked(ctx, intelRecipe, input, expectedGPUUUID, maxRuntime, onStarted)
	}
	return ExecuteLease(ctx, input, expectedGPUUUID, repository, digest, maxRuntime, onStarted)
}

func executeChecked(ctx context.Context, script string, input []byte, expectedGPUUUID string,
	maxRuntime time.Duration, onStarted func(context.Context) error) ([]byte, error) {
	if len(input) == 0 || len(input) > maxArtifactBytes || maxRuntime <= 0 || maxRuntime > 3*time.Minute {
		return nil, errors.New("Windows DirectML input or runtime exceeds test-lane limits")
	}
	adapters, err := Discover(ctx)
	if err != nil {
		return nil, fmt.Errorf("recheck Windows GPU: %w", err)
	}
	smoke, err := smokeWith(ctx, script)
	if err != nil {
		return nil, fmt.Errorf("recheck DirectML GPU: %w", err)
	}
	if !matchesExpectedAdapter(adapters, expectedGPUUUID, smoke.AdapterName) {
		return nil, errors.New("DirectML GPU no longer matches the leased adapter")
	}
	if onStarted != nil {
		if err := onStarted(ctx); err != nil {
			return nil, fmt.Errorf("authorize DirectML process start: %w", err)
		}
	}
	output, err := runPython(ctx, script, "--run", input, maxRuntime)
	if err != nil {
		return nil, err
	}
	if err := validateRecipeResult(output); err != nil {
		return nil, err
	}
	return output, nil
}

func matchesExpectedAdapter(adapters []Adapter, gpuUUID, directMLName string) bool {
	matched := false
	for _, adapter := range adapters {
		if adapter.matches(directMLName) {
			if matched || adapter.GPUUUID != gpuUUID {
				return false
			}
			matched = true
		}
	}
	return matched
}

func validateRecipeResult(output []byte) error {
	var result recipeResult
	if err := strictJSON(output, &result); err != nil || result.SchemaVersion != 1 ||
		result.Device != "directml" || result.Epochs < 1 || result.Epochs > 100 ||
		len(result.Weights) < 1 || len(result.Weights) > 64 ||
		!finite(result.Bias) || !finite(result.MeanSquaredError) ||
		result.MeanSquaredError < 0 {
		return errors.New("DirectML recipe returned an invalid result")
	}
	for _, weight := range result.Weights {
		if !finite(weight) {
			return errors.New("DirectML recipe returned non-finite weights")
		}
	}
	return nil
}

func strictJSON(data []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err == nil {
		return errors.New("multiple JSON values")
	} else if !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func runPython(ctx context.Context, script, mode string, input []byte, timeout time.Duration) ([]byte, error) {
	if runtime.GOOS != "windows" {
		return nil, errors.New("DirectML local runner requires native Windows")
	}
	if err := armProcessLifetime(); err != nil {
		return nil, fmt.Errorf("Windows DirectML process lifetime guard unavailable: %w", err)
	}
	python, err := SelectedPython()
	if err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	command := exec.Command(python, "-I", "-c", script, mode)
	command.Env = sanitizedRuntimeEnv(command.Environ())
	command.WaitDelay = 3 * time.Second
	command.Stdin = bytes.NewReader(input)
	var stdout, stderr cappedBuffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := runGuardedCommand(runCtx, command); err != nil {
		if runCtx.Err() != nil {
			return nil, fmt.Errorf("DirectML recipe timed out or was canceled: %w", runCtx.Err())
		}
		return nil, fmt.Errorf("DirectML recipe failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if stdout.Len() == 0 || stdout.Len() > maxArtifactBytes {
		return nil, errors.New("DirectML recipe output is empty or over limit")
	}
	return stdout.Bytes(), nil
}

type cappedBuffer struct{ bytes.Buffer }

func (buffer *cappedBuffer) Write(data []byte) (int, error) {
	if buffer.Len()+len(data) > maxArtifactBytes {
		return 0, errors.New("Python output exceeds 1 MiB")
	}
	return buffer.Buffer.Write(data)
}
