package schedule

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/store"
)

func (m Manager) label(c rules.Cadence) string {
	return "vn." + strings.ToLower(m.Folder) + "." + string(c)
}

// file là nơi macOS tìm lịch mỗi lần đăng nhập. Chế độ thử để file trong hồ sơ giả nên không sống qua lần đăng nhập sau.
func (m Manager) file(c rules.Cadence) string {
	dir := m.TmpDir
	if m.Extra == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, "Library", "LaunchAgents")
	}
	return filepath.Join(dir, m.label(c)+".plist")
}

func esc(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// Plist dựng định nghĩa lịch. Hàm thuần, không đụng hệ thống.
func (m Manager) Plist(c rules.Cadence, p store.Plan) string {
	args := []string{m.Exe, "--auto", string(c)}
	if m.Extra != "" {
		args = append(args, "--thu", m.Extra)
	}
	list := ""
	for _, a := range args {
		list += "\n    <string>" + esc(a) + "</string>"
	}
	var h, min int
	fmt.Sscanf(p.Time, "%d:%d", &h, &min)
	at := fmt.Sprintf("<key>Hour</key><integer>%d</integer><key>Minute</key><integer>%d</integer>", h, min)
	switch c {
	case rules.Weekly:
		at += fmt.Sprintf("<key>Weekday</key><integer>%d</integer>", p.Weekday)
	case rules.Monthly:
		at += fmt.Sprintf("<key>Day</key><integer>%d</integer>", p.Day)
	}
	env := ""
	if m.Extra != "" && m.Shift != "" {
		env = "\n  <key>EnvironmentVariables</key>\n  <dict><key>CLEANALL_SHIFT_DAYS</key><string>" + esc(m.Shift) + "</string></dict>"
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>` + m.label(c) + `</string>
  <key>ProgramArguments</key>
  <array>` + list + `
  </array>` + env + `
  <key>StartCalendarInterval</key>
  <dict>` + at + `</dict>
  <key>RunAtLoad</key><true/>
  <key>ProcessType</key><string>Background</string>
  <key>LowPriorityIO</key><true/>
</dict>
</plist>
`
}

func launchctl(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "/bin/launchctl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

func (m Manager) loaded(c rules.Cadence) bool {
	return launchctl("print", domain()+"/"+m.label(c)) == nil
}

func (m Manager) state(c rules.Cadence, p store.Plan, now time.Time) State {
	s := State{Cadence: c}
	b, err := os.ReadFile(m.file(c))
	if s.Registered = err == nil && m.loaded(c); !s.Registered {
		return s
	}
	s.Stale = string(b) != m.Plist(c, p)
	if p.Enabled && !s.Stale {
		n := Next(c, p, now)
		s.Next = &n
	}
	return s
}

func (m Manager) unload(c rules.Cadence) error {
	if !m.loaded(c) {
		return nil
	}
	err := launchctl("bootout", domain()+"/"+m.label(c))
	for range 50 { // bootout trả lời trước khi gỡ xong, đăng ký lại ngay sẽ bị từ chối
		if !m.loaded(c) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return err
}

// Apply đưa launchd về đúng cấu hình và xác nhận lại bằng cách đọc ra.
func (m Manager) Apply(sc store.Schedule) error {
	for _, c := range Cadences {
		p, f := sc.Plan(c), m.file(c)
		if !p.Enabled {
			if err := m.unload(c); err != nil {
				return i18n.E("{os} không cho gỡ lịch cũ. Chi tiết: {why}", "os", osfs.Name, "why", err)
			}
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				return i18n.E("{os} không cho gỡ lịch cũ. Chi tiết: {why}", "os", osfs.Name, "why", err)
			}
			continue
		}
		// Ứng dụng mở thẳng từ file tải về được macOS chạy ở một chỗ tạm, lần sau sẽ không còn ở đó.
		if strings.Contains(m.Exe, "/AppTranslocation/") || strings.HasPrefix(m.Exe, "/Volumes/") {
			return i18n.E("Hãy kéo CleanAll vào thư mục Ứng dụng rồi mở lại từ đó, vì lịch cần biết CleanAll nằm cố định ở đâu.")
		}
		if s := m.state(c, p, time.Now()); s.Registered && !s.Stale {
			continue // đăng ký lại sẽ xoá mốc "bật từ lúc nào" dùng để chạy bù
		}
		if err := m.unload(c); err != nil {
			return i18n.E("{os} không cho gỡ lịch cũ. Chi tiết: {why}", "os", osfs.Name, "why", err)
		}
		err := os.MkdirAll(filepath.Dir(f), 0o755)
		if err == nil {
			err = os.WriteFile(f, []byte(m.Plist(c, p)), 0o644)
		}
		if err == nil {
			_ = launchctl("enable", domain()+"/"+m.label(c))
			err = launchctl("bootstrap", domain(), f)
		}
		if err != nil {
			os.Remove(f)
			return i18n.E("{os} không nhận lịch này nên lịch cũ được giữ nguyên. Máy do công ty quản lý thường chặn việc này. Chi tiết: {why}", "os", osfs.Name, "why", err)
		}
	}
	return nil
}

// Due: launchd gọi cả lúc đăng nhập, vì nó không tự chạy bù cho lần lỡ do máy tắt. Chỉ dọn khi từ lần chạy trước,
// hoặc từ lúc bật lịch, đã qua ít nhất một giờ hẹn.
func (m Manager) Due(c rules.Cadence, p store.Plan, last, now time.Time) bool {
	fi, err := os.Stat(m.file(c))
	if err != nil {
		return false
	}
	if t := fi.ModTime(); t.After(last) {
		last = t
	}
	return Prev(c, p, now.Add(30*time.Second)).After(last)
}

// Trial là phần tham số để lịch bật trong chế độ thử chỉ làm việc trên hồ sơ giả ở root.
func Trial(root string) string { return root }
