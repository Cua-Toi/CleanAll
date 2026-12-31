package service

import (
	"os"
	"os/exec"
	"path/filepath"
)

func open(args ...string) error { return exec.Command("/usr/bin/open", args...).Run() }

func openText(path string) error { return open("-t", path) }

func openLink(url string) error { return open(url) }

// reveal mở Finder và chọn sẵn mục đó.
func reveal(path string) error { return open("-R", path) }

// OpenAccess mở đúng trang cấp Full Disk Access trong Cài đặt hệ thống.
func (a *App) OpenAccess() error {
	return open("x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles")
}

// RelaunchElevated: trên macOS CleanAll chỉ dọn phần của chính người dùng nên không cần quyền cao hơn.
func (a *App) RelaunchElevated() error { return nil }

func openTrash() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return open(filepath.Join(home, ".Trash"))
}
