// Package nativegpu runs one compiled, data-only image classifier. No host
// interpreter, user-supplied kernels, filesystem inputs or CPU fallback.
package nativegpu

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

const Digest = "sha256:ac0223c0ecb41cb47210915e915e15523e6fbc7e017a6151f8c6729a53c771b9"
const Repository = "builtin.hyperlooms/digits-v1"
const Values = 640

//go:embed digits.txt
var spec string

var invalid = errors.New("expected 1 to 64 binary 5 by 7 digit images")
var unavailable = errors.New("no working GPU driver for the digit classifier")

type device struct{ Name, Driver, Backend, ID string }
type answer struct {
	Device device
	Scores []uint32
}

func (d device) binding() string {
	return d.key() + "/" + d.version() + "/" + d.platform() + "/digits-v1"
}
func (d device) allowed(pin string) bool { return pin == "" || pin == d.binding() }

type runner func([]uint32, int, string) (answer, error)

var clean = regexp.MustCompile("[^a-zA-Z0-9 ._()+-]")

func (d device) label() string {
	return strings.Join(strings.Fields(clean.ReplaceAllString(d.Name, " ")), " ")
}
func (d device) key() string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%s/%s/%s", runtime.GOOS, runtime.GOARCH, d.Backend, d.Name, d.ID)))
	return fmt.Sprintf("GPU-%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}
func (d device) version() string {
	h := sha256.Sum256([]byte(d.Driver))
	return fmt.Sprintf("%x", h[:10])
}
func (d device) platform() string { return runtime.GOOS + "-" + runtime.GOARCH + "-" + d.Backend }
func Supported() bool {
	return runtime.GOOS == "windows" && runtime.GOARCH == "amd64" || runtime.GOOS == "linux" && (runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64") || runtime.GOOS == "darwin" && runtime.GOARCH == "arm64"
}
func templates() []string {
	normalized := strings.TrimSpace(strings.ReplaceAll(spec, "\r", ""))
	if fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(normalized))) != Digest {
		return nil
	}
	return strings.Split(normalized, "\n")[1:]
}
func encode(images []string) ([]uint32, error) {
	patterns := templates()
	if len(patterns) != 10 || len(images) < 1 || len(images) > 64 {
		return nil, invalid
	}
	v := make([]uint32, 0, (10+len(images))*35)
	for _, s := range append(patterns, images...) {
		if len(s) != 35 {
			return nil, invalid
		}
		for i := range 35 {
			if s[i] != '0' && s[i] != '1' {
				return nil, invalid
			}
			v = append(v, uint32(s[i]-'0'))
		}
	}
	return v, nil
}
func verify(images []string, a answer) ([]int, error) {
	data, err := encode(images)
	if err != nil || len(a.Scores) != len(images)*10 || a.Device.label() == "" || len(a.Device.label()) > 150 || a.Device.Driver == "" {
		return nil, unavailable
	}
	predictions := make([]int, len(images))
	for i := range images {
		best := uint32(36)
		for k := range 10 {
			var score uint32
			for j := range 35 {
				score += data[(10+i)*35+j] ^ data[k*35+j]
			}
			if a.Scores[10*i+k] != score {
				return nil, unavailable
			}
			if score < best {
				best = score
				predictions[i] = k
			}
		}
	}
	return predictions, nil
}

// Worker isolates driver crashes and hangs from the session. Each driver is
// attempted in a new process. The parent enforces the deadline and replay.
func Worker(name string, in io.Reader, out io.Writer) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	raw, err := io.ReadAll(io.LimitReader(in, 4097))
	var req struct {
		Images []string
		Pin    string
	}
	if err != nil || len(raw) > 4096 || json.Unmarshal(raw, &req) != nil {
		return invalid
	}
	images := req.Images
	v, err := encode(images)
	if err != nil {
		return err
	}
	fn := drivers()[name]
	if fn == nil {
		return unavailable
	}
	a, err := fn(v, len(images)*10, req.Pin)
	if err != nil {
		return err
	}
	if _, err = verify(images, a); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(a)
}

func dispatch(ctx context.Context, images []string, expected string) (device, []int, error) {
	if _, err := encode(images); err != nil {
		return device{}, nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return device{}, nil, err
	}
	payload, _ := json.Marshal(struct {
		Images []string
		Pin    string
	}{images, expected})
	for _, name := range []string{"cuda", "metal", "hip", "opencl"} {
		if drivers()[name] == nil || expected != "" && !strings.HasSuffix(expected, "-"+name+"/digits-v1") {
			continue
		}
		child, cancel := context.WithTimeout(ctx, 30*time.Second)
		cmd := exec.CommandContext(child, exe, "native-gpu-worker", name)
		cmd.Stdin = bytes.NewReader(payload)
		raw, e := cmd.Output()
		cancel()
		var a answer
		if ctx.Err() != nil {
			return device{}, nil, ctx.Err()
		}
		if e != nil || len(raw) > 16384 || json.Unmarshal(raw, &a) != nil || a.Device.Backend != name || !a.Device.allowed(expected) {
			continue
		}
		if labels, e := verify(images, a); e == nil {
			return a.Device, labels, nil
		}
	}
	return device{}, nil, unavailable
}

func Check(ctx context.Context) windowsdirectml.SetupReport {
	r := windowsdirectml.SetupReport{HostOS: runtime.GOOS, HostArch: runtime.GOARCH, RuntimeTarget: "digits", Qualification: "Private digit images only. Operator approval and one-job consent are required."}
	patterns := templates()
	if len(patterns) != 10 {
		return r
	}
	batch := make([]string, 64)
	for i := range batch {
		b := []byte(patterns[i%10])
		if i >= 10 {
			b[i%35] ^= 1
		}
		batch[i] = string(b)
	}
	d, _, err := dispatch(ctx, batch, "")
	if err != nil {
		r.Checks = []windowsdirectml.SetupCheck{{Name: "gpu_compute", Detail: "No supported GPU passed. Check the graphics driver • CUDA, GPU OpenCL or Apple Metal. No CPU substitution."}}
		return r
	}
	r.LocalGpuSmokePass = true
	r.VerifiedValues = Values
	r.RecipeDigest = Digest
	r.AdapterName = d.label()
	r.GPUUUID = d.key()
	r.DriverVersion = d.version()
	// This recipe uses bounded buffers, not a dedicated VRAM claim.
	r.SharedMemory = true
	r.TorchVersion = d.platform()
	r.DirectMLVersion = "digits-v1"
	r.Checks = []windowsdirectml.SetupCheck{{Name: "gpu_compute", Passed: true, Detail: d.label() + " · " + d.platform() + " · 640 distances verified. Up to 64 images per private job."}}
	return r
}

func Run(ctx context.Context, input []byte, gpu, driver, platform, model string, started func(context.Context) error) ([]byte, error) {
	var req struct {
		Images []string `json:"images"`
	}
	if len(input) > 4096 || json.Unmarshal(input, &req) != nil {
		return nil, invalid
	}
	if _, err := encode(req.Images); err != nil {
		return nil, err
	}
	if err := started(ctx); err != nil {
		return nil, err
	}
	d, predictions, err := dispatch(ctx, req.Images, gpu+"/"+driver+"/"+platform)
	if err != nil || d.version() != driver || d.platform()+"/digits-v1" != platform || d.label() != model {
		return nil, unavailable
	}
	return json.Marshal(struct {
		Model       string `json:"model"`
		Predictions []int  `json:"predictions"`
	}{"digits-v1", predictions})
}
