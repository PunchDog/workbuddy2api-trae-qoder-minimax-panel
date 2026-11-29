//go:build !windows

package main

import "os"

// Windows 用 Job Object 实现启动器退出时回收网关；其他平台由
// prepareGatewayCommand 的 PDEATHSIG 处理，保留相同调用接口。
func setupKillOnCloseJob() {}

func assignToKillJob(_ *os.Process) {}
