package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

var (
	light = titleTheme([3]uint8{0xe8, 0xec, 0xf2}, [3]uint8{0x1b, 0x23, 0x40})
	dark  = titleTheme([3]uint8{0x18, 0x20, 0x34}, [3]uint8{0xe6, 0xeb, 0xf5})
)

func titleTheme(bg, fg [3]uint8) *application.WindowTheme {
	return &application.WindowTheme{
		TitleBarColour:  application.NewRGBPtr(bg[0], bg[1], bg[2]),
		BorderColour:    application.NewRGBPtr(bg[0], bg[1], bg[2]),
		TitleTextColour: application.NewRGBPtr(fg[0], fg[1], fg[2]),
	}
}

func isDark(theme string) bool {
	return theme == "dark" || (theme != "light" && w32.IsCurrentlyDarkMode())
}

// dress cho thanh tiêu đề cùng màu với trang ngay từ lúc cửa sổ hiện ra.
func dress(o *application.WebviewWindowOptions, theme string) {
	t := application.SystemDefault
	switch theme {
	case "light":
		t = application.Light
	case "dark":
		t = application.Dark
	}
	o.Windows = application.WindowsWindow{Theme: t, CustomTheme: application.ThemeSettings{
		LightModeActive: light, LightModeInactive: light, DarkModeActive: dark, DarkModeInactive: dark,
	}}
}

// paint đổi màu thanh tiêu đề khi người dùng đổi giao diện.
func paint(win *application.WebviewWindow, theme string) {
	h := uintptr(win.NativeWindow())
	if h == 0 {
		return
	}
	t := light
	if isDark(theme) {
		t = dark
	}
	w32.SetTheme(h, isDark(theme))
	if w32.SupportsCustomThemes() {
		w32.SetTitleBarColour(h, *t.TitleBarColour)
		w32.SetTitleTextColour(h, *t.TitleTextColour)
		w32.SetBorderColour(h, *t.BorderColour)
	}
}

// menus: trên Windows cửa sổ không có thanh menu.
func menus(*application.App) {}
