package service

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"cleanall/internal/i18n"

	"golang.org/x/sys/windows"
)

func system32(name string) string { return filepath.Join(os.Getenv("SystemRoot"), name) }

func openText(path string) error { return shell("open", system32("notepad.exe"), `"`+path+`"`) }

func openLink(url string) error { return shell("open", url, "") }

// reveal mở Explorer và chọn sẵn mục đó.
func reveal(path string) error {
	cmd := exec.Command(system32("explorer.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	return cmd.Start()
}

// OpenAccess chỉ có nghĩa trên macOS.
func (a *App) OpenAccess() error { return nil }

// RelaunchElevated mở lại CleanAll bằng quyền quản trị rồi đóng bản hiện tại.
func (a *App) RelaunchElevated() error {
	if err := shell("runas", a.task.Exe, ""); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return i18n.E("Bạn chưa cấp quyền quản trị, nên các mục của Windows vẫn được giữ nguyên.")
		}
		return err
	}
	a.host.Quit()
	return nil
}

func shell(verb, file, args string) error {
	v, _ := windows.UTF16PtrFromString(verb)
	f, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	g, err := windows.UTF16PtrFromString(args)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, v, f, g, nil, windows.SW_SHOWNORMAL)
}

func openTrash() error {
	return exec.Command(system32("explorer.exe"), "shell:RecycleBinFolder").Start()
}
