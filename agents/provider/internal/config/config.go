package config

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/windowsdirectml"
)

const (
	defaultAgentID       = "local-agent"
	defaultHealthAddress = "127.0.0.1:9091"
	defaultLogLevel      = "INFO"
)

var canonicalNodeID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

const HostedOrigin = "https://hyperlooms-core-mariadb.onrender.com"

type Config struct {
	Hosted                          bool
	AgentID                         string
	HealthAddress                   string
	LogLevel                        string
	GrpcAddress                     string
	NodeID                          string
	ServerCA                        string
	ClientCert                      string
	ClientKey                       string
	StateDir                        string
	RuntimeRecoveryEnabled          bool
	InputReadEnabled                bool
	ExecutionEnabled                bool
	WindowsDirectMLExecutionEnabled bool
	WindowsAMDVRAMBytes             uint64
}

func Load() (Config, error) {
	connection, err := readConnectionFile()
	if err != nil {
		return Config{}, err
	}
	recoverySetting := valueOrDefault("HYPERLOOMS_AGENT_RUNTIME_RECOVERY_ENABLED", "false")
	if recoverySetting != "true" && recoverySetting != "false" {
		return Config{}, fmt.Errorf("HYPERLOOMS_AGENT_RUNTIME_RECOVERY_ENABLED must be true or false")
	}
	inputReadSetting := valueOrDefault("HYPERLOOMS_AGENT_INPUT_READ_ENABLED", "false")
	if inputReadSetting != "true" && inputReadSetting != "false" {
		return Config{}, fmt.Errorf("HYPERLOOMS_AGENT_INPUT_READ_ENABLED must be true or false")
	}
	executionSetting := valueOrDefault("HYPERLOOMS_AGENT_EXECUTION_ENABLED", "false")
	if executionSetting != "true" && executionSetting != "false" {
		return Config{}, fmt.Errorf("HYPERLOOMS_AGENT_EXECUTION_ENABLED must be true or false")
	}
	windowsSetting := valueOrDefault("HYPERLOOMS_AGENT_WINDOWS_DIRECTML_EXECUTION_ENABLED", "false")
	if windowsSetting != "true" && windowsSetting != "false" {
		return Config{}, fmt.Errorf("HYPERLOOMS_AGENT_WINDOWS_DIRECTML_EXECUTION_ENABLED must be true or false")
	}
	var windowsVRAM uint64
	if value := valueOrDefault("HYPERLOOMS_WINDOWS_AMD_VRAM_BYTES", ""); value != "" {
		var parseErr error
		windowsVRAM, parseErr = strconv.ParseUint(value, 10, 64)
		if parseErr != nil || windowsVRAM < 1<<30 || windowsVRAM > 64<<30 {
			return Config{}, fmt.Errorf("HYPERLOOMS_WINDOWS_AMD_VRAM_BYTES must be 1-64 GiB in bytes")
		}
	}
	cfg := Config{
		Hosted:                          connection.SchemaVersion == 2,
		AgentID:                         valueOrDefault("HYPERLOOMS_AGENT_ID", defaultAgentID),
		HealthAddress:                   valueOrDefault("HYPERLOOMS_AGENT_HEALTH_ADDRESS", defaultHealthAddress),
		LogLevel:                        valueOrDefault("HYPERLOOMS_LOG_LEVEL", defaultLogLevel),
		GrpcAddress:                     valueOrDefault("HYPERLOOMS_AGENT_GRPC_ADDRESS", connection.GrpcAddress),
		NodeID:                          valueOrDefault("HYPERLOOMS_AGENT_NODE_ID", connection.NodeID),
		ServerCA:                        valueOrDefault("HYPERLOOMS_AGENT_SERVER_CA", connection.ServerCA),
		ClientCert:                      valueOrDefault("HYPERLOOMS_AGENT_CLIENT_CERT", connection.ClientCert),
		ClientKey:                       valueOrDefault("HYPERLOOMS_AGENT_CLIENT_KEY", connection.ClientKey),
		StateDir:                        valueOrDefault("HYPERLOOMS_AGENT_STATE_DIR", connection.StateDir),
		RuntimeRecoveryEnabled:          recoverySetting == "true",
		InputReadEnabled:                inputReadSetting == "true",
		ExecutionEnabled:                executionSetting == "true",
		WindowsDirectMLExecutionEnabled: windowsSetting == "true",
		WindowsAMDVRAMBytes:             windowsVRAM,
	}

	if strings.TrimSpace(cfg.AgentID) == "" {
		return Config{}, fmt.Errorf("HYPERLOOMS_AGENT_ID must not be blank")
	}
	if _, _, err := net.SplitHostPort(cfg.HealthAddress); err != nil {
		return Config{}, fmt.Errorf("invalid HYPERLOOMS_AGENT_HEALTH_ADDRESS: %w", err)
	}
	if cfg.Hosted {
		if cfg.NodeID != connection.NodeID || cfg.ClientKey != connection.ClientKey ||
			cfg.StateDir != connection.StateDir || cfg.ServerCA != "" || cfg.ClientCert != "" || cfg.GrpcAddress != "" {
			return Config{}, fmt.Errorf("hosted presence cannot be combined with manual credentials")
		}
	} else if cfg.GrpcAddress != "" {
		host, _, err := net.SplitHostPort(cfg.GrpcAddress)
		if err != nil {
			return Config{}, fmt.Errorf("invalid HYPERLOOMS_AGENT_GRPC_ADDRESS: %w", err)
		}
		if host == "" {
			return Config{}, fmt.Errorf("HYPERLOOMS_AGENT_GRPC_ADDRESS requires a host")
		}
		if !canonicalNodeID.MatchString(cfg.NodeID) || cfg.ServerCA == "" || cfg.ClientCert == "" || cfg.ClientKey == "" {
			return Config{}, fmt.Errorf("agent gRPC requires node ID, server CA, client certificate and key")
		}
		if cfg.StateDir == "" || !filepath.IsAbs(cfg.StateDir) ||
			filepath.Dir(filepath.Clean(cfg.StateDir)) == filepath.Clean(cfg.StateDir) {
			return Config{}, fmt.Errorf("agent gRPC requires an absolute, non-root HYPERLOOMS_AGENT_STATE_DIR")
		}
	} else if cfg.NodeID != "" || cfg.ServerCA != "" || cfg.ClientCert != "" || cfg.ClientKey != "" {
		return Config{}, fmt.Errorf("agent gRPC address is required when credentials are configured")
	}
	if cfg.RuntimeRecoveryEnabled && cfg.GrpcAddress == "" {
		return Config{}, fmt.Errorf("runtime recovery requires enrolled agent gRPC configuration")
	}
	if cfg.InputReadEnabled && cfg.GrpcAddress == "" {
		return Config{}, fmt.Errorf("input read requires enrolled agent gRPC configuration")
	}
	if cfg.ExecutionEnabled && (!cfg.InputReadEnabled || cfg.GrpcAddress == "") {
		return Config{}, fmt.Errorf("execution requires input read and enrolled gRPC configuration")
	}
	if cfg.WindowsDirectMLExecutionEnabled {
		pythonPath, pythonErr := windowsdirectml.ConfiguredPython()
		if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" || !cfg.ExecutionEnabled ||
			cfg.WindowsAMDVRAMBytes == 0 || cfg.RuntimeRecoveryEnabled ||
			pythonErr != nil || !filepath.IsAbs(pythonPath) {
			return Config{}, fmt.Errorf("Windows DirectML test execution requires native Windows amd64, execution/input gates, a 1-64 GiB memory claim, an absolute Python path, and no Docker recovery")
		}
	}
	if cfg.ExecutionEnabled && runtime.GOOS == "linux" && runtime.GOARCH == "amd64" && !cfg.RuntimeRecoveryEnabled {
		return Config{}, fmt.Errorf("Linux execution requires runtime recovery")
	}
	if cfg.ExecutionEnabled && (runtime.GOOS != "linux" || runtime.GOARCH != "amd64") && !cfg.WindowsDirectMLExecutionEnabled {
		return Config{}, fmt.Errorf("remote execution requires Linux amd64 or an explicitly enabled native Windows DirectML test lane")
	}

	return cfg, nil
}

func valueOrDefault(name, fallback string) string {
	value, exists := os.LookupEnv(name)
	if !exists {
		return fallback
	}
	return strings.TrimSpace(value)
}
