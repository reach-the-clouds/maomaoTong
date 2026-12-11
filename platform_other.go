//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

// Linux 开机自启：写 ~/.config/autostart/*.desktop
func setAutoStart(enable bool, exePath string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".config", "autostart")
	path := filepath.Join(dir, "maomaotong.desktop")
	if !enable {
		_ = os.Remove(path)
		return nil
	}
	if exePath == "" {
		exePath, _ = os.Executable()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	content := "[Desktop Entry]\nType=Application\nName=MaoMaoTong\nExec=" + exePath + "\nTerminal=false\n"
	return os.WriteFile(path, []byte(content), 0o644)
}

// 用 Linux 文件管理器打开目录
func openDir(dir string) error {
	for _, cmd := range [][]string{{"xdg-open", dir}, {"nautilus", dir}, {"thunar", dir}} {
		if _, err := exec.LookPath(cmd[0]); err == nil {
			return exec.Command(cmd[0], cmd[1:]...).Start()
		}
	}
	return exec.Command("xdg-open", dir).Start()
}

// Linux 下定位文件：打开所在目录（多数文件管理器不支持 /select 统一语法）
func openFileInFolder(path string) error {
	return openDir(filepath.Dir(path))
}
