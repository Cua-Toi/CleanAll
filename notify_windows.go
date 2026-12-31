package main

import (
	"os"

	toast "git.sr.ht/~jackmordaunt/go-toast/v2"
	"golang.org/x/sys/windows/registry"
)

// notify hiện thông báo Windows. Không hiện được thì bỏ qua: lịch sử vẫn có đủ.
func notify(title, body string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	const id, guid = "CleanAll", "{6E0B0F0B-52B5-4C0E-9D0B-0C1EA5A11C1E}"
	_ = toast.SetAppData(toast.AppData{AppID: id, GUID: guid, ActivationExe: exe})
	// Thư viện không ghi đè khoá đã có, nên chuyển file đi chỗ khác thì bấm thông báo vẫn mở chỗ cũ.
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\CLSID\`+guid+`\LocalServer32`, registry.SET_VALUE); err == nil {
		_ = k.SetStringValue("", `"`+exe+`"`)
		k.Close()
	}
	_ = (&toast.Notification{AppID: id, Title: title, Body: body}).Push()
}
