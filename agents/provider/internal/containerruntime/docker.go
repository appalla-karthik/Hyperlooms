package containerruntime

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	minMemoryBytes    = 256 << 20
	maxMemoryBytes    = 1 << 40
	commandTimeout    = 15 * time.Second
	maxCommandOutput  = 32 << 10
	maxArtifactBytes  = 1 << 20
	managedLabelKey   = "dev.hyperlooms.managed"
	managedLabelValue = "provider-agent"
	nodeLabelKey      = "dev.hyperlooms.node"
	leaseLabelKey     = "dev.hyperlooms.lease"
)

var (
	leaseIDPattern       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	gpuUUIDPattern       = regexp.MustCompile(`^GPU-[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	digestPattern        = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	repositoryPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(?::[0-9]{1,5})?/[a-z0-9]+(?:[._/-][a-z0-9]+)*$`)
	containerNamePattern = regexp.MustCompile(`^hyperlooms-([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})-[0-9a-f]{16}$`)
)

// Spec is a local execution request bound to a single authorized lease.
type Spec struct {
	NodeID         string
	LeaseID        string
	Image          string
	GPUUUID        string
	MemoryBytes    int64
	MaxRuntime     time.Duration
	LeaseExpiresAt time.Time
	// InputJSON is a previously verified, bounded snapshot. Nil keeps the legacy
	// no-artifact runtime path for internal tests; executable recipes require it.
	InputJSON []byte
	// Invoked immediately before docker start; failure aborts and cleans up.
	OnStarted func(context.Context) error
}

type Result struct {
	ExitCode   int
	OutputJSON []byte
}

// Execute is Linux amd64 only until other platform/driver matrices are qualified.
func Execute(ctx context.Context, spec Spec) (Result, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return Result{}, fmt.Errorf("container execution requires qualified linux/amd64 host")
	}
	if err := validate(spec); err != nil {
		return Result{}, err
	}
	if len(spec.InputJSON) == 0 {
		return Result{}, fmt.Errorf("executable recipe requires a verified input snapshot")
	}
	ctx, cancel := context.WithDeadline(ctx, minDeadline(spec))
	defer cancel()
	return runQualified(ctx, spec, verifyImage, runContainer)
}

func minDeadline(spec Spec) time.Time {
	deadline := time.Now().Add(spec.MaxRuntime)
	if spec.LeaseExpiresAt.Before(deadline) {
		return spec.LeaseExpiresAt
	}
	return deadline
}

func runContainer(ctx context.Context, spec Spec) (Result, error) {
	nonce := make([]byte, 8)
	if _, err := rand.Read(nonce); err != nil {
		return Result{}, fmt.Errorf("generate container identity: %w", err)
	}
	name := "hyperlooms-" + spec.LeaseID + "-" + hex.EncodeToString(nonce)
	return executeWith(ctx, spec, dockerCLI{}, name)
}

type commandRunner interface {
	run(context.Context, ...string) (string, error)
}

func executeWith(ctx context.Context, spec Spec, cli commandRunner, name string) (result Result, err error) {
	if err := validate(spec); err != nil {
		return Result{}, err
	}
	if !managedContainerName(name, spec.LeaseID) {
		return Result{}, fmt.Errorf("invalid managed container name")
	}
	var workDir string
	var outputPath string
	if len(spec.InputJSON) != 0 {
		workDir, err = os.MkdirTemp("", "hyperlooms-lease-")
		if err != nil {
			return Result{}, fmt.Errorf("create private artifact workspace: %w", err)
		}
		defer func() {
			if cleanupErr := os.RemoveAll(workDir); cleanupErr != nil {
				err = errors.Join(err, fmt.Errorf("remove lease workspace: %w", cleanupErr))
			}
		}()
		if strings.ContainsAny(workDir, ",\n\r") {
			return Result{}, fmt.Errorf("artifact workspace cannot be safely mounted")
		}
		inputPath := filepath.Join(workDir, "request.json")
		if err := os.WriteFile(inputPath, spec.InputJSON, 0644); err != nil {
			return Result{}, fmt.Errorf("stage bounded input: %w", err)
		}
		outputPath = filepath.Join(workDir, "result.json")
		outputFile, createErr := os.OpenFile(outputPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if createErr != nil {
			return Result{}, fmt.Errorf("create single result file: %w", createErr)
		}
		if closeErr := outputFile.Close(); closeErr != nil {
			return Result{}, fmt.Errorf("close single result file: %w", closeErr)
		}
		// The private parent is 0700; the container's non-root UID can write
		// only this mounted file, not another host path or directory.
		if err := os.Chmod(outputPath, 0666); err != nil {
			return Result{}, fmt.Errorf("permit container result write: %w", err)
		}
	}
	runCtx, cancel := context.WithDeadline(ctx, minDeadline(spec))
	defer cancel()
	if err := runCtx.Err(); err != nil {
		return Result{}, err
	}
	createArgs := []string{
		"create", "--pull=never", "--name=" + name, "--platform=linux/amd64",
		"--label=" + managedLabelKey + "=" + managedLabelValue,
		"--label=" + nodeLabelKey + "=" + spec.NodeID,
		"--label=" + leaseLabelKey + "=" + spec.LeaseID,
		"--network=none", "--read-only", "--cap-drop=ALL",
		"--security-opt=no-new-privileges=true", "--security-opt=seccomp=builtin",
		"--pids-limit=256", "--memory=" + strconv.FormatInt(spec.MemoryBytes, 10),
		"--memory-swap=" + strconv.FormatInt(spec.MemoryBytes, 10),
		"--cpus=2", "--ulimit=core=0:0", "--ulimit=nofile=1024:1024",
		"--gpus=device=" + spec.GPUUUID, "--user=65532:65532",
		"--tmpfs=/tmp:rw,nosuid,nodev,noexec,size=64m", "--log-driver=none",
		"--init", "--restart=no",
	}
	if workDir != "" {
		createArgs = append(createArgs,
			"--mount=type=bind,src="+filepath.Join(workDir, "request.json")+",dst=/inputs/request.json,readonly",
			"--mount=type=bind,src="+outputPath+",dst=/outputs/result.json",
			"--ulimit=fsize=1048576:1048576")
	}
	createArgs = append(createArgs, spec.Image)
	createdID, err := cli.run(runCtx, createArgs...)
	if err != nil {
		return Result{}, fmt.Errorf("create restricted container: %w", err)
	}
	createdID = strings.TrimSpace(createdID)
	if !dockerIDPattern.MatchString(createdID) {
		return Result{}, fmt.Errorf("Docker create did not return an exact container ID; manual recovery required for %s", name)
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), commandTimeout)
		defer cleanupCancel()
		_, cleanupErr := cli.run(cleanupCtx, "rm", "-f", createdID)
		if cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("remove managed container: %w", cleanupErr))
		}
	}()
	if err := runCtx.Err(); err != nil {
		return Result{}, err
	}
	if spec.OnStarted != nil {
		if err := spec.OnStarted(runCtx); err != nil {
			return Result{}, fmt.Errorf("authorize container start: %w", err)
		}
	}
	if _, err := cli.run(runCtx, "start", createdID); err != nil {
		return Result{}, fmt.Errorf("start restricted container: %w", err)
	}
	if err := runCtx.Err(); err != nil {
		return Result{}, err
	}
	output, err := cli.run(runCtx, "wait", createdID)
	if err != nil {
		return Result{}, fmt.Errorf("wait for restricted container: %w", err)
	}
	if err := runCtx.Err(); err != nil {
		return Result{}, err
	}
	exitCode, err := strconv.Atoi(strings.TrimSpace(output))
	if err != nil || exitCode < 0 || exitCode > 255 {
		return Result{}, fmt.Errorf("invalid container exit status")
	}
	if exitCode != 0 || workDir == "" {
		return Result{ExitCode: exitCode}, nil
	}
	info, err := os.Lstat(outputPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxArtifactBytes {
		return Result{}, fmt.Errorf("result artifact is missing, unsafe, or exceeds 1 MiB")
	}
	resultBytes, err := os.ReadFile(outputPath)
	if err != nil || len(resultBytes) == 0 || len(resultBytes) > maxArtifactBytes || !json.Valid(resultBytes) {
		return Result{}, fmt.Errorf("result artifact is unreadable or invalid JSON")
	}
	return Result{ExitCode: exitCode, OutputJSON: resultBytes}, nil
}

func validate(spec Spec) error {
	if !leaseIDPattern.MatchString(spec.NodeID) || !leaseIDPattern.MatchString(spec.LeaseID) ||
		!gpuUUIDPattern.MatchString(spec.GPUUUID) {
		return fmt.Errorf("invalid node, lease, or GPU UUID")
	}
	repository, digest, ok := strings.Cut(spec.Image, "@")
	if !ok || !repositoryPattern.MatchString(repository) || !digestPattern.MatchString(digest) {
		return fmt.Errorf("image must be an exact registry repository and SHA-256 digest")
	}
	if spec.MemoryBytes < minMemoryBytes || spec.MemoryBytes > maxMemoryBytes ||
		spec.MaxRuntime <= 0 || spec.MaxRuntime > 24*time.Hour ||
		!spec.LeaseExpiresAt.After(time.Now().Add(time.Second)) {
		return fmt.Errorf("invalid resource limit or expired lease")
	}
	if len(spec.InputJSON) > maxArtifactBytes ||
		(len(spec.InputJSON) != 0 && !json.Valid(spec.InputJSON)) {
		return fmt.Errorf("input artifact must be bounded JSON")
	}
	return nil
}

func managedContainerName(name, leaseID string) bool {
	match := containerNamePattern.FindStringSubmatch(name)
	return len(match) == 2 && match[1] == leaseID
}

type dockerCLI struct{}

func (dockerCLI) run(ctx context.Context, args ...string) (string, error) {
	// Both bind mounts and orphan recovery must address this machine.
	if os.Getenv("DOCKER_CONTEXT") != "" || (os.Getenv("DOCKER_HOST") != "" && os.Getenv("DOCKER_HOST") != localSocket) {
		return "", fmt.Errorf("provider requires the default local Docker socket")
	}
	cmd := exec.CommandContext(ctx, "docker", append([]string{"--host=" + localSocket}, args...)...)
	stdout := &boundedOutput{limit: maxCommandOutput}
	stderr := &boundedOutput{limit: maxCommandOutput}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("docker command failed: %w: %s", err, stderr.String())
	}
	return stdout.String(), nil
}

type boundedOutput struct {
	mu    sync.Mutex
	data  []byte
	limit int
}

func (output *boundedOutput) Write(p []byte) (int, error) {
	output.mu.Lock()
	defer output.mu.Unlock()
	if room := output.limit - len(output.data); room > 0 {
		output.data = append(output.data, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

func (output *boundedOutput) String() string {
	output.mu.Lock()
	defer output.mu.Unlock()
	return string(output.data)
}

var _ io.Writer = (*boundedOutput)(nil)
