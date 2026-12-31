package main

import "os/exec"

// notify hiện thông báo của macOS. Nội dung đi qua tham số nên không bao giờ bị hiểu là mã lệnh.
func notify(title, body string) {
	_ = exec.Command("/usr/bin/osascript", "-e", "on run a", "-e", "display notification (item 2 of a) with title (item 1 of a)", "-e", "end run", title, body).Run()
}
