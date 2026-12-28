package config

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const maxConfigBytes = 16 * 1024

// ConnectionFile holds paths to credentials, never private-key bytes or CA keys.
// The installer may create this file after trusted enrollment is complete.
type ConnectionFile struct {
	SchemaVersion int    `json:"schemaVersion"`
	GrpcAddress   string `json:"grpcAddress"`
	NodeID        string `json:"nodeId"`
	ServerCA      string `json:"serverCa"`
	ClientCert    string `json:"clientCert"`
	ClientKey     string `json:"clientKey"`
	StateDir      string `json:"stateDir"`
}

func defaultConfigFile() string {
	if explicit, ok := os.LookupEnv("HYPERLOOMS_AGENT_CONFIG_FILE"); ok {
		return explicit
	}
	if runtime.GOOS == "windows" {
		if root := os.Getenv("LOCALAPPDATA"); root != "" {
			return filepath.Join(root, "Hyperlooms", "agent.json")
		}
	} else if root, err := os.UserConfigDir(); err == nil && filepath.IsAbs(root) {
		return filepath.Join(root, "hyperlooms", "agent.json")
	}
	return ""
}

func readConnectionFile() (ConnectionFile, error) {
	path := defaultConfigFile()
	if path == "" {
		return ConnectionFile{}, nil
	}
	if !filepath.IsAbs(path) {
		return ConnectionFile{}, fmt.Errorf("agent config file path must be absolute")
	}
	file, err := os.Open(path)
	if os.IsNotExist(err) && os.Getenv("HYPERLOOMS_AGENT_CONFIG_FILE") == "" {
		return ConnectionFile{}, nil
	}
	if err != nil {
		return ConnectionFile{}, fmt.Errorf("open agent config file: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil || len(data) > maxConfigBytes {
		return ConnectionFile{}, fmt.Errorf("agent config file is unreadable or too large")
	}
	return decodeConnectionFile(data)
}

// ClientCertificateExpiry reads only the public leaf for local status display.
// It does not trust or activate the certificate; the mTLS session does that.
func ClientCertificateExpiry(path string) (time.Time, error) {
	if path == "" || !filepath.IsAbs(path) {
		return time.Time{}, fmt.Errorf("client certificate path must be absolute")
	}
	file, err := os.Open(path)
	if err != nil {
		return time.Time{}, fmt.Errorf("open client certificate: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	if err != nil || len(data) > maxConfigBytes {
		return time.Time{}, fmt.Errorf("client certificate is unreadable or too large")
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return time.Time{}, fmt.Errorf("client certificate has no PEM leaf")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse client certificate leaf: %w", err)
	}
	return leaf.NotAfter.UTC(), nil
}

func decodeConnectionFile(data []byte) (ConnectionFile, error) {
	if len(data) == 0 || len(data) > maxConfigBytes {
		return ConnectionFile{}, fmt.Errorf("agent config file is empty or too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var connection ConnectionFile
	if err := decoder.Decode(&connection); err != nil {
		return ConnectionFile{}, fmt.Errorf("decode agent config file: %w", err)
	}
	if decoder.Decode(new(any)) != io.EOF {
		return ConnectionFile{}, fmt.Errorf("agent config file has trailing data")
	}
	if connection.SchemaVersion == 2 && validHosted(connection) {
		return connection, nil
	}
	if connection.SchemaVersion != 1 || connection.GrpcAddress == "" ||
		!canonicalNodeID.MatchString(connection.NodeID) {
		return ConnectionFile{}, fmt.Errorf("agent config file has unsupported schema or incomplete identity")
	}
	for _, path := range []string{connection.ServerCA, connection.ClientCert,
		connection.ClientKey, connection.StateDir} {
		if path == "" || !filepath.IsAbs(path) {
			return ConnectionFile{}, fmt.Errorf("agent config file requires absolute credential and state paths")
		}
	}
	return connection, nil
}

// InstallConnectionProfile is a narrow handoff for a future setup wizard. It
// accepts a bounded profile on stdin, validates credentials, and creates it once.
func InstallConnectionProfile(data []byte) error {
	connection, err := decodeConnectionFile(data)
	if err != nil {
		return err
	}
	path := defaultConfigFile()
	if path == "" {
		return fmt.Errorf("no installed agent config path is available")
	}
	return SaveConnection(path, connection)
}

// EnsureConnectionProfile supports a retry after a lost setup response, but
// never changes an already-installed node identity or connection target.
func EnsureConnectionProfile(data []byte) error {
	connection, err := decodeConnectionFile(data)
	if err != nil {
		return err
	}
	path := defaultConfigFile()
	if path == "" {
		return fmt.Errorf("no installed agent config path is available")
	}
	if err := SaveConnection(path, connection); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		existing, readErr := readConnectionFile()
		if readErr != nil || existing != connection {
			return fmt.Errorf("an existing connection profile cannot be replaced during setup")
		}
	}
	return nil
}

// HostedProfile returns only the current per-user signing profile.
func HostedProfile(node string) (ConnectionFile, error) {
	profile, err := readConnectionFile()
	if err != nil || profile.SchemaVersion != 2 || profile.NodeID != node || !validHosted(profile) {
		return ConnectionFile{}, errors.New("hosted device identity unavailable")
	}
	return profile, nil
}

func validHosted(c ConnectionFile) bool {
	return canonicalNodeID.MatchString(c.NodeID) && c.GrpcAddress == "" && c.ServerCA == "" && c.ClientCert == "" &&
		filepath.IsAbs(c.ClientKey) && filepath.IsAbs(c.StateDir) && filepath.Dir(c.StateDir) != c.StateDir
}

// SaveConnection creates a new per-user connection profile after certificate
// provisioning. It does not enable workload execution or replace an existing
// profile; rotation requires an explicit later workflow.
func SaveConnection(path string, connection ConnectionFile) error {
	if connection.SchemaVersion == 2 && validHosted(connection) && filepath.IsAbs(path) {
		return writeProfile(path, connection)
	}
	if path == "" || !filepath.IsAbs(path) || connection.SchemaVersion != 1 ||
		!canonicalNodeID.MatchString(connection.NodeID) {
		return fmt.Errorf("invalid connection profile target or identity")
	}
	host, _, err := net.SplitHostPort(connection.GrpcAddress)
	if err != nil || host == "" {
		return fmt.Errorf("connection profile requires a host:port control plane address")
	}
	for _, credential := range []string{connection.ServerCA, connection.ClientCert,
		connection.ClientKey, connection.StateDir} {
		if credential == "" || !filepath.IsAbs(credential) {
			return fmt.Errorf("connection profile requires absolute credential and state paths")
		}
	}
	caPEM, err := os.ReadFile(connection.ServerCA)
	if err != nil {
		return fmt.Errorf("read server trust root: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return fmt.Errorf("server trust root contains no certificate")
	}
	pair, err := tls.LoadX509KeyPair(connection.ClientCert, connection.ClientKey)
	if err != nil {
		return fmt.Errorf("client certificate and key do not match: %w", err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return fmt.Errorf("parse client certificate: %w", err)
	}
	clientAuth := false
	for _, usage := range leaf.ExtKeyUsage {
		clientAuth = clientAuth || usage == x509.ExtKeyUsageClientAuth
	}
	identity := "urn:hyperlooms:provider:" + connection.NodeID
	validURI := false
	for _, uri := range leaf.URIs {
		validURI = validURI || uri.String() == identity
	}
	if !clientAuth || !validURI || leaf.KeyUsage&x509.KeyUsageDigitalSignature == 0 ||
		time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
		return fmt.Errorf("client certificate lacks the required provider identity, usage or validity")
	}
	return writeProfile(path, connection)
}
func writeProfile(path string, connection ConnectionFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create connection profile directory: %w", err)
	}
	data, err := json.MarshalIndent(connection, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if len(data) > maxConfigBytes {
		return fmt.Errorf("connection profile exceeds size limit")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create connection profile: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		os.Remove(path)
		return fmt.Errorf("write connection profile: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		os.Remove(path)
		return fmt.Errorf("sync connection profile: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close connection profile: %w", err)
	}
	return nil
}

// ChangeHosted changes the active local profile, never remote account history.
func ChangeHosted(expected string, next *ConnectionFile) error {
	path := defaultConfigFile()
	current, err := readConnectionFile()
	if err != nil || current.SchemaVersion != 2 || current.NodeID != expected || !filepath.IsAbs(path) {
		return fmt.Errorf("connection changed; refresh the console")
	}
	if next == nil {
		return os.Remove(path)
	}
	if next.SchemaVersion != 2 || !validHosted(*next) || next.NodeID == expected {
		return fmt.Errorf("invalid replacement workspace")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".switch-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(next)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
