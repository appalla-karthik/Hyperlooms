package enrollment

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
)

// Activation contains public certificates and a LAN address, never a private
// key. The certificate must match a key generated on this provider machine.
type Activation struct {
	NodeID        string `json:"nodeId"`
	GrpcAddress   string `json:"grpcAddress"`
	ClientCertPEM string `json:"clientCertPem"`
	ServerCAPEM   string `json:"serverCaPem"`
}

// ImportSigned stores public trust material and a single immutable connection
// profile. It does not approve a GPU or enable execution.
func ImportSigned(root string, input Activation) (config.ConnectionFile, error) {
	if !nodeIDPattern.MatchString(input.NodeID) || !filepath.IsAbs(root) ||
		filepath.Dir(filepath.Clean(root)) == filepath.Clean(root) {
		return config.ConnectionFile{}, fmt.Errorf("valid node ID and identity directory are required")
	}
	directory := filepath.Join(root, input.NodeID)
	request, err := readRequest(input.NodeID, filepath.Join(directory, "client.key"),
		filepath.Join(directory, "request.csr"))
	if err != nil {
		return config.ConnectionFile{}, fmt.Errorf("device request must be created on this PC first: %w", err)
	}
	host, portText, err := net.SplitHostPort(input.GrpcAddress)
	if err != nil || host == "" || strings.ContainsAny(host, " /\\") {
		return config.ConnectionFile{}, fmt.Errorf("control plane must be a host:port address")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return config.ConnectionFile{}, fmt.Errorf("control plane port is invalid")
	}
	if len(input.ClientCertPEM) == 0 || len(input.ClientCertPEM) > 16*1024 ||
		len(input.ServerCAPEM) == 0 || len(input.ServerCAPEM) > 16*1024 {
		return config.ConnectionFile{}, fmt.Errorf("certificate input is empty or too large")
	}
	if strings.Contains(strings.ToUpper(input.ClientCertPEM), "PRIVATE KEY") ||
		strings.Contains(strings.ToUpper(input.ServerCAPEM), "PRIVATE KEY") {
		return config.ConnectionFile{}, fmt.Errorf("activation must contain public certificates only")
	}
	keyPEM, err := readBounded(request.KeyPath)
	if err != nil {
		return config.ConnectionFile{}, fmt.Errorf("read local device key: %w", err)
	}
	pair, err := tls.X509KeyPair([]byte(input.ClientCertPEM), keyPEM)
	if err != nil || len(pair.Certificate) == 0 {
		return config.ConnectionFile{}, fmt.Errorf("signed certificate does not match this device key")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) ||
		leaf.KeyUsage&x509.KeyUsageDigitalSignature == 0 || len(leaf.URIs) != 1 ||
		leaf.URIs[0].String() != "urn:hyperlooms:provider:"+input.NodeID {
		return config.ConnectionFile{}, fmt.Errorf("signed certificate has invalid device identity or validity")
	}
	clientAuth := false
	for _, usage := range leaf.ExtKeyUsage {
		clientAuth = clientAuth || usage == x509.ExtKeyUsageClientAuth
	}
	if !clientAuth {
		return config.ConnectionFile{}, fmt.Errorf("signed certificate is not for client authentication")
	}
	caBlock, rest := pem.Decode([]byte(input.ServerCAPEM))
	if caBlock == nil || caBlock.Type != "CERTIFICATE" || len(bytes.TrimSpace(rest)) != 0 {
		return config.ConnectionFile{}, fmt.Errorf("server trust root is not one PEM certificate")
	}
	ca, err := x509.ParseCertificate(caBlock.Bytes)
	if err != nil || !ca.IsCA || ca.KeyUsage&x509.KeyUsageCertSign == 0 ||
		time.Now().Before(ca.NotBefore) || !time.Now().Before(ca.NotAfter) {
		return config.ConnectionFile{}, fmt.Errorf("server trust root is not a valid CA certificate")
	}
	certPath := filepath.Join(directory, "client.pem")
	caPath := filepath.Join(directory, "server-ca.pem")
	if err := ensurePublicFile(certPath, []byte(input.ClientCertPEM)); err != nil {
		return config.ConnectionFile{}, err
	}
	if err := ensurePublicFile(caPath, []byte(input.ServerCAPEM)); err != nil {
		return config.ConnectionFile{}, err
	}
	profile := config.ConnectionFile{SchemaVersion: 1, GrpcAddress: input.GrpcAddress,
		NodeID: input.NodeID, ServerCA: caPath, ClientCert: certPath,
		ClientKey: request.KeyPath, StateDir: filepath.Join(directory, "state")}
	encoded, err := json.Marshal(profile)
	if err != nil {
		return config.ConnectionFile{}, err
	}
	if err := config.EnsureConnectionProfile(encoded); err != nil {
		return config.ConnectionFile{}, err
	}
	return profile, nil
}

func ensurePublicFile(path string, data []byte) error {
	if err := writeNew(path, data); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrExist) {
		return err
	}
	existing, err := readBounded(path)
	if err != nil || !bytes.Equal(existing, data) {
		return fmt.Errorf("existing certificate material differs; setup cannot replace it")
	}
	return nil
}
