package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadUsesStrictInstalledConnectionFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.json")
	t.Setenv("HYPERLOOMS_AGENT_CONFIG_FILE", path)
	content := `{"schemaVersion":1,"grpcAddress":"192.168.1.10:9090",` +
		`"nodeId":"cafe0000-0000-4000-8000-000000000001",` +
		`"serverCa":"` + filepath.ToSlash(filepath.Join(dir, "ca.pem")) + `",` +
		`"clientCert":"` + filepath.ToSlash(filepath.Join(dir, "client.pem")) + `",` +
		`"clientKey":"` + filepath.ToSlash(filepath.Join(dir, "client.key")) + `",` +
		`"stateDir":"` + filepath.ToSlash(filepath.Join(dir, "state")) + `"}`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil || cfg.GrpcAddress != "192.168.1.10:9090" ||
		cfg.NodeID != "cafe0000-0000-4000-8000-000000000001" || cfg.ExecutionEnabled {
		t.Fatalf("installed connection rejected or enabled execution: %+v err=%v", cfg, err)
	}
	t.Setenv("HYPERLOOMS_AGENT_GRPC_ADDRESS", "control.test:9090")
	cfg, err = Load()
	if err != nil || cfg.GrpcAddress != "control.test:9090" {
		t.Fatalf("explicit environment override rejected: %+v err=%v", cfg, err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(content, `"schemaVersion":1`,
		`"schemaVersion":1,"unexpected":true`, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("unknown config field accepted")
	}
}

func TestExplicitMissingOrOversizedConnectionFileFailsClosed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.json")
	t.Setenv("HYPERLOOMS_AGENT_CONFIG_FILE", path)
	if _, err := Load(); err == nil {
		t.Fatal("explicit missing connection file accepted")
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("x", maxConfigBytes+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("oversized connection file accepted")
	}
}

func TestSaveConnectionValidatesIdentityAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	nodeID := "cafe0000-0000-4000-8000-000000000001"
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	uri, err := url.Parse("urn:hyperlooms:provider:" + nodeID)
	if err != nil {
		t.Fatal(err)
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Hyperlooms test provider"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs: []*url.URL{uri},
	}, &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Hyperlooms test provider"},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs: []*url.URL{uri},
	}, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "client.pem")
	keyPath := filepath.Join(dir, "client.key")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER}), 0600); err != nil {
		t.Fatal(err)
	}
	expiresAt, err := ClientCertificateExpiry(certPath)
	if err != nil || expiresAt.Sub(time.Now().Add(time.Hour)) > time.Second ||
		expiresAt.Sub(time.Now().Add(time.Hour)) < -time.Second {
		t.Fatalf("public certificate expiry was not read: %v %v", expiresAt, err)
	}
	if _, err := ClientCertificateExpiry(filepath.Join(dir, "missing.pem")); err == nil {
		t.Fatal("missing certificate yielded an expiry")
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	profile := ConnectionFile{SchemaVersion: 1, GrpcAddress: "192.168.1.10:9090",
		NodeID: nodeID, ServerCA: certPath, ClientCert: certPath, ClientKey: keyPath,
		StateDir: filepath.Join(dir, "state")}
	path := filepath.Join(dir, "installed", "agent.json")
	t.Setenv("HYPERLOOMS_AGENT_CONFIG_FILE", path)
	encoded, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallConnectionProfile(encoded); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}
	if err := EnsureConnectionProfile(encoded); err != nil {
		t.Fatalf("identical setup retry rejected: %v", err)
	}
	if err := SaveConnection(path, profile); err == nil {
		t.Fatal("existing profile overwritten")
	}
	loaded, err := Load()
	if err != nil || loaded.NodeID != nodeID || loaded.ExecutionEnabled {
		t.Fatalf("saved profile not readable or enabled execution: %+v err=%v", loaded, err)
	}
	profile.NodeID = "cafe0000-0000-4000-8000-000000000002"
	changed, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureConnectionProfile(changed); err == nil {
		t.Fatal("existing profile was replaced during setup")
	}
	if err := SaveConnection(filepath.Join(dir, "wrong.json"), profile); err == nil {
		t.Fatal("certificate with wrong node URI accepted")
	}
}
