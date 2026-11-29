//go:build windows

package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

const consoleURL = "http://127.0.0.1:9091/"

func main() {
	background := len(os.Args) == 2 && os.Args[1] == "--background"
	if err := launch(background); err != nil && !background {
		messageBox("Hyperlooms Provider", err.Error())
	}
}

func launch(background bool) error {
	if !agentResponding() {
		self, err := os.Executable()
		if err != nil {
			return fmt.Errorf("locate provider installation: %w", err)
		}
		appData := os.Getenv("LOCALAPPDATA")
		if appData == "" {
			return fmt.Errorf("LOCALAPPDATA is unavailable for provider logs")
		}
		logDir := filepath.Join(appData, "Hyperlooms", "logs")
		if err := os.MkdirAll(logDir, 0700); err != nil {
			return fmt.Errorf("create provider log directory: %w", err)
		}
		logPath := filepath.Join(logDir, "agent.log")
		logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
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
		_ = command.Process.Release()
		logFile.Close()
	}
	if background {
		return nil
	}
	deadline := time.Now().Add(8 * time.Second)
	for !agentResponding() && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
	}
	if !agentResponding() {
		return fmt.Errorf("provider console did not start; see %%LOCALAPPDATA%%\\Hyperlooms\\logs\\agent.log")
	}
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		return fmt.Errorf("Windows system directory is unavailable")
	}
	open := exec.Command(filepath.Join(systemRoot, "System32", "rundll32.exe"),
		"url.dll,FileProtocolHandler", consoleURL)
	open.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := open.Start(); err != nil {
		return fmt.Errorf("open provider console: %w", err)
	}
	return nil
}

func agentResponding() bool {
	client := &http.Client{Timeout: 600 * time.Millisecond}
	response, err := client.Get("http://127.0.0.1:9091/health/live")
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK
}

func messageBox(title, message string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	procedure := user32.NewProc("MessageBoxW")
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	messagePtr, _ := syscall.UTF16PtrFromString(message)
	_, _, _ = procedure.Call(0, uintptr(unsafe.Pointer(messagePtr)),
		uintptr(unsafe.Pointer(titlePtr)), 0x10)
}
