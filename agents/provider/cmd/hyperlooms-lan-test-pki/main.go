// hyperlooms-lan-test-pki is an operator-side, short-lived LAN test issuer.
// It is deliberately not bundled in the provider installer or used by the
// control plane. Production enrollment needs an audited external PKI.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/enrollment"
)

var canonicalNodeID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type bundle struct {
	caKey, caCert, serverKey, serverCert, clientCert []byte
}

func main() {
	directory := flag.String("dir", "", "new absolute directory outside every Git repository")
	serverIP := flag.String("server-ip", "", "private/loopback control-plane IP in the server TLS SAN")
	nodeID := flag.String("node-id", "", "redeemed pending provider node UUID")
	csrPath := flag.String("csr", "", "public provider CSR copied from the device")
	flag.Parse()
	if flag.NArg() != 0 || *directory == "" || *serverIP == "" || *nodeID == "" || *csrPath == "" {
		fmt.Fprintln(os.Stderr, "usage: hyperlooms-lan-test-pki -dir ABSOLUTE_NEW_DIR -server-ip PRIVATE_IP -node-id UUID -csr PUBLIC_CSR_FILE")
		os.Exit(2)
	}
	if err := issue(*directory, *serverIP, *nodeID, *csrPath); err != nil {
		fmt.Fprintln(os.Stderr, "LAN test PKI:", err)
		os.Exit(1)
	}
	for _, name := range []string{"ca.pem", "server.pem", "server.key", "client.pem"} {
		fmt.Printf("%s=%s\n", name, filepath.Join(*directory, name))
	}
	fmt.Printf("provider-activation.json=%s\n", filepath.Join(*directory, "provider-activation.json"))
	fmt.Fprintln(os.Stderr, "LAB ONLY: keep ca.key and server.key on the trusted operator PC; transfer only provider-activation.json to the provider after binding client.pem.")
}

func issue(directory, serverIP, nodeID, csrPath string) error {
	if !filepath.IsAbs(directory) || filepath.Dir(filepath.Clean(directory)) == filepath.Clean(directory) ||
		!filepath.IsAbs(csrPath) {
		return errors.New("bundle directory and CSR must have absolute paths")
	}
	if err := refuseGitTree(directory); err != nil {
		return err
	}
	info, err := os.Lstat(csrPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 8192 {
		return errors.New("CSR must be a bounded regular file")
	}
	csrPEM, err := readPublicCSR(csrPath)
	if err != nil {
		return fmt.Errorf("read public CSR: %w", err)
	}
	generated, err := generate(serverIP, nodeID, csrPEM, time.Now())
	if err != nil {
		return err
	}
	activationJSON, err := json.MarshalIndent(struct {
		SchemaVersion int `json:"schemaVersion"`
		enrollment.Activation
	}{SchemaVersion: 1, Activation: enrollment.Activation{
		NodeID: nodeID, GrpcAddress: net.JoinHostPort(serverIP, "9090"),
		ClientCertPEM: string(generated.clientCert), ServerCAPEM: string(generated.caCert),
	}}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode public provider activation: %w", err)
	}
	parent := filepath.Dir(directory)
	if err := refuseResolvedGitAncestor(parent); err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0700); err != nil {
		return fmt.Errorf("create test-PKI parent directory: %w", err)
	}
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return fmt.Errorf("resolve test-PKI parent directory: %w", err)
	}
	canonicalDirectory := filepath.Join(resolvedParent, filepath.Base(directory))
	if err := refuseGitTree(canonicalDirectory); err != nil {
		return err
	}
	if err := os.Mkdir(canonicalDirectory, 0700); err != nil {
		return fmt.Errorf("create fresh test-PKI directory: %w", err)
	}
	for _, entry := range []struct {
		name string
		data []byte
	}{
		{"ca.key", generated.caKey},
		{"ca.pem", generated.caCert},
		{"server.key", generated.serverKey},
		{"server.pem", generated.serverCert},
		{"client.pem", generated.clientCert},
		{"provider-activation.json", append(activationJSON, '\n')},
	} {
		if err := writeNew(filepath.Join(canonicalDirectory, entry.name), entry.data); err != nil {
			return fmt.Errorf("write %s (partial directory must be handled as secret): %w", entry.name, err)
		}
	}
	return nil
}

func refuseResolvedGitAncestor(path string) error {
	for candidate := path; ; candidate = filepath.Dir(candidate) {
		_, err := os.Lstat(candidate)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(candidate)
			if err != nil {
				return fmt.Errorf("resolve test-PKI path: %w", err)
			}
			return refuseGitTree(resolved)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect test-PKI path: %w", err)
		}
		if next := filepath.Dir(candidate); next == candidate {
			return errors.New("test-PKI target has no existing parent directory")
		}
	}
}

func readPublicCSR(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 8192 {
		return nil, errors.New("CSR must remain a bounded regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, 8193))
	if err != nil || len(data) == 0 || len(data) > 8192 {
		return nil, errors.New("CSR read failed or exceeded 8 KiB")
	}
	return data, nil
}

func refuseGitTree(target string) error {
	for parent := filepath.Clean(target); ; parent = filepath.Dir(parent) {
		_, err := os.Lstat(filepath.Join(parent, ".git"))
		if err == nil {
			return errors.New("refusing to create CA secrets inside a Git worktree")
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect Git boundary: %w", err)
		}
		if next := filepath.Dir(parent); next == parent {
			return nil
		}
	}
}

func generate(serverIP, nodeID string, csrPEM []byte, now time.Time) (bundle, error) {
	address, err := netip.ParseAddr(serverIP)
	if err != nil || !(address.IsPrivate() || address.IsLoopback()) || address.Is4In6() ||
		!canonicalNodeID.MatchString(nodeID) {
		return bundle{}, errors.New("LAN test requires a private/loopback server IP and canonical node UUID")
	}
	block, rest := pem.Decode(csrPEM)
	if block == nil || block.Type != "CERTIFICATE REQUEST" || len(bytes.TrimSpace(rest)) != 0 {
		return bundle{}, errors.New("CSR is not one PEM certificate request")
	}
	request, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || request.CheckSignature() != nil {
		return bundle{}, errors.New("CSR signature is invalid")
	}
	publicKey, ok := request.PublicKey.(*ecdsa.PublicKey)
	uri := "urn:hyperlooms:provider:" + nodeID
	if !ok || publicKey.Curve != elliptic.P256() || len(request.URIs) != 1 ||
		request.URIs[0].String() != uri || len(request.DNSNames) != 0 ||
		len(request.IPAddresses) != 0 || len(request.EmailAddresses) != 0 {
		return bundle{}, errors.New("CSR must contain only the requested P-256 provider URI identity")
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return bundle{}, err
	}
	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return bundle{}, err
	}
	caSerial, err := serial()
	if err != nil {
		return bundle{}, err
	}
	caTemplate := &x509.Certificate{
		SerialNumber: caSerial, Subject: pkix.Name{CommonName: "Hyperlooms LAN test CA"},
		NotBefore: now.Add(-5 * time.Minute), NotAfter: now.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage:       x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		MaxPathLenZero: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		return bundle{}, err
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		return bundle{}, err
	}
	serverSerial, err := serial()
	if err != nil {
		return bundle{}, err
	}
	serverTemplate := &x509.Certificate{
		SerialNumber: serverSerial, Subject: pkix.Name{CommonName: "Hyperlooms LAN test control plane"},
		NotBefore: now.Add(-5 * time.Minute), NotAfter: now.Add(12 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: []net.IP{net.IP(address.AsSlice())},
	}
	serverDER, err := x509.CreateCertificate(rand.Reader, serverTemplate, ca, &serverKey.PublicKey, caKey)
	if err != nil {
		return bundle{}, err
	}
	clientSerial, err := serial()
	if err != nil {
		return bundle{}, err
	}
	providerURI, err := url.Parse(uri)
	if err != nil {
		return bundle{}, err
	}
	clientTemplate := &x509.Certificate{
		SerialNumber: clientSerial, Subject: pkix.Name{CommonName: "Hyperlooms LAN test provider"},
		NotBefore: now.Add(-5 * time.Minute), NotAfter: now.Add(12 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs:        []*url.URL{providerURI},
	}
	clientDER, err := x509.CreateCertificate(rand.Reader, clientTemplate, ca, publicKey, caKey)
	if err != nil {
		return bundle{}, err
	}
	caPrivateDER, err := x509.MarshalPKCS8PrivateKey(caKey)
	if err != nil {
		return bundle{}, err
	}
	serverPrivateDER, err := x509.MarshalPKCS8PrivateKey(serverKey)
	if err != nil {
		return bundle{}, err
	}
	return bundle{
		caKey:      pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: caPrivateDER}),
		caCert:     pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}),
		serverKey:  pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: serverPrivateDER}),
		serverCert: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: serverDER}),
		clientCert: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: clientDER}),
	}, nil
}

func serial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	value, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, err
	}
	return value.Add(value, big.NewInt(1)), nil
}

func writeNew(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
