//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func messageBox(text string, icon messageIcon) {
	if path, err := exec.LookPath("zenity"); err == nil {
		args := []string{"--title", appTitle}
		if icon == messageError {
			args = append(args, "--error")
		} else {
			args = append(args, "--info")
		}
		args = append(args, "--text", text)
		cmd := exec.Command(path, args...)
		prepareGatewayCommand(cmd)
		if cmd.Run() == nil {
			return
		}
	}
	fmt.Fprintf(os.Stderr, "%s: %s\n", appTitle, text)
}

func prepareGatewayCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	// 启动器被强杀时，由内核向直接拉起的网关发送 SIGTERM，避免残留服务。
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}

func runHidden(name string, args ...string) string {
	cmd := exec.Command(name, args...)
	prepareGatewayCommand(cmd)
	out, _ := cmd.Output()
	return string(out)
}

func stopGatewayPID(pid int) bool {
	if pid <= 0 || pid == os.Getpid() || !sameExecutable(pid) {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	if err := process.Signal(syscall.Signal(0)); err != nil {
		return errors.Is(err, syscall.ESRCH)
	}
	if err := process.Signal(syscall.SIGTERM); err != nil {
		return errors.Is(err, syscall.ESRCH)
	}
	if waitGatewayStopped(pid, 5*time.Second) {
		return true
	}
	// PID 可能在等待期间被复用；只有仍属于本程序才允许升级为 SIGKILL。
	if !sameExecutable(pid) {
		return false
	}
	if err := process.Kill(); err != nil && !errors.Is(err, syscall.ESRCH) {
		return false
	}
	return waitGatewayStopped(pid, 2*time.Second)
}

func sameExecutable(pid int) bool {
	if pid <= 0 {
		return false
	}
	self, err := os.Executable()
	if err != nil {
		return false
	}
	if real, err := filepath.EvalSymlinks(self); err == nil {
		self = real
	}
	selfInfo, err := os.Stat(self)
	if err != nil {
		return false
	}
	procPath := fmt.Sprintf("/proc/%d/exe", pid)
	procInfo, err := os.Stat(procPath)
	if err != nil {
		return false
	}
	return os.SameFile(selfInfo, procInfo)
}

func gatewayPIDForPort(port string) (int, bool) {
	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		return 0, false
	}
	inodes := listeningSocketInodes(portNumber)
	if len(inodes) == 0 {
		return 0, false
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, false
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 || !sameExecutable(pid) {
			continue
		}
		fds, err := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", pid, fd.Name()))
			if err != nil || !strings.HasPrefix(target, "socket:[") {
				continue
			}
			inode := strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")
			if _, ok := inodes[inode]; ok {
				return pid, true
			}
		}
	}
	return 0, false
}

func listeningSocketInodes(port uint64) map[string]struct{} {
	inodes := make(map[string]struct{})
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 10 || fields[3] != "0A" {
				continue
			}
			colon := strings.LastIndex(fields[1], ":")
			if colon < 0 {
				continue
			}
			localPort, err := strconv.ParseUint(fields[1][colon+1:], 16, 16)
			if err == nil && uint64(localPort) == port {
				inodes[fields[9]] = struct{}{}
			}
		}
	}
	return inodes
}

func waitGatewayStopped(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !gatewayProcessAlive(pid) {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return !gatewayProcessAlive(pid)
}

func gatewayProcessAlive(pid int) bool {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	text := string(raw)
	closeParen := strings.LastIndex(text, ")")
	if closeParen < 0 || closeParen+2 >= len(text) {
		return true
	}
	fields := strings.Fields(text[closeParen+2:])
	if len(fields) == 0 {
		return true
	}
	return fields[0] != "Z" && fields[0] != "X" && fields[0] != "x"
}
