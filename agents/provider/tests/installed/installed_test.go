package installed

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	agentv1 "github.com/appalla-karthik/Hyperlooms/agents/provider/gen/hyperlooms/agent/v1"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/config"
	"github.com/appalla-karthik/Hyperlooms/agents/provider/internal/status"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
)

const smokeNodeID = "cafe0000-0000-4000-8000-000000000001"

// Exercise the actual GUI launcher without opening a browser or using the
// user's profile. Only stop a process reporting this test's unique agent ID.
func TestInstalledLauncherLifecycle(t *testing.T) {
	agent := os.Getenv("HYPERLOOMS_INSTALLED_AGENT")
	if agent == "" || runtime.GOOS != "windows" {
		t.Skip("requires Windows provider preview binaries")
	}
	launcher := filepath.Join(filepath.Dir(agent), "hyperlooms-launcher.exe")
	root := t.TempDir()
	logDir := filepath.Join(root, "Hyperlooms", "logs")
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	address := listener.Addr().String()
	base := "http://" + address
	id := fmt.Sprintf("preview-%d", time.Now().UnixNano())
	var env []string
	for _, item := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(item), "HYPERLOOMS_") {
			env = append(env, item)
		}
	}
	env = append(env, "LOCALAPPDATA="+root, "HYPERLOOMS_AGENT_ID="+id,
		"HYPERLOOMS_AGENT_HEALTH_ADDRESS="+address)
	run := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, launcher, "--background")
		cmd.Env = env
		return cmd.Run()
	}
	logText := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(logDir, name+".log"))
		return string(data)
	}
	if run() == nil || !strings.Contains(logText("launcher"), address) || logText("agent") != "" {
		t.Fatal("occupied port must fail with a diagnostic before launching a child")
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	defer client.CloseIdleConnections()
	owned := func() bool {
		resp, err := client.Get(base + "/api/status")
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		var s status.Snapshot
		return json.NewDecoder(resp.Body).Decode(&s) == nil && s.AgentID == id && s.Connection == "not_configured"
	}
	stop := func() {
		req, _ := http.NewRequest(http.MethodPost, base+"/api/agent/stop", nil)
		req.Header.Set("Origin", base)
		req.Header.Set("X-Hyperlooms-Action", "stop-agent")
		resp, err := client.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			t.Errorf("stop returned %d", resp.StatusCode)
		}
	}
	for session := 1; session <= 2; session++ {
		results := make(chan error, 2)
		go func() { results <- run() }()
		go func() { results <- run() }()
		first, second := <-results, <-results
		if !owned() {
			t.Fatalf("no isolated preview agent: %v / %v, %s", first, second, logText("launcher"))
		}
		stop()
		deadline := time.Now().Add(15 * time.Second)
		for strings.Count(logText("agent"), "provider agent stopped cleanly") < session && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
		}
		log := logText("agent")
		if first != nil || second != nil || strings.Count(log, "provider agent foundation starting") != session ||
			strings.Count(log, "provider agent stopped cleanly") != session {
			t.Fatalf("session %d: %v / %v, unexpected startup or shutdown count; %s", session, first, second, log)
		}
	}
}

// This runs only in the Windows installer job, against the binary installed by
// Inno Setup. The fake control plane proves TLS/hello/heartbeat transport, not
// Java owner authorization, GPU qualification, or a cross-machine LAN run.
func TestInstalledAgentMtlsHelloAndHeartbeat(t *testing.T) {
	agentPath := os.Getenv("HYPERLOOMS_INSTALLED_AGENT")
	if agentPath == "" {
		t.Skip("set HYPERLOOMS_INSTALLED_AGENT to the installed Windows binary")
	}
	if runtime.GOOS != "windows" {
		t.Fatal("installed provider smoke requires Windows")
	}
	if info, err := os.Stat(agentPath); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("installed agent is not a regular file: %v", err)
	}
	root := t.TempDir()
	caPEM, serverCert, clientPEM, clientKey := smokeCertificates(t)
	caPath := writeSmokeFile(t, root, "ca.pem", caPEM)
	clientPath := writeSmokeFile(t, root, "client.pem", clientPEM)
	keyPath := writeSmokeFile(t, root, "client.key", clientKey)
	trust := x509.NewCertPool()
	if !trust.AppendCertsFromPEM(caPEM) {
		t.Fatal("test CA could not be loaded")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{
		MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{serverCert},
		ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: trust,
	})))
	defer server.Stop()
	verified := make(chan error, 1)
	agentv1.RegisterAgentSessionServiceServer(server, &smokeSessionServer{verified: verified})
	go func() { _ = server.Serve(listener) }()
	defer listener.Close()

	healthListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	healthAddress := healthListener.Addr().String()
	if err := healthListener.Close(); err != nil {
		t.Fatal(err)
	}
	profile := config.ConnectionFile{SchemaVersion: 1, GrpcAddress: listener.Addr().String(),
		NodeID: smokeNodeID, ServerCA: caPath, ClientCert: clientPath, ClientKey: keyPath,
		StateDir: filepath.Join(root, "state")}
	profileJSON, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	profilePath := writeSmokeFile(t, root, "agent.json", profileJSON)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, agentPath)
	command.Env = append(os.Environ(),
		"HYPERLOOMS_AGENT_CONFIG_FILE="+profilePath,
		"HYPERLOOMS_AGENT_HEALTH_ADDRESS="+healthAddress,
		"HYPERLOOMS_AGENT_RUNTIME_RECOVERY_ENABLED=false",
		"HYPERLOOMS_AGENT_INPUT_READ_ENABLED=false",
		"HYPERLOOMS_AGENT_EXECUTION_ENABLED=false",
		"HYPERLOOMS_AGENT_WINDOWS_DIRECTML_EXECUTION_ENABLED=false")
	var output lockedBuffer
	command.Stdout, command.Stderr = &output, &output
	if err := command.Start(); err != nil {
		t.Fatalf("start installed agent: %v", err)
	}
	waited := false
	defer func() {
		if !waited {
			cancel()
			_ = command.Wait()
		}
	}()
	select {
	case err := <-verified:
		if err != nil {
			t.Fatalf("installed agent mTLS exchange failed: %v; agent output: %s", err, output.String())
		}
	case <-ctx.Done():
		t.Fatalf("installed agent did not complete mTLS exchange: %v; agent output: %s", ctx.Err(), output.String())
	}
	client := &http.Client{Timeout: time.Second}
	connected := false
	for ctx.Err() == nil {
		response, err := client.Get("http://" + healthAddress + "/api/status")
		if err == nil {
			var snapshot status.Snapshot
			decodeErr := json.NewDecoder(response.Body).Decode(&snapshot)
			response.Body.Close()
			if response.StatusCode == http.StatusOK && decodeErr == nil &&
				snapshot.Connection == "connected" && snapshot.Ready &&
				snapshot.LastHeartbeat != nil && snapshot.NodeID == smokeNodeID &&
				len(snapshot.GPUs) == 0 {
				connected = true
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !connected {
		t.Fatalf("installed agent did not report authenticated heartbeat locally: %v; agent output: %s", ctx.Err(), output.String())
	}
	stopRequest, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://"+healthAddress+"/api/agent/stop", nil)
	if err != nil {
		t.Fatal(err)
	}
	stopRequest.Header.Set("Origin", "http://"+healthAddress)
	stopRequest.Header.Set("X-Hyperlooms-Action", "stop-agent")
	stopResponse, err := client.Do(stopRequest)
	if err != nil {
		t.Fatalf("stop installed agent: %v; agent output: %s", err, output.String())
	}
	stopResponse.Body.Close()
	if stopResponse.StatusCode != http.StatusAccepted {
		t.Fatalf("installed agent rejected stop: %d; agent output: %s", stopResponse.StatusCode, output.String())
	}
	waited = true
	if err := command.Wait(); err != nil {
		t.Fatalf("installed agent did not exit cleanly after stop: %v; agent output: %s", err, output.String())
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(data)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type smokeSessionServer struct {
	agentv1.UnimplementedAgentSessionServiceServer
	verified chan error
}

func (s *smokeSessionServer) Connect(stream grpc.BidiStreamingServer[agentv1.ConnectRequest, agentv1.ConnectResponse]) error {
	err := s.exchange(stream)
	s.verified <- err
	if err != nil {
		return err
	}
	<-stream.Context().Done()
	return nil
}

func (s *smokeSessionServer) exchange(stream grpc.BidiStreamingServer[agentv1.ConnectRequest, agentv1.ConnectResponse]) error {
	remote, ok := peer.FromContext(stream.Context())
	if !ok {
		return errors.New("mTLS peer missing")
	}
	tlsInfo, ok := remote.AuthInfo.(credentials.TLSInfo)
	if !ok || len(tlsInfo.State.VerifiedChains) == 0 || len(tlsInfo.State.PeerCertificates) != 1 {
		return errors.New("client certificate was not verified")
	}
	clientCert := tlsInfo.State.PeerCertificates[0]
	if len(clientCert.URIs) != 1 || clientCert.URIs[0].String() != "urn:hyperlooms:provider:"+smokeNodeID {
		return errors.New("mTLS client identity does not match provider node")
	}
	hello, err := stream.Recv()
	if err != nil {
		return fmt.Errorf("receive hello: %w", err)
	}
	if hello.GetHello() == nil || hello.GetHello().GetNodeId() != smokeNodeID ||
		hello.GetHello().GetProtocolVersion() != 1 || len(hello.GetHello().GetGpus()) != 0 ||
		hello.GetHello().GetSupportsCommandStaging() {
		return errors.New("unexpected installed agent hello")
	}
	if err := stream.Send(&agentv1.ConnectResponse{
		Body: &agentv1.ConnectResponse_HelloAcknowledgement{HelloAcknowledgement: &agentv1.HelloAcknowledgement{
			RequestMessageId: hello.GetMessageId(), Accepted: true, HeartbeatIntervalSeconds: 1,
		}},
	}); err != nil {
		return fmt.Errorf("acknowledge hello: %w", err)
	}
	heartbeat, err := stream.Recv()
	if err != nil {
		return fmt.Errorf("receive heartbeat: %w", err)
	}
	if heartbeat.GetHeartbeat() == nil || heartbeat.GetHeartbeat().GetNodeId() != smokeNodeID ||
		heartbeat.GetHeartbeat().GetSequence() != 1 ||
		heartbeat.GetHeartbeat().GetAvailability() != agentv1.AvailabilityState_AVAILABILITY_STATE_OFFLINE {
		return errors.New("unexpected installed agent heartbeat or scheduling state")
	}
	if err := stream.Send(&agentv1.ConnectResponse{
		Body: &agentv1.ConnectResponse_HeartbeatAcknowledgement{HeartbeatAcknowledgement: &agentv1.HeartbeatAcknowledgement{
			RequestMessageId: heartbeat.GetMessageId(),
		}},
	}); err != nil {
		return fmt.Errorf("acknowledge heartbeat: %w", err)
	}
	return nil
}

func smokeCertificates(t *testing.T) ([]byte, tls.Certificate, []byte, []byte) {
	t.Helper()
	now := time.Now()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTemplate := &x509.Certificate{SerialNumber: big.NewInt(1),
		Subject:   pkix.Name{CommonName: "Hyperlooms installed-agent smoke CA"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	serverPEM, serverKey := smokeLeaf(t, caCert, caKey, now, true)
	clientPEM, clientKey := smokeLeaf(t, caCert, caKey, now, false)
	serverCert, err := tls.X509KeyPair(serverPEM, serverKey)
	if err != nil {
		t.Fatal(err)
	}
	return caPEM, serverCert, clientPEM, clientKey
}

func smokeLeaf(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, now time.Time, server bool) ([]byte, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial := int64(2)
	usage := x509.ExtKeyUsageServerAuth
	if !server {
		serial = 3
		usage = x509.ExtKeyUsageClientAuth
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(serial),
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage},
	}
	if server {
		template.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	} else {
		uri, err := url.Parse("urn:hyperlooms:provider:" + smokeNodeID)
		if err != nil {
			t.Fatal(err)
		}
		template.URIs = []*url.URL{uri}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}

func writeSmokeFile(t *testing.T, root, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(root, name)
	if strings.ContainsAny(name, `/\`) {
		t.Fatal("invalid smoke file name")
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
