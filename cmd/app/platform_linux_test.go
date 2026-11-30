//go:build linux

package main

import (
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

const (
	gatewayHelperEnv      = "WB2API_GATEWAY_HELPER"
	gatewayHelperReadyEnv = "WB2API_GATEWAY_HELPER_READY"
)

func TestGatewayProcessHelper(t *testing.T) {
	switch os.Getenv(gatewayHelperEnv) {
	case "terminate":
		markGatewayHelperReady()
		time.Sleep(time.Minute)
	case "ignore-term":
		signal.Ignore(syscall.SIGTERM)
		markGatewayHelperReady()
		time.Sleep(time.Minute)
	default:
		return
	}
}

func TestSameExecutable(t *testing.T) {
	if !sameExecutable(os.Getpid()) {
		t.Fatal("当前进程必须被识别为同一可执行文件")
	}
	if sameExecutable(0) || sameExecutable(-1) || sameExecutable(1<<30) {
		t.Fatal("无效或陈旧 PID 不得被判定为同一可执行文件")
	}

	sleepPath, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("系统没有 sleep，跳过异进程校验")
	}
	cmd := exec.Command(sleepPath, "30")
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动异进程失败: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	if sameExecutable(cmd.Process.Pid) {
		t.Fatal("不同可执行文件不得通过进程归属校验")
	}
}

func TestStopGatewayPID(t *testing.T) {
	if stopGatewayPID(0) || stopGatewayPID(-1) || stopGatewayPID(os.Getpid()) || stopGatewayPID(1<<30) {
		t.Fatal("无效、自身或陈旧 PID 不得报告停止成功")
	}

	cmd := startGatewayHelper(t, "terminate")
	if !sameExecutable(cmd.Process.Pid) {
		t.Fatal("helper 子进程必须与测试入口使用同一可执行文件")
	}
	if !stopGatewayPID(cmd.Process.Pid) {
		t.Fatal("SIGTERM 未能停止同程序网关")
	}
	waitHelper(t, cmd)
}

func TestStopGatewayPIDEscalates(t *testing.T) {
	cmd := startGatewayHelper(t, "ignore-term")
	if !stopGatewayPID(cmd.Process.Pid) {
		t.Fatal("忽略 SIGTERM 的网关必须被 SIGKILL 回收")
	}
	waitHelper(t, cmd)
}

func TestStopServerQuietRejectsForeignPID(t *testing.T) {
	sleepPath, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("系统没有 sleep，跳过陈旧 PID 文件校验")
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("读取 cwd 失败: %v", err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatalf("切换测试目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
	if err := os.MkdirAll("data", 0o755); err != nil {
		t.Fatalf("创建 data 失败: %v", err)
	}
	if err := os.WriteFile(configFile, []byte(`{"listen":"127.0.0.1:65535"}`), 0o600); err != nil {
		t.Fatalf("写配置失败: %v", err)
	}

	cmd := exec.Command(sleepPath, "30")
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动异进程失败: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	pidRaw := []byte(strconv.Itoa(cmd.Process.Pid))
	if err := os.WriteFile(filepath.Join("data", "server.pid"), pidRaw, 0o644); err != nil {
		t.Fatalf("写 PID 文件失败: %v", err)
	}

	if stopServerQuiet() {
		t.Fatal("PID 文件指向异进程时不得报告停止成功")
	}
	if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
		t.Fatalf("异进程被误杀: %v", err)
	}
}

func TestGatewayPIDForPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听测试端口失败: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)

	pid, ok := gatewayPIDForPort(port)
	if !ok || pid != os.Getpid() {
		t.Fatalf("端口 %s 应定位到当前测试进程，实际 pid=%d ok=%v", port, pid, ok)
	}
	if _, ok := gatewayPIDForPort("0"); ok {
		t.Fatal("无效端口不得匹配进程")
	}
}

func TestPrepareGatewayCommand(t *testing.T) {
	cmd := exec.Command(testExecutable(t), "-test.run=^$")
	prepareGatewayCommand(cmd)
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.Pdeathsig != syscall.SIGTERM {
		t.Fatal("Linux 网关子进程必须配置 PDEATHSIG=SIGTERM")
	}
}

func markGatewayHelperReady() {
	if err := os.WriteFile(os.Getenv(gatewayHelperReadyEnv), []byte("ready"), 0o600); err != nil {
		os.Exit(2)
	}
}

func testExecutable(t *testing.T) string {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatalf("读取测试程序路径失败: %v", err)
	}
	return path
}

func startGatewayHelper(t *testing.T, mode string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(testExecutable(t), "-test.run=^TestGatewayProcessHelper$")
	readyPath := filepath.Join(t.TempDir(), "ready")
	cmd.Env = append(os.Environ(), gatewayHelperEnv+"="+mode, gatewayHelperReadyEnv+"="+readyPath)
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动 helper 进程失败: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(readyPath); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("helper 进程未完成初始化")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return cmd
}

func waitHelper(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("helper 进程退出后未被回收")
	}
}
