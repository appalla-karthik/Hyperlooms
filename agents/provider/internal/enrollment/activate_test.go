package enrollment

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
)

func TestImportSignedKeepsDeviceKeyAndConnectionImmutable(t *testing.T) {
	root := filepath.Join(t.TempDir(), "identity")
	profilePath := filepath.Join(t.TempDir(), "agent.json")
	t.Setenv("HYPERLOOMS_AGENT_CONFIG_FILE", profilePath)
	request, err := EnsureRequest(root, testNodeID)
	if err != nil {
		t.Fatal(err)
	}
	certPEM, caPEM := signedFixture(t, request)
	input := Activation{NodeID: testNodeID, GrpcAddress: "192.168.1.10:9090",
		ClientCertPEM: certPEM, ServerCAPEM: caPEM}
	profile, err := ImportSigned(root, input)
	if err != nil || profile.ClientKey != request.KeyPath {
		t.Fatalf("valid signed material rejected: %+v %v", profile, err)
	}
	if _, err := os.Stat(profilePath); err != nil {
		t.Fatalf("connection profile was not created: %v", err)
	}
	if _, err := ImportSigned(root, input); err != nil {
		t.Fatalf("identical activation retry rejected: %v", err)
	}
	input.GrpcAddress = "192.168.1.11:9090"
	if _, err := ImportSigned(root, input); err == nil {
		t.Fatal("activation replaced existing control plane address")
	}
	loaded, err := config.Load()
	if err != nil || loaded.GrpcAddress != "192.168.1.10:9090" || loaded.ExecutionEnabled {
		t.Fatalf("profile changed or enabled work: %+v %v", loaded, err)
	}
}

func TestImportSignedRejectsWrongIdentityAndInvalidTrust(t *testing.T) {
	root := filepath.Join(t.TempDir(), "identity")
	t.Setenv("HYPERLOOMS_AGENT_CONFIG_FILE", filepath.Join(t.TempDir(), "agent.json"))
	if _, err := ImportSigned(root, Activation{NodeID: testNodeID,
		GrpcAddress: "192.168.1.10:9090"}); err == nil {
		t.Fatal("certificate import created an identity instead of requiring a device request")
	}
	if _, err := os.Stat(filepath.Join(root, testNodeID, "client.key")); !os.IsNotExist(err) {
		t.Fatalf("failed import created a private key: %v", err)
	}
	request, err := EnsureRequest(root, testNodeID)
	if err != nil {
		t.Fatal(err)
	}
	certPEM, caPEM := signedFixture(t, request)
	input := Activation{NodeID: testNodeID, GrpcAddress: "192.168.1.10:9090",
		ClientCertPEM: certPEM, ServerCAPEM: caPEM}
	input.ServerCAPEM = certPEM
	if _, err := ImportSigned(root, input); err == nil {
		t.Fatal("client leaf accepted as server trust CA")
	}
	input.ServerCAPEM = caPEM
	input.ClientCertPEM = certPEM + "-----BEGIN PRIVATE KEY-----\nplaceholder\n-----END PRIVATE KEY-----\n"
	if _, err := ImportSigned(root, input); err == nil {
		t.Fatal("activation accepted bundled private-key material")
	}
	input.ClientCertPEM = caPEM
	if _, err := ImportSigned(root, input); err == nil {
		t.Fatal("CA accepted as provider certificate")
	}
	input.ClientCertPEM = certPEM
	input.GrpcAddress = "https://192.168.1.10:9090"
	if _, err := ImportSigned(root, input); err == nil {
		t.Fatal("URL accepted as gRPC host:port")
	}
}

func signedFixture(t *testing.T, request Request) (string, string) {
	t.Helper()
	keyData, err := os.ReadFile(request.KeyPath)
	if err != nil {
		t.Fatal(err)
	}
	keyBlock, _ := pem.Decode(keyData)
	parsed, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	clientKey := parsed.(*ecdsa.PrivateKey)
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test root"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	uri, err := url.Parse("urn:hyperlooms:provider:" + request.NodeID)
	if err != nil {
		t.Fatal(err)
	}
	clientTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "Test provider"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs:        []*url.URL{uri},
	}
	clientDER, err := x509.CreateCertificate(rand.Reader, clientTemplate, caTemplate,
		&clientKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: clientDER})),
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}))
}
