//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Windows 开机自启：写当前用户注册表 Run 键（无需管理员）
func setAutoStart(enable bool, exePath string) error {
	const key = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
	const name = "MaoMaoTong"
	if !enable {
		// 注册表项不存在时 reg delete 返回 exit status 1，不能让它拦住注册/保存。
		_ = exec.Command("reg", "delete", key, "/v", name, "/f").Run()
		return nil
	}
	if exePath == "" {
		exePath, _ = os.Executable()
	}
	val := `"` + exePath + `"`
	cmd := exec.Command("reg", "add", key, "/v", name, "/t", "REG_SZ", "/d", val, "/f")
	return cmd.Run()
}

var _ = filepath.Join
var _ = strings.TrimSpace

// 用 Windows 资源管理器打开目录（BrowserOpenURL 的 file:// 会被 WebView2 拦截）
func openDir(dir string) error {
	return exec.Command("explorer.exe", dir).Start()
}

// 在资源管理器中打开文件所在位置并选中文件
// 注意：不能把 /select,"path" 拼成一个参数——Go 的 exec 会再对引号转义，
// explorer 收到的是错误命令行，定位必然失败。必须把开关和路径分开传，
// 由 exec 统一加引号；或先打开父目录再单独选中，两者参数互不粘连。
func openFileInFolder(path string) error {
	if err := exec.Command("explorer.exe", "/select,", path).Start(); err == nil {
		return nil
	}
	return exec.Command("explorer.exe", filepath.Dir(path)).Start()
}
