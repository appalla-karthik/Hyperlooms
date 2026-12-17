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
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/enrollment"
)

// Persistent issuer mode is operator-only and still limited to a short-lived
// private-LAN rehearsal. It is not a customer enrollment or production CA.
type lanIssuer struct {
	caKey      *ecdsa.PrivateKey
	ca         *x509.Certificate
	caKeyPEM   []byte
	caCertPEM  []byte
	serverKey  []byte
	serverCert []byte
	serverIP   string
}

func runPersistentCommand(mode string, args []string) error {
	flags := flag.NewFlagSet(mode, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	directory := flags.String("dir", "", "absolute operator-only directory outside Git")
	serverIP := flags.String("server-ip", "", "private/loopback server IP for bootstrap")
	nodeID := flags.String("node-id", "", "redeemed pending node UUID for sign-client")
	csrPath := flags.String("csr", "", "provider public CSR for sign-client")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return errors.New("usage: bootstrap -dir NEW_ABSOLUTE_DIR -server-ip PRIVATE_IP | verify-issuer -dir ISSUER_DIR -server-ip PRIVATE_IP | sign-client -dir ISSUER_DIR -node-id UUID -csr PUBLIC_CSR_FILE")
	}
	switch mode {
	case "bootstrap":
		if *directory == "" || *serverIP == "" || *nodeID != "" || *csrPath != "" {
			return errors.New("bootstrap requires only -dir and -server-ip")
		}
		if err := bootstrapIssuer(*directory, *serverIP, time.Now()); err != nil {
			return err
		}
		fmt.Printf("SERVER_CERT=%s\nSERVER_KEY=%s\nCLIENT_CA=%s\n", filepath.Join(*directory, "server.pem"),
			filepath.Join(*directory, "server.key"), filepath.Join(*directory, "ca.pem"))
		fmt.Fprintln(os.Stderr, "LAB ONLY: keep ca.key and server.key on this operator PC; start the gRPC listener with these files before enrolling providers.")
	case "sign-client":
		if *directory == "" || *nodeID == "" || *csrPath == "" || *serverIP != "" {
			return errors.New("sign-client requires only -dir, -node-id, and -csr")
		}
		if err := signClientInIssuer(*directory, *nodeID, *csrPath, time.Now()); err != nil {
			return err
		}
		fmt.Printf("CLIENT_CERT=%s\nACTIVATION_FILE=%s\n", filepath.Join(*directory, "providers", *nodeID, "client.pem"),
			filepath.Join(*directory, "providers", *nodeID, "provider-activation.json"))
		fmt.Fprintln(os.Stderr, "Bind client.pem to the pending node before transferring only provider-activation.json to the provider.")
	case "verify-issuer":
		if *directory == "" || *serverIP == "" || *nodeID != "" || *csrPath != "" {
			return errors.New("verify-issuer requires only -dir and -server-ip")
		}
		if err := verifyLanIssuer(*directory, *serverIP, time.Now()); err != nil {
			return err
		}
		fmt.Println("PAIRING_PROTOCOL=HL1")
		fmt.Printf("SERVER_IP=%s\nSERVER_CERT=%s\nSERVER_KEY=%s\nCLIENT_CA=%s\n", *serverIP,
			filepath.Join(*directory, "server.pem"), filepath.Join(*directory, "server.key"),
			filepath.Join(*directory, "ca.pem"))
	default:
		return errors.New("unknown LAN test-PKI command")
	}
	return nil
}

func verifyLanIssuer(directory, expectedIP string, now time.Time) error {
	if !filepath.IsAbs(directory) || filepath.Dir(filepath.Clean(directory)) == filepath.Clean(directory) {
		return errors.New("issuer directory must be an absolute non-root path")
	}
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return fmt.Errorf("resolve issuer directory: %w", err)
	}
	if err := refuseGitTree(resolved); err != nil {
		return err
	}
	issuer, err := loadLanIssuer(resolved, now)
	if err != nil {
		return err
	}
	if issuer.serverIP != expectedIP {
		return fmt.Errorf("issuer server IP %s does not match requested IP %s", issuer.serverIP, expectedIP)
	}
	return nil
}

func newLanIssuer(serverIP string, now time.Time) (lanIssuer, error) {
	address, err := netip.ParseAddr(serverIP)
	if err != nil || !(address.IsPrivate() || address.IsLoopback()) || address.Is4In6() {
		return lanIssuer{}, errors.New("LAN test requires a private/loopback server IP")
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return lanIssuer{}, err
	}
	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return lanIssuer{}, err
	}
	caSerial, err := serial()
	if err != nil {
		return lanIssuer{}, err
	}
	caTemplate := &x509.Certificate{
		SerialNumber: caSerial, Subject: pkix.Name{CommonName: "Hyperlooms LAN test CA"},
		NotBefore: now.Add(-5 * time.Minute), NotAfter: now.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, MaxPathLenZero: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		return lanIssuer{}, err
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		return lanIssuer{}, err
	}
	serverSerial, err := serial()
	if err != nil {
		return lanIssuer{}, err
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
		return lanIssuer{}, err
	}
	caKeyDER, err := x509.MarshalPKCS8PrivateKey(caKey)
	if err != nil {
		return lanIssuer{}, err
	}
	serverKeyDER, err := x509.MarshalPKCS8PrivateKey(serverKey)
	if err != nil {
		return lanIssuer{}, err
	}
	return lanIssuer{caKey: caKey, ca: ca, serverIP: serverIP,
		caKeyPEM:   pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: caKeyDER}),
		caCertPEM:  pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}),
		serverKey:  pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: serverKeyDER}),
		serverCert: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: serverDER})}, nil
}

// Receive only the device's public CSR. The workspace commits the returned
// public leaf and its binding together, so failed transactions leave no files.
func signStdin(directory, nodeID string) error {
	if !filepath.IsAbs(directory) || !canonicalNodeID.MatchString(nodeID) {
		return errors.New("invalid signer arguments")
	}
	root, err := filepath.EvalSymlinks(directory)
	if err != nil || refuseGitTree(root) != nil {
		return errors.New("invalid issuer path")
	}
	csr, err := io.ReadAll(io.LimitReader(os.Stdin, 4097))
	if err != nil || len(csr) > 4096 {
		return errors.New("invalid request")
	}
	now := time.Now()
	issuer, err := loadLanIssuer(root, now)
	if err != nil {
		return err
	}
	leaf, err := signProviderCSR(issuer, nodeID, csr, now)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(leaf)
	return err
}

func signProviderCSR(issuer lanIssuer, nodeID string, csrPEM []byte, now time.Time) ([]byte, error) {
	if !canonicalNodeID.MatchString(nodeID) {
		return nil, errors.New("provider node ID must be a canonical UUID")
	}
	block, rest := pem.Decode(csrPEM)
	if block == nil || block.Type != "CERTIFICATE REQUEST" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("CSR is not one PEM certificate request")
	}
	request, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || request.CheckSignature() != nil {
		return nil, errors.New("CSR signature is invalid")
	}
	publicKey, ok := request.PublicKey.(*ecdsa.PublicKey)
	uri := "urn:hyperlooms:provider:" + nodeID
	if !ok || publicKey.Curve != elliptic.P256() || len(request.URIs) != 1 ||
		request.URIs[0].String() != uri || len(request.DNSNames) != 0 ||
		len(request.IPAddresses) != 0 || len(request.EmailAddresses) != 0 {
		return nil, errors.New("CSR must contain only the requested P-256 provider URI identity")
	}
	if now.Before(issuer.ca.NotBefore) || !now.Before(issuer.ca.NotAfter.Add(-time.Minute)) {
		return nil, errors.New("LAN test CA is not valid for another provider certificate")
	}
	notAfter := now.Add(12 * time.Hour)
	if limit := issuer.ca.NotAfter.Add(-time.Minute); limit.Before(notAfter) {
		notAfter = limit
	}
	clientSerial, err := serial()
	if err != nil {
		return nil, err
	}
	providerURI, err := url.Parse(uri)
	if err != nil {
		return nil, err
	}
	clientTemplate := &x509.Certificate{
		SerialNumber: clientSerial, Subject: pkix.Name{CommonName: "Hyperlooms LAN test provider"},
		NotBefore: now.Add(-5 * time.Minute), NotAfter: notAfter,
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		URIs:        []*url.URL{providerURI},
	}
	clientDER, err := x509.CreateCertificate(rand.Reader, clientTemplate, issuer.ca, publicKey, issuer.caKey)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: clientDER}), nil
}

func bootstrapIssuer(directory, serverIP string, now time.Time) error {
	issuer, err := newLanIssuer(serverIP, now)
	if err != nil {
		return err
	}
	if err := createFreshIssuerDirectory(directory); err != nil {
		return err
	}
	for _, item := range []struct {
		name string
		data []byte
	}{
		{"ca.key", issuer.caKeyPEM}, {"ca.pem", issuer.caCertPEM},
		{"server.key", issuer.serverKey}, {"server.pem", issuer.serverCert},
	} {
		if err := writeNew(filepath.Join(directory, item.name), item.data); err != nil {
			return fmt.Errorf("write %s (partial directory is secret): %w", item.name, err)
		}
	}
	return nil
}

func createFreshIssuerDirectory(directory string) error {
	if !filepath.IsAbs(directory) || filepath.Dir(filepath.Clean(directory)) == filepath.Clean(directory) {
		return errors.New("issuer directory must be an absolute non-root path")
	}
	if err := refuseGitTree(directory); err != nil {
		return err
	}
	parent := filepath.Dir(directory)
	if err := refuseResolvedGitAncestor(parent); err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return err
	}
	if err := refuseGitTree(filepath.Join(resolved, filepath.Base(directory))); err != nil {
		return err
	}
	return os.Mkdir(directory, 0700)
}

func signClientInIssuer(directory, nodeID, csrPath string, now time.Time) error {
	if !filepath.IsAbs(directory) || !filepath.IsAbs(csrPath) || !canonicalNodeID.MatchString(nodeID) {
		return errors.New("issuer directory/CSR must be absolute and node ID canonical")
	}
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return fmt.Errorf("resolve issuer directory: %w", err)
	}
	if err := refuseGitTree(resolved); err != nil {
		return err
	}
	issuer, err := loadLanIssuer(resolved, now)
	if err != nil {
		return err
	}
	csr, err := readPublicCSR(csrPath)
	if err != nil {
		return err
	}
	client, err := signProviderCSR(issuer, nodeID, csr, now)
	if err != nil {
		return err
	}
	activation, err := json.MarshalIndent(struct {
		SchemaVersion int `json:"schemaVersion"`
		enrollment.Activation
	}{SchemaVersion: 1, Activation: enrollment.Activation{NodeID: nodeID,
		GrpcAddress:   net.JoinHostPort(issuer.serverIP, "9090"),
		ClientCertPEM: string(client), ServerCAPEM: string(issuer.caCertPEM)}}, "", "  ")
	if err != nil {
		return err
	}
	providers := filepath.Join(resolved, "providers")
	if err := os.MkdirAll(providers, 0700); err != nil {
		return err
	}
	if info, err := os.Lstat(providers); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("provider certificate directory is not a real directory")
	}
	output := filepath.Join(providers, nodeID)
	if err := os.Mkdir(output, 0700); err != nil {
		return fmt.Errorf("create fresh provider certificate directory: %w", err)
	}
	if err := writeNew(filepath.Join(output, "client.pem"), client); err != nil {
		return err
	}
	if err := writeNew(filepath.Join(output, "provider-activation.json"), append(activation, '\n')); err != nil {
		return err
	}
	return nil
}

func loadLanIssuer(directory string, now time.Time) (lanIssuer, error) {
	read := func(name string) ([]byte, error) {
		path := filepath.Join(directory, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 32768 {
			return nil, fmt.Errorf("invalid issuer file %s", name)
		}
		return os.ReadFile(path)
	}
	caKeyPEM, err := read("ca.key")
	if err != nil {
		return lanIssuer{}, err
	}
	caCertPEM, err := read("ca.pem")
	if err != nil {
		return lanIssuer{}, err
	}
	serverKeyPEM, err := read("server.key")
	if err != nil {
		return lanIssuer{}, err
	}
	serverCertPEM, err := read("server.pem")
	if err != nil {
		return lanIssuer{}, err
	}
	keyBlock, keyRest := pem.Decode(caKeyPEM)
	certBlock, certRest := pem.Decode(caCertPEM)
	serverBlock, serverRest := pem.Decode(serverCertPEM)
	if keyBlock == nil || keyBlock.Type != "PRIVATE KEY" || len(bytes.TrimSpace(keyRest)) != 0 ||
		certBlock == nil || certBlock.Type != "CERTIFICATE" || len(bytes.TrimSpace(certRest)) != 0 ||
		serverBlock == nil || serverBlock.Type != "CERTIFICATE" || len(bytes.TrimSpace(serverRest)) != 0 {
		return lanIssuer{}, errors.New("issuer PEM files are invalid")
	}
	parsedKey, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return lanIssuer{}, err
	}
	caKey, ok := parsedKey.(*ecdsa.PrivateKey)
	if !ok || caKey.Curve != elliptic.P256() {
		return lanIssuer{}, errors.New("issuer key must be P-256")
	}
	ca, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return lanIssuer{}, err
	}
	server, err := x509.ParseCertificate(serverBlock.Bytes)
	if err != nil {
		return lanIssuer{}, err
	}
	if !ca.IsCA || ca.KeyUsage&x509.KeyUsageCertSign == 0 ||
		ca.NotAfter.Sub(ca.NotBefore) > 25*time.Hour || !caKey.PublicKey.Equal(ca.PublicKey) ||
		now.Before(ca.NotBefore) || !now.Before(ca.NotAfter.Add(-time.Minute)) || len(server.IPAddresses) != 1 {
		return lanIssuer{}, errors.New("issuer CA is invalid, expired, or mismatched")
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	ip := server.IPAddresses[0].String()
	address, err := netip.ParseAddr(ip)
	if err != nil || !(address.IsPrivate() || address.IsLoopback()) ||
		server.NotAfter.Sub(server.NotBefore) > 13*time.Hour ||
		server.VerifyHostname(ip) != nil || now.Before(server.NotBefore) || !now.Before(server.NotAfter) {
		return lanIssuer{}, errors.New("server certificate is not valid for a private LAN IP")
	}
	if _, err := server.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: now, DNSName: ip,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}); err != nil {
		return lanIssuer{}, fmt.Errorf("server certificate is not trusted by the issuer: %w", err)
	}
	serverKeyBlock, serverKeyRest := pem.Decode(serverKeyPEM)
	if serverKeyBlock == nil || serverKeyBlock.Type != "PRIVATE KEY" || len(bytes.TrimSpace(serverKeyRest)) != 0 {
		return lanIssuer{}, errors.New("server private key PEM is invalid")
	}
	parsedServerKey, err := x509.ParsePKCS8PrivateKey(serverKeyBlock.Bytes)
	if err != nil {
		return lanIssuer{}, err
	}
	serverKey, ok := parsedServerKey.(*ecdsa.PrivateKey)
	if !ok || !serverKey.PublicKey.Equal(server.PublicKey) {
		return lanIssuer{}, errors.New("server private key does not match its certificate")
	}
	return lanIssuer{caKey: caKey, ca: ca, caKeyPEM: caKeyPEM, caCertPEM: caCertPEM,
		serverKey: serverKeyPEM, serverCert: serverCertPEM, serverIP: ip}, nil
}
