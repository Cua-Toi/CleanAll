package schedule

import (
	"encoding/xml"
	"os"
	"strings"
	"testing"
	"time"

	"cleanall/internal/store"
)

func TestXMLIsWellFormed(t *testing.T) {
	for _, c := range Cadences {
		x := XML(c, store.Plan{Time: "12:30", Weekday: 3, Day: 5}, `C:\A & B\<x>\CleanAll.exe`, "", "S-1-5-21")
		x = strings.Replace(x, "UTF-16", "UTF-8", 1)
		var d taskDoc
		if err := xml.Unmarshal([]byte(x), &d); err != nil {
			t.Fatal(err)
		}
		if d.Mark != exeMark(`c:\a & b\<x>\cleanall.exe`) || !strings.Contains(x, `C:\A &amp; B\&lt;x&gt;\CleanAll.exe`) || d.Arguments != "--auto "+string(c) {
			t.Fatalf("%+v", d)
		}
	}
}

// Không hỏi được Windows thì không được báo là đã tắt lịch.
func TestUnreachableSchedulerIsAnError(t *testing.T) {
	t.Setenv("SystemRoot", t.TempDir())
	if err := (Manager{Folder: "CleanAllTest"}).Apply(store.Schedule{}); err == nil {
		t.Fatal("báo thành công khi schtasks không chạy")
	}
}

// Tạo tác vụ thật trong thư mục riêng CleanAllTest rồi gỡ ngay.
func TestRealScheduler(t *testing.T) {
	exe, _ := os.Executable()
	m := Manager{Folder: "CleanAllTest", Exe: exe, TmpDir: t.TempDir()}
	sc := store.Schedule{Daily: store.Plan{Enabled: true, Time: "03:07"}, Weekly: store.Plan{Enabled: true, Time: "03:08", Weekday: 2},
		Monthly: store.Plan{Enabled: true, Time: "03:09", Day: 9}}
	off := sc
	off.Daily.Enabled, off.Weekly.Enabled, off.Monthly.Enabled = false, false, false
	t.Cleanup(func() {
		if err := m.Apply(off); err != nil {
			t.Error(err)
		}
		for _, s := range m.States(off, time.Now()) {
			if s.Registered {
				t.Error("còn sót tác vụ", s.Cadence)
			}
		}
		run("/Delete", "/TN", `\CleanAllTest`, "/F")
	})
	if err := m.Apply(sc); err != nil {
		t.Fatal(err)
	}
	for _, s := range m.States(sc, time.Now()) {
		if !s.Registered || s.Stale || s.Next == nil {
			t.Errorf("%+v", s)
		}
	}
	m2 := m
	m2.Extra = ` --thu "D:\Thử nghiệm"`
	if s := m2.States(sc, time.Now()); !s[0].Stale {
		t.Error("tác vụ trỏ vào máy thật mà vẫn được coi là của chế độ thử")
	}
	if err := m2.Apply(sc); err != nil {
		t.Error(err)
	}
	m2.Extra = ""
	m2.Exe = `D:\Công cụ\CleanAll.exe`
	if s := m2.States(sc, time.Now()); !s[0].Stale {
		t.Error("không phát hiện exe đã chuyển chỗ")
	}
}
