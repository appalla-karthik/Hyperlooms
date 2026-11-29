package enrollment

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
)

var nodeIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Request contains only a public CSR and local paths. Private-key bytes are
// never returned to the setup console or to the control plane.
type Request struct {
	NodeID  string `json:"nodeId"`
	CSRPEM  string `json:"csrPem"`
	CSRPath string `json:"-"`
	KeyPath string `json:"-"`
}

func DefaultRoot() (string, error) {
	if runtime.GOOS == "windows" {
		appData := os.Getenv("LOCALAPPDATA")
		if appData == "" || !filepath.IsAbs(appData) {
			return "", fmt.Errorf("LOCALAPPDATA is required for local device identity")
		}
		return filepath.Join(appData, "Hyperlooms", "identity"), nil
	}
	userConfig, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(userConfig) {
		return "", fmt.Errorf("user config directory is required for local device identity")
	}
	return filepath.Join(userConfig, "hyperlooms", "identity"), nil
}

// EnsureRequest creates one P-256 key and CSR for the operator-assigned node.
// An existing complete request is returned after revalidation; a partial or
// mismatched identity fails closed instead of silently replacing a key.
func EnsureRequest(root, nodeID string) (Request, error) {
	if !nodeIDPattern.MatchString(nodeID) || !filepath.IsAbs(root) ||
		filepath.Dir(filepath.Clean(root)) == filepath.Clean(root) {
		return Request{}, fmt.Errorf("valid node ID and absolute identity directory are required")
	}
	directory := filepath.Join(root, nodeID)
	keyPath := filepath.Join(directory, "client.key")
	csrPath := filepath.Join(directory, "request.csr")
	keyExists, err := exists(keyPath)
	if err != nil {
		return Request{}, err
	}
	csrExists, err := exists(csrPath)
	if err != nil {
		return Request{}, err
	}
	if keyExists != csrExists {
		return Request{}, fmt.Errorf("device identity is incomplete; operator recovery is required")
	}
	if keyExists {
		return readRequest(nodeID, keyPath, csrPath)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Request{}, fmt.Errorf("generate device key: %w", err)
	}
	uri, err := url.Parse("urn:hyperlooms:provider:" + nodeID)
	if err != nil {
		return Request{}, fmt.Errorf("create provider identity URI: %w", err)
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader,
		&x509.CertificateRequest{Subject: pkix.Name{CommonName: "Hyperlooms provider " + nodeID},
			URIs: []*url.URL{uri}}, key)
	if err != nil {
		return Request{}, fmt.Errorf("create device request: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return Request{}, fmt.Errorf("encode device key: %w", err)
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return Request{}, fmt.Errorf("create device identity directory: %w", err)
	}
	if err := writeNew(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})); err != nil {
		return Request{}, err
	}
	csrPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER})
	if err := writeNew(csrPath, csrPEM); err != nil {
		_ = os.Remove(keyPath) // Only the key created by this call is removed.
		return Request{}, err
	}
	return Request{NodeID: nodeID, CSRPEM: string(csrPEM), CSRPath: csrPath, KeyPath: keyPath}, nil
}

func readRequest(nodeID, keyPath, csrPath string) (Request, error) {
	keyPEM, err := readBounded(keyPath)
	if err != nil {
		return Request{}, fmt.Errorf("read device key: %w", err)
	}
	keyBlock, rest := pem.Decode(keyPEM)
	if keyBlock == nil || keyBlock.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return Request{}, fmt.Errorf("stored device key is invalid")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return Request{}, fmt.Errorf("parse stored device key: %w", err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return Request{}, fmt.Errorf("stored device key is not P-256")
	}
	csrPEM, err := readBounded(csrPath)
	if err != nil {
		return Request{}, fmt.Errorf("read device request: %w", err)
	}
	csrBlock, rest := pem.Decode(csrPEM)
	if csrBlock == nil || csrBlock.Type != "CERTIFICATE REQUEST" || len(bytes.TrimSpace(rest)) != 0 {
		return Request{}, fmt.Errorf("stored device request is invalid")
	}
	csr, err := x509.ParseCertificateRequest(csrBlock.Bytes)
	if err != nil || csr.CheckSignature() != nil || len(csr.URIs) != 1 ||
		csr.URIs[0].String() != "urn:hyperlooms:provider:"+nodeID {
		return Request{}, fmt.Errorf("stored device request identity or signature is invalid")
	}
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil || !bytes.Equal(publicDER, csr.RawSubjectPublicKeyInfo) {
		return Request{}, fmt.Errorf("stored device request does not match private key")
	}
	return Request{NodeID: nodeID, CSRPEM: string(csrPEM), CSRPath: csrPath, KeyPath: keyPath}, nil
}

func exists(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 16*1024 {
			return false, fmt.Errorf("device identity file is not a bounded regular file")
		}
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, fmt.Errorf("inspect device identity: %w", err)
}

func readBounded(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 16*1024+1))
	if err != nil || len(data) > 16*1024 {
		return nil, fmt.Errorf("device identity file is unreadable or too large")
	}
	return data, nil
}

func writeNew(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create device identity file: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write device identity file: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("sync device identity file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close device identity file: %w", err)
	}
	return nil
}
