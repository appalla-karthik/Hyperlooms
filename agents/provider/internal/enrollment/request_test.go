package enrollment

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testNodeID = "cafe0000-0000-4000-8000-000000000001"

func TestEnsureRequestGeneratesLocalKeyAndIdempotentPublicCSR(t *testing.T) {
	root := filepath.Join(t.TempDir(), "identity")
	first, err := EnsureRequest(root, testNodeID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(first.CSRPEM, "PRIVATE KEY") {
		t.Fatal("private key was returned")
	}
	block, _ := pem.Decode([]byte(first.CSRPEM))
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || csr.CheckSignature() != nil || len(csr.URIs) != 1 ||
		csr.URIs[0].String() != "urn:hyperlooms:provider:"+testNodeID {
		t.Fatalf("invalid device request: %v", err)
	}
	second, err := EnsureRequest(root, testNodeID)
	if err != nil || second.CSRPEM != first.CSRPEM || second.KeyPath != first.KeyPath {
		t.Fatalf("identity was not preserved: %+v, %v", second, err)
	}
	info, err := os.Stat(first.KeyPath)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatalf("device key is not owner-only: %v, %v", info, err)
	}
}

func TestEnsureRequestRejectsPartialAndMismatchedIdentity(t *testing.T) {
	root := filepath.Join(t.TempDir(), "identity")
	if _, err := EnsureRequest(root, "../other"); err == nil {
		t.Fatal("invalid node ID accepted")
	}
	created, err := EnsureRequest(root, testNodeID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(created.CSRPath); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureRequest(root, testNodeID); err == nil {
		t.Fatal("partial identity silently replaced")
	}
	if err := os.WriteFile(created.CSRPath, []byte("not a CSR"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureRequest(root, testNodeID); err == nil {
		t.Fatal("corrupt request accepted")
	}
	if err := os.WriteFile(created.CSRPath, []byte(strings.Repeat("x", 16*1024+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureRequest(root, testNodeID); err == nil {
		t.Fatal("oversized request accepted")
	}
}
