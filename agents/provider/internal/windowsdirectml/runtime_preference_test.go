package windowsdirectml

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPythonSelectionIsBoundedAndReplaceable(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first", "python.exe")
	second := filepath.Join(root, "second", "python.exe")
	for _, path := range []string{first, second} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test executable"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	preference := filepath.Join(root, "settings", "directml-runtime.json")
	for _, path := range []string{"", "relative/python.exe", filepath.Join(root, "missing", "python.exe"),
		filepath.Join(root, "first", "other.exe")} {
		if err := savePythonSelection(preference, path); err == nil {
			t.Fatalf("accepted invalid runtime %q", path)
		}
	}
	if err := savePythonSelection(preference, first); err != nil {
		t.Fatal(err)
	}
	if got, err := readPythonSelection(preference); err != nil || got != first {
		t.Fatalf("stored runtime mismatch: %q, %v", got, err)
	}
	if err := savePythonSelection(preference, second); err != nil {
		t.Fatal(err)
	}
	if got, err := readPythonSelection(preference); err != nil || got != second {
		t.Fatalf("updated runtime mismatch: %q, %v", got, err)
	}
	if entries, err := os.ReadDir(filepath.Dir(preference)); err != nil || len(entries) != 1 {
		t.Fatalf("temporary runtime file leaked: %v, %v", entries, err)
	}
}

func TestCorruptPythonSelectionFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "directml-runtime.json")
	for _, content := range []string{"", "{}", `{"schemaVersion":2,"pythonPath":"ignored"}`,
		`{"schemaVersion":1,"pythonPath":"relative/python.exe"}`,
		`{"schemaVersion":1,"pythonPath":"ignored","extra":true}`,
		strings.Repeat("x", maxRuntimePreferenceBytes+1)} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readPythonSelection(path); err == nil {
			t.Fatalf("accepted corrupt runtime preference %q", content[:min(len(content), 40)])
		}
	}
}

func TestWindowsSelectionUsesPerUserFileAndEnvOverride(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows per-user runtime preference")
	}
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)
	prior, existed := os.LookupEnv("HYPERLOOMS_DIRECTML_PYTHON")
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv("HYPERLOOMS_DIRECTML_PYTHON", prior)
		} else {
			_ = os.Unsetenv("HYPERLOOMS_DIRECTML_PYTHON")
		}
	})
	if err := os.Unsetenv("HYPERLOOMS_DIRECTML_PYTHON"); err != nil {
		t.Fatal(err)
	}
	python := filepath.Join(root, "venv", "python.exe")
	if err := os.MkdirAll(filepath.Dir(python), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(python, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SavePythonSelection(python); err != nil {
		t.Fatal(err)
	}
	if got, err := ConfiguredPython(); err != nil || got != python {
		t.Fatalf("per-user path not loaded: %q, %v", got, err)
	}
	t.Setenv("HYPERLOOMS_DIRECTML_PYTHON", python)
	if err := SavePythonSelection(python); err == nil {
		t.Fatal("UI overwrote explicit runtime environment setting")
	}
}
