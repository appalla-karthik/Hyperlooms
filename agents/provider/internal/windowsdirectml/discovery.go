package windowsdirectml

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const discoveryCommand = "Get-CimInstance Win32_VideoController | Select-Object Name,PNPDeviceID,DriverVersion,AdapterRAM,Status | ConvertTo-Json -Compress"

const Intel620Model = "Intel(R) UHD Graphics 620"

var intel620 = regexp.MustCompile(`(?i)^Intel(?:\(R\))?\s+UHD\s+Graphics\s+620$`)

func (a Adapter) matches(name string) bool {
	return (a.DiscreteCandidate && SameRXModel(a.Name, name)) ||
		(a.SharedCandidate && a.Name == Intel620Model && intel620.MatchString(strings.TrimSpace(name)))
}

var rxModel = regexp.MustCompile(`(?i)\bRX\s+[0-9]{3,5}[A-Z]*\b`)

// SameRXModel compares the discrete model token, tolerating vendor branding
// differences between Windows WMI and DirectML adapter names.
func SameRXModel(first, second string) bool {
	a, b := rxModel.FindString(first), rxModel.FindString(second)
	return a != "" && strings.EqualFold(strings.Join(strings.Fields(a), " "),
		strings.Join(strings.Fields(b), " "))
}

// Adapter is diagnostic inventory, never a verified or schedulable GPU claim.
// WMI AdapterRAM is a uint32 hint and is not reliable capacity evidence.
type Adapter struct {
	Name                    string `json:"name"`
	GPUUUID                 string `json:"gpuUuid"`
	DriverVersion           string `json:"driverVersion"`
	HardwareIDHash          string `json:"hardwareIdHash"`
	ReportedAdapterRAMBytes uint64 `json:"reportedAdapterRamBytes"`
	SharedCandidate         bool   `json:"sharedCandidate,omitempty"`
	DiscreteCandidate       bool   `json:"discreteCandidate"`
}

type cimAdapter struct {
	Name          string `json:"Name"`
	PNPDeviceID   string `json:"PNPDeviceID"`
	DriverVersion string `json:"DriverVersion"`
	AdapterRAM    uint64 `json:"AdapterRAM"`
	Status        string `json:"Status"`
}

func Discover(ctx context.Context) ([]Adapter, error) {
	if runtime.GOOS != "windows" {
		return nil, errors.New("Windows GPU discovery requires native Windows")
	}
	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(probeCtx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", discoveryCommand).Output()
	if err != nil {
		return nil, fmt.Errorf("Windows video-controller query failed: %w", err)
	}
	return parseAdapters(output)
}

func parseAdapters(output []byte) ([]Adapter, error) {
	if len(output) == 0 || len(output) > 64*1024 {
		return nil, errors.New("video-controller response is empty or over limit")
	}
	var entries []cimAdapter
	trimmed := strings.TrimSpace(string(output))
	if strings.HasPrefix(trimmed, "{") {
		var single cimAdapter
		if err := json.Unmarshal(output, &single); err != nil {
			return nil, fmt.Errorf("decode video controller: %w", err)
		}
		entries = []cimAdapter{single}
	} else if err := json.Unmarshal(output, &entries); err != nil {
		return nil, fmt.Errorf("decode video controllers: %w", err)
	}
	if len(entries) == 0 || len(entries) > 16 {
		return nil, errors.New("expected 1-16 video controllers")
	}
	result := make([]Adapter, 0, len(entries))
	for _, entry := range entries {
		name := strings.TrimSpace(entry.Name)
		id := strings.ToUpper(strings.TrimSpace(entry.PNPDeviceID))
		shared := strings.HasPrefix(id, "PCI\\VEN_8086&") && intel620.MatchString(name)
		if shared {
			name = Intel620Model
		}
		if name == "" || (!shared && !strings.HasPrefix(id, "PCI\\VEN_1002&")) ||
			!strings.EqualFold(strings.TrimSpace(entry.Status), "OK") {
			continue
		}
		hash := sha256.Sum256([]byte(id))
		gpuID := hex.EncodeToString(hash[:16])
		result = append(result, Adapter{
			Name: name, DriverVersion: strings.TrimSpace(entry.DriverVersion),
			GPUUUID: "GPU-" + gpuID[:8] + "-" + gpuID[8:12] + "-" + gpuID[12:16] +
				"-" + gpuID[16:20] + "-" + gpuID[20:32],
			HardwareIDHash:          hex.EncodeToString(hash[:8]),
			ReportedAdapterRAMBytes: entry.AdapterRAM,
			SharedCandidate:         shared,
			DiscreteCandidate: strings.Contains(strings.ToUpper(name), " RADEON") &&
				strings.Contains(strings.ToUpper(name), " RX "),
		})
	}
	return result, nil
}
