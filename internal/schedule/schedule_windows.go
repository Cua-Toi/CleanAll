package schedule

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/store"
)

func (m Manager) name(c rules.Cadence) string {
	return `\` + m.Folder + `\` + strings.ToUpper(string(c[:1])) + string(c[1:])
}

func esc(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

var weekdays = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

// XML dựng định nghĩa tác vụ. Hàm thuần, không đụng hệ thống.
func XML(c rules.Cadence, p store.Plan, exe, extra, sid string) string {
	var trig string
	switch c {
	case rules.Daily:
		trig = "<ScheduleByDay><DaysInterval>1</DaysInterval></ScheduleByDay>"
	case rules.Weekly:
		trig = "<ScheduleByWeek><DaysOfWeek><" + weekdays[p.Weekday] + " /></DaysOfWeek><WeeksInterval>1</WeeksInterval></ScheduleByWeek>"
	case rules.Monthly:
		months := ""
		for i := time.January; i <= time.December; i++ {
			months += "<" + i.String() + " />"
		}
		trig = fmt.Sprintf("<ScheduleByMonth><DaysOfMonth><Day>%d</Day></DaysOfMonth><Months>%s</Months></ScheduleByMonth>", p.Day, months)
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Author>CleanAll</Author><Description>` + esc(i18n.T("CleanAll dọn các mục an toàn theo lịch.")) + `</Description><Documentation>` + exeMark(exe+extra) + `</Documentation></RegistrationInfo>
  <Triggers><CalendarTrigger><StartBoundary>2026-01-01T` + p.Time + `:00</StartBoundary><Enabled>true</Enabled>` + trig + `</CalendarTrigger></Triggers>
  <Principals><Principal id="Author"><UserId>` + esc(sid) + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>LeastPrivilege</RunLevel></Principal></Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <ExecutionTimeLimit>PT1H</ExecutionTimeLimit>
    <Enabled>true</Enabled>
  </Settings>
  <Actions Context="Author"><Exec><Command>` + esc(exe) + `</Command><Arguments>--auto ` + string(c) + esc(extra) + `</Arguments></Exec></Actions>
</Task>`
}

// refused là lỗi do chính schtasks trả lời, khác với việc không chạy được schtasks.
type refused string

func (r refused) Error() string { return string(r) }

func run(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	sys := os.Getenv("SystemRoot")
	cmd := exec.CommandContext(ctx, filepath.Join(sys, "System32", "schtasks.exe"), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		if exit := (*exec.ExitError)(nil); ctx.Err() == nil && errors.As(err, &exit) {
			return nil, refused(msg)
		}
		return nil, errors.New(msg)
	}
	return out.Bytes(), nil
}

func utf16le(s string) []byte {
	b := []byte{0xff, 0xfe}
	for _, c := range utf16.Encode([]rune(s)) {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}

type taskDoc struct {
	Start     string `xml:"Triggers>CalendarTrigger>StartBoundary"`
	Week      *inner `xml:"Triggers>CalendarTrigger>ScheduleByWeek>DaysOfWeek"`
	Day       int    `xml:"Triggers>CalendarTrigger>ScheduleByMonth>DaysOfMonth>Day"`
	Mark      string `xml:"RegistrationInfo>Documentation"`
	Arguments string `xml:"Actions>Exec>Arguments"`
	Enabled   string `xml:"Settings>Enabled"`
}
type inner struct {
	X string `xml:",innerxml"`
}

func parse(b []byte) (d taskDoc, err error) {
	// schtasks khai UTF-16 trong tiêu đề nhưng in ra theo bảng mã console.
	if i := bytes.Index(b, []byte("?>")); i >= 0 {
		b = b[i+2:]
	}
	dec := xml.NewDecoder(bytes.NewReader(bytes.ToValidUTF8(b, []byte("?"))))
	err = dec.Decode(&d)
	return
}

func (m Manager) matches(c rules.Cadence, p store.Plan, d taskDoc) bool {
	if d.Enabled == "false" || !strings.HasSuffix(d.Start, "T"+p.Time+":00") || !strings.HasPrefix(d.Arguments+" ", "--auto "+string(c)+" ") {
		return false
	}
	if d.Mark != exeMark(m.Exe+m.Extra) {
		return false
	}
	switch c {
	case rules.Weekly:
		return d.Week != nil && strings.Contains(d.Week.X, weekdays[p.Weekday])
	case rules.Monthly:
		return d.Day == p.Day
	}
	return true
}

// exeMark đánh dấu tác vụ trỏ tới exe nào. schtasks in ra theo bảng mã console nên đường dẫn có dấu
// tiếng Việt đọc lại bị hỏng; dấu ASCII này thì không.
func exeMark(exe string) string {
	return fmt.Sprintf("exe-%x", sha256.Sum256([]byte(strings.ToLower(exe))))[:20]
}

func (m Manager) state(c rules.Cadence, p store.Plan, now time.Time) State {
	s := State{Cadence: c}
	b, err := run("/Query", "/TN", m.name(c), "/XML")
	if err != nil {
		return s
	}
	d, err := parse(b)
	s.Registered = true
	s.Stale = err != nil || !m.matches(c, p, d)
	if p.Enabled && !s.Stale {
		n := Next(c, p, now)
		s.Next = &n
	}
	return s
}

// Apply đưa Task Scheduler về đúng cấu hình và xác nhận lại bằng cách đọc ra.
func (m Manager) Apply(sc store.Schedule) error {
	u, err := user.Current()
	if err != nil {
		return err
	}
	for _, c := range Cadences {
		p := sc.Plan(c)
		if !p.Enabled {
			if _, err := run("/Query", "/TN", m.name(c)); err != nil {
				if no := refused(""); errors.As(err, &no) {
					continue // không có tác vụ
				}
				return i18n.E("Không hỏi được Windows xem lịch cũ còn không. Chi tiết: {why}", "why", err)
			}
			if _, err := run("/Delete", "/TN", m.name(c), "/F"); err != nil {
				return i18n.E("{os} không cho gỡ lịch cũ. Chi tiết: {why}", "os", osfs.Name, "why", err)
			}
			continue
		}
		if err := os.MkdirAll(m.TmpDir, 0o700); err != nil {
			return err
		}
		f := filepath.Join(m.TmpDir, "task-"+string(c)+".xml")
		if err := os.WriteFile(f, utf16le(XML(c, p, m.Exe, m.Extra, u.Uid)), 0o600); err != nil {
			return err
		}
		if _, err = run("/Create", "/TN", m.name(c), "/XML", f, "/F"); err != nil {
			return i18n.E("{os} không nhận lịch này nên lịch cũ được giữ nguyên. Máy do công ty quản lý thường chặn việc này. Chi tiết: {why}", "os", osfs.Name, "why", err)
		}
		if s := m.state(c, p, time.Now()); !s.Registered || s.Stale {
			return i18n.E("Windows không lưu đúng lịch vừa đặt nên lịch cũ được giữ nguyên")
		}
	}
	return nil
}

// Due: Task Scheduler tự biết chạy bù, nên đã được gọi là đến giờ.
func (m Manager) Due(rules.Cadence, store.Plan, time.Time, time.Time) bool { return true }

// Trial là phần tham số để lịch bật trong chế độ thử chỉ làm việc trên hồ sơ giả ở root.
func Trial(root string) string { return ` --thu "` + root + `"` }
