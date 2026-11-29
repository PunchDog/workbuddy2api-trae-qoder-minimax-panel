//go:build (windows || linux) && (server || !desktop)

package main

import "errors"

/**
 * desktop_server.go —— 无桌面壳构建的降级实现。
 *
 * 未显式使用 `-tags desktop` 或使用 `-tags server` 时不链接 Wails。面板已启用页面门禁，且产品口径
 * 是「只在 Wails 显示」，因此这里不再拉起默认浏览器，直接返回错误；
 * `--server` / `--stop` 无头路径不受影响。
 */
func startDesktop(_panelURL string, _stopGateway func(), _title string) error {
	return errors.New("该构建未包含桌面壳（需要 -tags desktop，且不能同时使用 -tags server），不提供面板入口；请使用正式桌面程序")
}
