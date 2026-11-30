package main

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/enrollment"
)

func TestPersistentLanIssuerSignsSeparateProvidersWithoutServerRotation(t *testing.T) {
	now := time.Now()
	issuerDirectory := filepath.Join(t.TempDir(), "lan-issuer")
	if err := bootstrapIssuer(issuerDirectory, "192.168.1.10", now); err != nil {
		t.Fatal(err)
	}
	serverBefore := mustRead(t, filepath.Join(issuerDirectory, "server.pem"))
	ca := parseCertificate(t, mustRead(t, filepath.Join(issuerDirectory, "ca.pem")))
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	for _, nodeID := range []string{testNodeID, "cafe0000-0000-4000-8000-000000000002"} {
		request, err := enrollment.EnsureRequest(filepath.Join(t.TempDir(), "identity"), nodeID)
		if err != nil {
			t.Fatal(err)
		}
		if err := signClientInIssuer(issuerDirectory, nodeID, request.CSRPath, now); err != nil {
			t.Fatal(err)
		}
		output := filepath.Join(issuerDirectory, "providers", nodeID)
		client := parseCertificate(t, mustRead(t, filepath.Join(output, "client.pem")))
		if _, err := client.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: now,
			KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
			t.Fatalf("client certificate is untrusted: %v", err)
		}
		if len(client.URIs) != 1 || client.URIs[0].String() != "urn:hyperlooms:provider:"+nodeID ||
			!client.PublicKey.(*ecdsa.PublicKey).Equal(mustCSR(t, []byte(request.CSRPEM)).PublicKey) {
			t.Fatal("client certificate does not match the requested device identity")
		}
		var activation struct {
			SchemaVersion int `json:"schemaVersion"`
			enrollment.Activation
		}
		data := mustRead(t, filepath.Join(output, "provider-activation.json"))
		if json.Unmarshal(data, &activation) != nil || activation.SchemaVersion != 1 ||
			activation.NodeID != nodeID || activation.GrpcAddress != "192.168.1.10:9090" ||
			activation.ServerCAPEM != string(mustRead(t, filepath.Join(issuerDirectory, "ca.pem"))) ||
			strings.Contains(string(data), "PRIVATE KEY") {
			t.Fatal("provider activation leaked secrets or mismatched the stable server")
		}
		if _, err := os.Stat(filepath.Join(output, "client.key")); !os.IsNotExist(err) {
			t.Fatal("provider private key was created on the operator PC")
		}
		if err := signClientInIssuer(issuerDirectory, nodeID, request.CSRPath, now); err == nil {
			t.Fatal("existing provider certificate directory was overwritten")
		}
	}
	if after := mustRead(t, filepath.Join(issuerDirectory, "server.pem")); string(after) != string(serverBefore) {
		t.Fatal("provider issuance rotated the running server certificate")
	}
}

func TestPersistentLanIssuerRejectsWrongCSRAndExpiredIssuer(t *testing.T) {
	now := time.Now()
	issuerDirectory := filepath.Join(t.TempDir(), "lan-issuer")
	if err := bootstrapIssuer(issuerDirectory, "192.168.1.10", now); err != nil {
		t.Fatal(err)
	}
	request := testRequest(t)
	otherNode := "cafe0000-0000-4000-8000-000000000002"
	if err := signClientInIssuer(issuerDirectory, otherNode, request.CSRPath, now); err == nil {
		t.Fatal("CSR for another node was accepted")
	}
	if _, err := os.Stat(filepath.Join(issuerDirectory, "providers", otherNode)); !os.IsNotExist(err) {
		t.Fatal("invalid CSR created a provider certificate directory")
	}
	if err := signClientInIssuer(issuerDirectory, testNodeID, request.CSRPath, now.Add(25*time.Hour)); err == nil {
		t.Fatal("expired LAN issuer signed another client")
	}
	if err := bootstrapIssuer(filepath.Join(t.TempDir(), "invalid"), "8.8.8.8", now); err == nil {
		t.Fatal("public server IP was accepted for private LAN issuer")
	}
}

func TestVerifyLanIssuerChecksPrivateServerIPAndExpiry(t *testing.T) {
	now := time.Now()
	issuerDirectory := filepath.Join(t.TempDir(), "lan-issuer")
	if err := bootstrapIssuer(issuerDirectory, "192.168.1.10", now); err != nil {
		t.Fatal(err)
	}
	if err := verifyLanIssuer(issuerDirectory, "192.168.1.10", now); err != nil {
		t.Fatalf("valid issuer was rejected: %v", err)
	}
	if err := verifyLanIssuer(issuerDirectory, "192.168.1.11", now); err == nil {
		t.Fatal("issuer for another private IP was accepted")
	}
	if err := verifyLanIssuer(issuerDirectory, "192.168.1.10", now.Add(13*time.Hour)); err == nil {
		t.Fatal("expired server certificate was accepted")
	}
}

func TestPersistentLanIssuerRejectsMismatchedCAKey(t *testing.T) {
	now := time.Now()
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	if err := bootstrapIssuer(first, "192.168.1.10", now); err != nil {
		t.Fatal(err)
	}
	if err := bootstrapIssuer(second, "192.168.1.10", now); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(first, "ca.key"), mustRead(t, filepath.Join(second, "ca.key")), 0600); err != nil {
		t.Fatal(err)
	}
	request := testRequest(t)
	if err := signClientInIssuer(first, testNodeID, request.CSRPath, now); err == nil {
		t.Fatal("mismatched CA key was accepted")
	}
	if _, err := os.Stat(filepath.Join(first, "providers", testNodeID)); !os.IsNotExist(err) {
		t.Fatal("invalid issuer produced a client certificate")
	}
}
