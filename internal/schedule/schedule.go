// Package schedule đồng bộ lịch dọn với bộ hẹn giờ của hệ điều hành.
package schedule

import (
	"time"

	"cleanall/internal/rules"
	"cleanall/internal/store"
)

var Cadences = []rules.Cadence{rules.Daily, rules.Weekly, rules.Monthly}

type Manager struct {
	Folder string // ví dụ CleanAll
	Exe    string
	Extra  string // tham số thêm, chỉ dùng cho chế độ thử
	TmpDir string
	Shift  string // CLEANALL_SHIFT_DAYS của lần thử, để lịch bật khi thử cũng "sống" ở cùng ngày; chỉ macOS cần
}

type State struct {
	Cadence    rules.Cadence `json:"cadence"`
	Registered bool          `json:"registered"`
	Stale      bool          `json:"stale"` // tác vụ có nhưng khác cấu hình hoặc trỏ sang exe khác
	Next       *time.Time    `json:"next"`
}

func (m Manager) States(sc store.Schedule, now time.Time) []State {
	out := make([]State, len(Cadences))
	done := make(chan struct{})
	for i, c := range Cadences {
		go func() { out[i] = m.state(c, sc.Plan(c), now); done <- struct{}{} }()
	}
	for range Cadences {
		<-done
	}
	return out
}

// Next tính lần chạy kế tiếp theo giờ máy.
func Next(c rules.Cadence, p store.Plan, now time.Time) time.Time {
	t, _ := time.Parse("15:04", p.Time)
	d := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	switch c {
	case rules.Daily:
		if !d.After(now) {
			d = d.AddDate(0, 0, 1)
		}
	case rules.Weekly:
		d = d.AddDate(0, 0, (p.Weekday-int(now.Weekday())+7)%7)
		if !d.After(now) {
			d = d.AddDate(0, 0, 7)
		}
	case rules.Monthly:
		d = time.Date(now.Year(), now.Month(), p.Day, t.Hour(), t.Minute(), 0, 0, now.Location())
		if !d.After(now) {
			d = d.AddDate(0, 1, 0)
		}
	}
	return d
}

// Prev là lần gần nhất đã phải chạy tính tới now.
func Prev(c rules.Cadence, p store.Plan, now time.Time) time.Time {
	n := Next(c, p, now)
	switch c {
	case rules.Daily:
		return n.AddDate(0, 0, -1)
	case rules.Weekly:
		return n.AddDate(0, 0, -7)
	}
	return n.AddDate(0, -1, 0)
}
