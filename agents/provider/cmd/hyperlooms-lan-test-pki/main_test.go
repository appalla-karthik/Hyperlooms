package main

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/enrollment"
)

const testNodeID = "cafe0000-0000-4000-8000-000000000001"

func testRequest(t *testing.T) enrollment.Request {
	t.Helper()
	request, err := enrollment.EnsureRequest(filepath.Join(t.TempDir(), "identity"), testNodeID)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func parseCertificate(t *testing.T, data []byte) *x509.Certificate {
	t.Helper()
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 {
		t.Fatal("invalid certificate PEM")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}

func TestLanBundleVerifiesForExpectedIpAndDeviceOnly(t *testing.T) {
	request := testRequest(t)
	generated, err := generate("192.168.1.10", testNodeID, []byte(request.CSRPEM), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ca := parseCertificate(t, generated.caCert)
	server := parseCertificate(t, generated.serverCert)
	client := parseCertificate(t, generated.clientCert)
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	if !ca.IsCA || ca.NotAfter.Sub(ca.NotBefore) > 25*time.Hour {
		t.Fatal("test root is not short-lived CA")
	}
	if _, err := server.Verify(x509.VerifyOptions{Roots: roots, DNSName: "192.168.1.10",
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err != nil {
		t.Fatalf("server certificate not valid for selected LAN IP: %v", err)
	}
	if _, err := server.Verify(x509.VerifyOptions{Roots: roots, DNSName: "192.168.1.11",
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err == nil {
		t.Fatal("server certificate accepted wrong LAN IP")
	}
	if _, err := client.Verify(x509.VerifyOptions{Roots: roots,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		t.Fatalf("client certificate not trusted for client auth: %v", err)
	}
	if len(client.URIs) != 1 || client.URIs[0].String() != "urn:hyperlooms:provider:"+testNodeID ||
		len(client.IPAddresses) != 0 || len(client.DNSNames) != 0 ||
		!client.PublicKey.(*ecdsa.PublicKey).Equal(mustCSR(t, []byte(request.CSRPEM)).PublicKey) {
		t.Fatal("issued client certificate has wrong device identity or key")
	}
	if _, err := client.Verify(x509.VerifyOptions{Roots: roots,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err == nil {
		t.Fatal("client certificate accepted as server authentication")
	}
	if len(generated.caKey) == 0 || len(generated.serverKey) == 0 ||
		len(server.IPAddresses) != 1 || !server.IPAddresses[0].Equal(net.ParseIP("192.168.1.10")) {
		t.Fatal("server key or IP SAN missing")
	}
}

func mustCSR(t *testing.T, data []byte) *x509.CertificateRequest {
	t.Helper()
	block, _ := pem.Decode(data)
	parsed, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestLanBundleRejectsWrongIdentityAndPublicAddress(t *testing.T) {
	request := testRequest(t)
	for _, input := range []struct {
		ip, node string
		csr      []byte
	}{
		{"8.8.8.8", testNodeID, []byte(request.CSRPEM)},
		{"192.168.1.10", "cafe0000-0000-4000-8000-000000000002", []byte(request.CSRPEM)},
		{"192.168.1.10", testNodeID, []byte("not a CSR")},
		{"192.168.1.10", testNodeID, append([]byte(request.CSRPEM), []byte("extra")...)},
	} {
		if _, err := generate(input.ip, input.node, input.csr, time.Now()); err == nil {
			t.Fatalf("accepted invalid LAN issuance: %+v", input)
		}
	}
}

func TestIssueCreatesFreshPrivateBundleOutsideGit(t *testing.T) {
	request := testRequest(t)
	root := t.TempDir()
	directory := filepath.Join(root, "Hyperlooms", "lan-test-pki", "pki")
	if err := issue(directory, "192.168.1.10", testNodeID, request.CSRPath); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ca.key", "ca.pem", "server.key", "server.pem", "client.pem", "provider-activation.json"} {
		info, err := os.Stat(filepath.Join(directory, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			t.Fatalf("missing issued file %s: %v", name, err)
		}
	}
	activationFile, err := os.ReadFile(filepath.Join(directory, "provider-activation.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(activationFile), "PRIVATE KEY") || strings.Contains(string(activationFile), "ca.key") ||
		strings.Contains(string(activationFile), "server.key") {
		t.Fatal("provider activation file contains operator or device private-key material")
	}
	var activation struct {
		SchemaVersion int `json:"schemaVersion"`
		enrollment.Activation
	}
	if err := json.Unmarshal(activationFile, &activation); err != nil {
		t.Fatal(err)
	}
	if activation.SchemaVersion != 1 || activation.NodeID != testNodeID ||
		activation.GrpcAddress != "192.168.1.10:9090" ||
		activation.ClientCertPEM != string(mustRead(t, filepath.Join(directory, "client.pem"))) ||
		activation.ServerCAPEM != string(mustRead(t, filepath.Join(directory, "ca.pem"))) {
		t.Fatal("provider activation file does not match issued public certificates")
	}
	t.Setenv("HYPERLOOMS_AGENT_CONFIG_FILE", filepath.Join(t.TempDir(), "agent.json"))
	identityRoot := filepath.Dir(filepath.Dir(request.KeyPath))
	profile, err := enrollment.ImportSigned(identityRoot, activation.Activation)
	if err != nil || profile.NodeID != testNodeID || profile.GrpcAddress != "192.168.1.10:9090" {
		t.Fatalf("issued public activation file was not accepted by the device: %+v %v", profile, err)
	}
	if _, err := os.Stat(filepath.Join(directory, "client.key")); !os.IsNotExist(err) {
		t.Fatal("operator bundle unexpectedly contains provider private key")
	}
	if err := issue(directory, "192.168.1.10", testNodeID, request.CSRPath); err == nil {
		t.Fatal("test CA was overwritten")
	}
	gitRoot := filepath.Join(root, "source")
	if err := os.MkdirAll(filepath.Join(gitRoot, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := issue(filepath.Join(gitRoot, "secrets"), "192.168.1.10", testNodeID,
		request.CSRPath); err == nil || !strings.Contains(err.Error(), "Git") {
		t.Fatalf("allowed CA key inside Git tree: %v", err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(gitRoot, alias); err == nil {
		if err := issue(filepath.Join(alias, "nested", "secrets"), "192.168.1.10", testNodeID,
			request.CSRPath); err == nil || !strings.Contains(err.Error(), "Git") {
			t.Fatalf("allowed CA key through Git symlink: %v", err)
		}
		if _, err := os.Stat(filepath.Join(gitRoot, "nested")); !os.IsNotExist(err) {
			t.Fatal("created directories through Git symlink")
		}
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
