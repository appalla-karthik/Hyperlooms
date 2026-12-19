package enrollment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
)

var (
	ErrCode    = errors.New("Invalid pairing code. Copy the full code from the owner dashboard.")
	ErrDenied  = errors.New("This code is expired, revoked, already used or for another device. Ask the owner for a new code.")
	ErrOffline = errors.New("Could not verify the operator PC. Check the code, local network and port 9092, then retry.")
	ErrProfile = errors.New("Cannot save this device identity. Check your existing profile and local account permissions.")
)

// Pair accepts a single dashboard code. The private key stays on this device.
func Pair(ctx context.Context, code string) (config.ConnectionFile, error) {
	var empty config.ConnectionFile
	code = strings.TrimSpace(code)
	if strings.HasPrefix(code, "HL2-") {
		root, err := DefaultRoot()
		if err != nil {
			return empty, ErrProfile
		}
		return pairHosted(ctx, code, root, hostedClient(), config.HostedOrigin)
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(strings.TrimPrefix(code, "HL1-"))
	if err != nil || len(raw) != 52 || len(code) != 74 || !strings.HasPrefix(code, "HL1-") {
		return empty, ErrCode
	}
	addr := netip.AddrFrom4([4]byte(raw[:4]))
	if !addr.IsPrivate() && addr.String() != "127.0.0.1" {
		return empty, ErrCode
	}
	host := addr.String()
	// A private issuer is unknown to Windows at first contact. Authenticate the
	// exact leaf with the code's 128-bit SHA-256 pin before sending the token.
	transport := &http.Transport{TLSClientConfig: &tls.Config{
		MinVersion: tls.VersionTLS13, InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 {
				return ErrOffline
			}
			server := state.PeerCertificates[0]
			digest := sha256.Sum256(server.Raw)
			if !bytes.Equal(raw[4:20], digest[:16]) || server.VerifyHostname(host) != nil ||
				time.Now().Before(server.NotBefore) || !time.Now().Before(server.NotAfter) {
				return ErrOffline
			}
			return nil
		},
	}, MaxResponseHeaderBytes: 8192}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	post := func(path, body string, result any) (*x509.Certificate, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			"https://"+host+":9092/pair/"+path, strings.NewReader(body))
		if err != nil {
			return nil, ErrOffline
		}
		req.Header.Set("Authorization", "Bearer "+base64.RawURLEncoding.EncodeToString(raw[20:]))
		resp, err := client.Do(req)
		if err != nil {
			return nil, ErrOffline
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden {
			return nil, ErrDenied
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 16385))
		if resp.StatusCode != http.StatusOK || err != nil || len(data) > 16384 || json.Unmarshal(data, result) != nil {
			return nil, ErrOffline
		}
		return resp.TLS.PeerCertificates[0], nil
	}
	var pending struct {
		NodeID string `json:"nodeId"`
	}
	if _, err := post("node", "", &pending); err != nil {
		return empty, err
	}
	if !nodeIDPattern.MatchString(pending.NodeID) {
		return empty, ErrOffline
	}
	root, err := DefaultRoot()
	if err != nil {
		return empty, ErrProfile
	}
	request, err := EnsureRequest(root, pending.NodeID)
	if err != nil {
		return empty, ErrProfile
	}
	var activation Activation
	server, err := post("activate", request.CSRPEM, &activation)
	if err != nil {
		return empty, err
	}
	target, port, err := net.SplitHostPort(activation.GrpcAddress)
	number, parseErr := strconv.ParseUint(port, 10, 16)
	if err != nil || parseErr != nil || number == 0 || target != host || activation.NodeID != request.NodeID {
		return empty, ErrOffline
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(activation.ServerCAPEM)) {
		return empty, ErrOffline
	}
	if _, err := server.Verify(x509.VerifyOptions{Roots: roots, DNSName: host}); err != nil {
		return empty, ErrOffline
	}
	block, _ := pem.Decode([]byte(activation.ClientCertPEM))
	if block == nil {
		return empty, ErrOffline
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return empty, ErrOffline
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		return empty, ErrOffline
	}
	profile, err := ImportSigned(root, activation)
	if err != nil {
		return empty, ErrProfile
	}
	return profile, nil
}
