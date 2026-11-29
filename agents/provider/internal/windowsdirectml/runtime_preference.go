package windowsdirectml

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const maxRuntimePreferenceBytes = 2048

type runtimePreference struct {
	SchemaVersion int    `json:"schemaVersion"`
	PythonPath    string `json:"pythonPath"`
}

func preferenceFile() (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("DirectML runtime selection requires Windows")
	}
	root := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(root) || root == filepath.VolumeName(root)+string(filepath.Separator) {
		return "", errors.New("LOCALAPPDATA must be an absolute per-user directory")
	}
	return filepath.Join(root, "Hyperlooms", "directml-runtime.json"), nil
}

// ConfiguredPython returns an explicit environment override or the installed
// per-user selection. An empty result means no absolute runtime was selected.
func ConfiguredPython() (string, error) {
	if value, exists := os.LookupEnv("HYPERLOOMS_DIRECTML_PYTHON"); exists {
		value = strings.TrimSpace(value)
		if err := validatePythonPath(value); err != nil {
			return "", fmt.Errorf("HYPERLOOMS_DIRECTML_PYTHON: %w", err)
		}
		return value, nil
	}
	path, err := preferenceFile()
	if err != nil {
		return "", err
	}
	return readPythonSelection(path)
}

// SelectedPython preserves the CLI's PATH fallback for local diagnostics.
// Remote Windows execution still requires an explicitly configured path.
func SelectedPython() (string, error) {
	path, err := ConfiguredPython()
	if err != nil {
		return "", err
	}
	if path == "" {
		return "python.exe", nil
	}
	return path, nil
}

func SavePythonSelection(pythonPath string) error {
	if _, exists := os.LookupEnv("HYPERLOOMS_DIRECTML_PYTHON"); exists {
		return errors.New("Python is controlled by HYPERLOOMS_DIRECTML_PYTHON; change the environment override instead")
	}
	file, err := preferenceFile()
	if err != nil {
		return err
	}
	return savePythonSelection(file, pythonPath)
}

func validatePythonPath(path string) error {
	if path == "" || len(path) > 1024 || !filepath.IsAbs(path) ||
		!strings.EqualFold(filepath.Base(path), "python.exe") {
		return errors.New("select an absolute path to python.exe")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("selected python.exe is not a regular file")
	}
	return nil
}

func readPythonSelection(path string) (string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("open DirectML runtime preference: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxRuntimePreferenceBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxRuntimePreferenceBytes {
		return "", errors.New("DirectML runtime preference is unreadable or too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var selected runtimePreference
	if decoder.Decode(&selected) != nil || decoder.Decode(new(any)) != io.EOF ||
		selected.SchemaVersion != 1 {
		return "", errors.New("DirectML runtime preference is invalid")
	}
	if err := validatePythonPath(selected.PythonPath); err != nil {
		return "", fmt.Errorf("stored DirectML runtime: %w", err)
	}
	return selected.PythonPath, nil
}

func savePythonSelection(path, pythonPath string) error {
	if !filepath.IsAbs(path) {
		return errors.New("DirectML runtime preference requires an absolute target")
	}
	if err := validatePythonPath(pythonPath); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create DirectML runtime directory: %w", err)
	}
	data, err := json.Marshal(runtimePreference{SchemaVersion: 1, PythonPath: pythonPath})
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".directml-runtime-*")
	if err != nil {
		return fmt.Errorf("create DirectML runtime preference: %w", err)
	}
	defer os.Remove(temp.Name())
	if err := temp.Chmod(0600); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		return fmt.Errorf("save DirectML runtime preference: %w", err)
	}
	return nil
}
