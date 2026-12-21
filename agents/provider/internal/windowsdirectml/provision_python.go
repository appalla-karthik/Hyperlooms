package windowsdirectml

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Astral python-build-standalone, install_only_stripped, Windows x86-64.
// Review the release checksum and rerun the clean Windows install test on updates.
const (
	pythonURL    = "https://github.com/astral-sh/python-build-standalone/releases/download/20261215/cpython-3.11.18%2B20261215-x86_64-pc-windows-msvc-install_only_stripped.tar.gz"
	pythonSHA256 = "6d08094757f2f7a0dc7bd6f64bdbd4cab2210c4ba203344cd496b1d506c0379e"
	pythonBytes  = 25522169
)

func installPython(ctx context.Context, dir string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pythonURL, nil)
	if err != nil {
		return err
	}
	client := http.Client{CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if len(via) > 4 || next.URL.Scheme != "https" {
			return errors.New("unexpected Python download redirect")
		}
		return nil
	}}
	response, err := client.Do(req)
	if err != nil {
		// Redirect URLs may include temporary credentials.
		return errors.New("Python download failed. Check access to GitHub releases and retry")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Python download failed (HTTP %d)", response.StatusCode)
	}
	archive, err := os.CreateTemp(dir, "python-*.tar.gz")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	if err := copyVerifiedPython(archive, response.Body); err != nil {
		return err
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return extractPython(ctx, archive, dir)
}

func copyVerifiedPython(dst io.Writer, src io.Reader) error {
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, hash), io.LimitReader(src, pythonBytes+1))
	if err != nil || n != pythonBytes || hex.EncodeToString(hash.Sum(nil)) != pythonSHA256 {
		return errors.New("Python download incomplete or checksum mismatch. Retry setup")
	}
	return nil
}

// Extract only regular files from the pinned distribution into a fresh staging
// directory. Never follow archive links or overwrite existing files.
func extractPython(ctx context.Context, src io.Reader, dir string) error {
	z, err := gzip.NewReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	reader := tar.NewReader(io.LimitReader(z, 128<<20))
	for count := 0; count < 6000; count++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		header, err := reader.Next()
		if err == io.EOF {
			return validatePythonPath(filepath.Join(dir, "python", "python.exe"))
		}
		if err != nil {
			return err
		}
		name, err := filepath.Localize(header.Name)
		if err != nil || header.Typeflag != tar.TypeReg || !strings.HasPrefix(header.Name, "python/") ||
			strings.ContainsAny(header.Name, ":\\") || !filepath.IsLocal(name) {
			return errors.New("unexpected Python archive entry")
		}
		target := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if err != nil {
			return err
		}
		_, writeErr := io.Copy(file, reader)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return err
		}
	}
	return errors.New("Python archive exceeds the file count limit")
}
