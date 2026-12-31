package main

import (
	"os/exec"

	"cleanall/internal/i18n"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func isDark(theme string) bool {
	// Lệnh này lỗi khi máy đang ở giao diện sáng, vì khoá chỉ có mặt lúc tối.
	return theme == "dark" || (theme != "light" && exec.Command("/usr/bin/defaults", "read", "-g", "AppleInterfaceStyle").Run() == nil)
}

// dress giấu thanh tiêu đề để nền trang chạy hết lên trên, chỉ còn ba nút của macOS.
func dress(o *application.WebviewWindowOptions, _ string) {
	o.Mac = application.MacWindow{TitleBar: application.MacTitleBarHiddenInset}
}

// paint: thanh tiêu đề trong suốt nên trang tự lo phần màu.
func paint(*application.WebviewWindow, string) {}

// menus dựng thanh menu theo ngôn ngữ đang dùng. Menu có sẵn của Wails chỉ có tiếng Anh, kèm mục mở trang web của Wails
// ngay trong cửa sổ và mục tải lại trang giữa lúc đang dọn.
func menus(app *application.App) {
	bar := app.Menu.New()
	role := func(m *application.Menu, r application.Role, label string) {
		m.Append(application.NewMenuFromItems(application.NewRole(r).SetLabel(label)))
	}
	page := func(m *application.Menu, id, label, key string) {
		m.Add(label).SetAccelerator(key).OnClick(func(*application.Context) { app.Event.Emit("menu", id) })
	}

	m := bar.AddSubmenu("CleanAll")
	role(m, application.About, i18n.T("Giới thiệu CleanAll"))
	m.AddSeparator()
	page(m, "settings", i18n.T("Cài đặt…"), "CmdOrCtrl+,")
	m.AddSeparator()
	role(m, application.Hide, i18n.T("Ẩn CleanAll"))
	role(m, application.HideOthers, i18n.T("Ẩn các ứng dụng khác"))
	role(m, application.UnHide, i18n.T("Hiện tất cả"))
	m.AddSeparator()
	role(m, application.Quit, i18n.T("Thoát CleanAll"))

	m = bar.AddSubmenu(i18n.T("Sửa"))
	role(m, application.Undo, i18n.T("Hoàn tác"))
	role(m, application.Redo, i18n.T("Làm lại"))
	m.AddSeparator()
	role(m, application.Cut, i18n.T("Cắt"))
	role(m, application.Copy, i18n.T("Sao chép"))
	role(m, application.Paste, i18n.T("Dán"))
	role(m, application.SelectAll, i18n.T("Chọn tất cả"))

	m = bar.AddSubmenu(i18n.T("Hiển thị"))
	page(m, "clean", i18n.T("Dọn dẹp"), "CmdOrCtrl+1")
	page(m, "deep", i18n.T("Quét sâu"), "CmdOrCtrl+2")
	page(m, "usage", i18n.T("Xem ổ đĩa"), "CmdOrCtrl+3")
	page(m, "schedule", i18n.T("Lịch tự động"), "CmdOrCtrl+4")
	page(m, "history", i18n.T("Lịch sử"), "CmdOrCtrl+5")
	page(m, "settings", i18n.T("Cài đặt"), "CmdOrCtrl+6")
	m.AddSeparator()
	page(m, "rescan", i18n.T("Quét lại"), "CmdOrCtrl+r")
	m.AddSeparator()
	role(m, application.ToggleFullscreen, i18n.T("Toàn màn hình"))

	m = app.Menu.New()
	bar.Append(application.NewMenuFromItems(application.NewSubmenu(i18n.T("Cửa sổ"), m).SetRole(application.WindowMenu)))
	role(m, application.Minimise, i18n.T("Thu nhỏ"))
	role(m, application.Zoom, i18n.T("Phóng to hoặc thu lại"))
	m.AddSeparator()
	role(m, application.CloseWindow, i18n.T("Đóng cửa sổ"))
	app.Menu.Set(bar)
}
