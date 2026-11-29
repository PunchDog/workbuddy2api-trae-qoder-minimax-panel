//go:build windows

package main

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32  = syscall.NewLazyDLL("user32.dll")
	procBox = user32.NewProc("MessageBoxW")
)

func messageBox(text string, icon messageIcon) {
	flags := uintptr(0x40)
	if icon == messageError {
		flags = 0x10
	}
	t, err1 := syscall.UTF16PtrFromString(text)
	c, err2 := syscall.UTF16PtrFromString(appTitle)
	if err1 != nil || err2 != nil {
		return
	}
	procBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags)
}

func prepareGatewayCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func runHidden(name string, args ...string) string {
	cmd := exec.Command(name, args...)
	prepareGatewayCommand(cmd)
	out, _ := cmd.Output()
	return string(out)
}

func stopGatewayPID(pid int) bool {
	if pid <= 0 || pid == os.Getpid() {
		return false
	}
	cmd := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	prepareGatewayCommand(cmd)
	return cmd.Run() == nil
}

func gatewayPIDForPort(port string) (int, bool) {
	if port == "" {
		return 0, false
	}
	out := runHidden("netstat", "-ano", "-p", "TCP")
	for _, line := range strings.Split(out, "\n") {
		if !strings.Contains(line, ":"+port) || !strings.Contains(line, "LISTENING") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		pid, err := strconv.Atoi(fields[len(fields)-1])
		if err == nil && pid > 0 {
			return pid, true
		}
	}
	return 0, false
}
