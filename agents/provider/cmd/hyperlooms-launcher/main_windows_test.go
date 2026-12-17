//go:build windows

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConsoleAddressIsLocal(t *testing.T) {
	t.Setenv("HYPERLOOMS_AGENT_HEALTH_ADDRESS", "")
	if addr, err := consoleAddress(); err != nil || addr != "127.0.0.1:9091" {
		t.Fatalf("default console: %s, %v", addr, err)
	}
	for _, addr := range []string{"0.0.0.0:9091", "192.168.1.1:9091", "127.0.0.1:0",
		"127.0.0.1:65536", "127.0.0.1:80/path", "127.0.0.1:09091"} {
		t.Setenv("HYPERLOOMS_AGENT_HEALTH_ADDRESS", addr)
		if _, err := consoleAddress(); err == nil {
			t.Fatalf("unsafe console address accepted: %s", addr)
		}
	}
}

func TestBusyPortDoesNotStartAgentOrFollowRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("launcher followed a redirect")
	}))
	defer target.Close()
	server := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusFound))
	defer server.Close()
	dir := t.TempDir()
	err := startAndWaitForAgent(dir, server.Listener.Addr().String())
	if err == nil || !strings.Contains(err.Error(), "cannot use") {
		t.Fatalf("expected a port conflict, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "agent.log")); !os.IsNotExist(err) {
		t.Fatal("must not start an agent on an occupied port")
	}
}

func TestProbeAgentRejectsUnrelatedLocalServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("X-Hyperlooms-Agent", "provider-v1")
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"status":"UP","phase":"FOUNDATION"}`))
	}))
	defer server.Close()
	client := &http.Client{Timeout: time.Second}
	if !probeAgent(client, server.URL) {
		t.Fatal("expected the provider health response")
	}
	unrelated := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = writer.Write([]byte(`{"status":"UP","phase":"FOUNDATION"}`))
	}))
	defer unrelated.Close()
	if probeAgent(client, unrelated.URL) {
		t.Fatal("an unrelated server must not be treated as this agent")
	}
}

func TestStartupLockSerializesTwoLaunchers(t *testing.T) {
	root := t.TempDir()
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondEntered := make(chan struct{})
	var group sync.WaitGroup
	group.Add(2)
	go func() {
		defer group.Done()
		if err := withStartupLock(root, func(string) error {
			close(firstEntered)
			<-releaseFirst
			return nil
		}); err != nil {
			t.Errorf("first startup lock: %v", err)
		}
	}()
	select {
	case <-firstEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("first launcher did not enter")
	}
	go func() {
		defer group.Done()
		if err := withStartupLock(root, func(string) error {
			close(secondEntered)
			return nil
		}); err != nil {
			t.Errorf("second startup lock: %v", err)
		}
	}()
	select {
	case <-secondEntered:
		t.Fatal("second launcher entered while first held the lock")
	case <-time.After(100 * time.Millisecond):
	}
	close(releaseFirst)
	select {
	case <-secondEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("second launcher never acquired the released lock")
	}
	group.Wait()
}

func TestStartupLockReleasesOnActionError(t *testing.T) {
	root := t.TempDir()
	want := errors.New("start failed")
	if err := withStartupLock(root, func(string) error { return want }); !errors.Is(err, want) {
		t.Fatalf("expected start error, got %v", err)
	}
	if err := withStartupLock(root, func(string) error { return nil }); err != nil {
		t.Fatalf("lock was not released: %v", err)
	}
}
