//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const defaultAddress = "127.0.0.1:9091"

func main() {
	background := len(os.Args) == 2 && os.Args[1] == "--background"
	if err := launch(background); err != nil {
		if background {
			logLauncherError(err)
		} else {
			messageBox("Hyperlooms Provider", err.Error())
		}
		os.Exit(1)
	}
}

func consoleAddress() (string, error) {
	address := os.Getenv("HYPERLOOMS_AGENT_HEALTH_ADDRESS")
	if address == "" {
		return defaultAddress, nil
	}
	host, port, err := net.SplitHostPort(address)
	number, parseErr := strconv.ParseUint(port, 10, 16)
	if err != nil || host != "127.0.0.1" || parseErr != nil || number == 0 ||
		address != fmt.Sprintf("127.0.0.1:%d", number) {
		return "", fmt.Errorf("the Windows launcher requires a local address such as %s", defaultAddress)
	}
	return address, nil
}

func launch(background bool) error {
	address, err := consoleAddress()
	if err != nil {
		return err
	}
	logDir, err := providerLogDir()
	if err != nil {
		return err
	}
	if err := withStartupLock(logDir, func(dir string) error {
		return startAndWaitForAgent(dir, address)
	}); err != nil {
		return err
	}
	if background {
		return nil
	}
	url, _ := windows.UTF16PtrFromString("http://" + address + "/")
	if err := windows.ShellExecute(0, nil, url, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("the agent is running. Open http://%s/ in your browser. Windows reported: %w", address, err)
	}
	return nil
}

func providerLogDir() (string, error) {
	appData := os.Getenv("LOCALAPPDATA")
	if appData == "" || !filepath.IsAbs(appData) {
		return "", fmt.Errorf("LOCALAPPDATA is unavailable for provider logs")
	}
	logDir := filepath.Join(appData, "Hyperlooms", "logs")
	if err := os.MkdirAll(logDir, 0700); err != nil {
		return "", fmt.Errorf("create provider log directory: %w", err)
	}
	return logDir, nil
}

// LockFileEx is handle-scoped: concurrent shortcuts in one user session cannot
// both decide that the agent is absent before either child is listening.
func withStartupLock(logDir string, action func(string) error) error {
	file, err := os.OpenFile(filepath.Join(logDir, "launcher.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return fmt.Errorf("open provider startup lock: %w", err)
	}
	defer file.Close()
	overlapped := new(windows.Overlapped)
	deadline := time.Now().Add(15 * time.Second)
	for {
		err = windows.LockFileEx(windows.Handle(file.Fd()),
			windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, overlapped)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return fmt.Errorf("lock provider startup: %w", err)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("another Hyperlooms launch is still in progress. Try again shortly")
		}
		time.Sleep(100 * time.Millisecond)
	}
	defer windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, overlapped)
	return action(logDir)
}

func startAndWaitForAgent(logDir, address string) error {
	url := "http://" + address + "/health/live"
	client := &http.Client{Timeout: 600 * time.Millisecond,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	// Only spawn when the local port is free. An older agent or another app
	// must not cause a second agent to start its network session.
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		if probeAgent(client, url) {
			return nil
		}
		return fmt.Errorf("cannot use %s. Close any older Hyperlooms agent or check which app is using this port", address)
	}
	if err := listener.Close(); err != nil {
		return fmt.Errorf("release local port check: %w", err)
	}
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate provider installation: %w", err)
	}
	logFile, err := os.OpenFile(filepath.Join(logDir, "agent.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("open provider log: %w", err)
	}
	command := exec.Command(filepath.Join(filepath.Dir(self), "hyperlooms-agent.exe"))
	command.Stdout = logFile
	command.Stderr = logFile
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := command.Start(); err != nil {
		logFile.Close()
		return fmt.Errorf("start provider agent: %w", err)
	}
	logFile.Close()
	exited := make(chan error, 1)
	go func() { exited <- command.Wait() }()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-exited:
			return fmt.Errorf("provider stopped during startup (%v). Check %s", err, logFile.Name())
		case <-deadline.C:
			return fmt.Errorf("provider console did not respond at %s. Check %s", address, logFile.Name())
		case <-tick.C:
			if probeAgent(client, url) {
				return nil
			}
		}
	}
}

func probeAgent(client *http.Client, url string) bool {
	response, err := client.Get(url)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("X-Hyperlooms-Agent") != "provider-v1" {
		return false
	}
	var health struct {
		Status string `json:"status"`
		Phase  string `json:"phase"`
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 257))
	if err != nil || len(body) > 256 || json.Unmarshal(body, &health) != nil {
		return false
	}
	return health.Status == "UP" && health.Phase == "FOUNDATION"
}

func logLauncherError(err error) {
	logDir, dirErr := providerLogDir()
	if dirErr != nil {
		return
	}
	file, openErr := os.OpenFile(filepath.Join(logDir, "launcher.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if openErr != nil {
		return
	}
	defer file.Close()
	_, _ = fmt.Fprintf(file, "%s startup failed: %v\n", time.Now().Format(time.RFC3339), err)
}

func messageBox(title, message string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	procedure := user32.NewProc("MessageBoxW")
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	messagePtr, _ := syscall.UTF16PtrFromString(message)
	_, _, _ = procedure.Call(0, uintptr(unsafe.Pointer(messagePtr)),
		uintptr(unsafe.Pointer(titlePtr)), 0x10)
}
