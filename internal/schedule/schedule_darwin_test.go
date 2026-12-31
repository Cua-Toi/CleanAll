package schedule

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cleanall/internal/rules"
	"cleanall/internal/store"
)

// Đăng ký thật với launchd bằng nhãn riêng của bản thử, chương trình được gọi chỉ ghi một file.
func TestLaunchd(t *testing.T) {
	dir := t.TempDir()
	mark := filepath.Join(dir, "da-goi")
	exe := filepath.Join(dir, "gia & lap.sh")
	os.WriteFile(exe, []byte("#!/bin/sh\necho \"$@ $CLEANALL_SHIFT_DAYS\" > \""+mark+"\"\n"), 0o755)
	m := Manager{Folder: "CleanAllUnitTest", Exe: exe, Extra: "/x", TmpDir: dir, Shift: "100"}
	sc := store.Schedule{Daily: store.Plan{Enabled: true, Time: "12:30"}, Weekly: store.Plan{Time: "12:30", Weekday: 1}, Monthly: store.Plan{Time: "12:30", Day: 1}}
	defer m.Apply(store.Schedule{})
	if err := m.Apply(sc); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/usr/bin/plutil", "-lint", m.file(rules.Daily)).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	st := m.States(sc, time.Now())
	if !st[0].Registered || st[0].Stale || st[0].Next == nil || st[1].Registered {
		t.Fatalf("%+v", st)
	}
	for i := 0; ; i++ { // RunAtLoad gọi ngay khi đăng ký
		if b, err := os.ReadFile(mark); err == nil && strings.TrimSpace(string(b)) == "--auto daily --thu /x 100" {
			break
		} else if i > 100 {
			t.Fatal("launchd không gọi", string(b))
		}
		time.Sleep(100 * time.Millisecond)
	}
	// Vừa bật thì chưa đến hạn; qua một giờ hẹn mà chưa chạy thì phải chạy bù.
	if now := time.Now(); m.Due(rules.Daily, sc.Daily, time.Time{}, now) || !m.Due(rules.Daily, sc.Daily, time.Time{}, now.AddDate(0, 0, 2)) ||
		m.Due(rules.Daily, sc.Daily, now.AddDate(0, 0, 2), now.AddDate(0, 0, 2)) {
		t.Fatal("tính chạy bù sai")
	}
	sc.Daily.Time = "09:05"
	if !m.States(sc, time.Now())[0].Stale {
		t.Fatal("đổi giờ mà không thấy cũ")
	}
	if err := m.Apply(sc); err != nil || m.States(sc, time.Now())[0].Stale {
		t.Fatal("đổi giờ không được", err)
	}
	if err := m.Apply(store.Schedule{}); err != nil || m.loaded(rules.Daily) {
		t.Fatal("không gỡ được", err)
	}
}

func TestRefusesTemporaryPlace(t *testing.T) {
	m := Manager{Folder: "CleanAllUnitTest", Exe: "/private/var/folders/x/AppTranslocation/y/CleanAll.app/Contents/MacOS/CleanAll", Extra: "/x", TmpDir: t.TempDir()}
	if m.Apply(store.Schedule{Daily: store.Plan{Enabled: true, Time: "12:30"}}) == nil {
		t.Fatal("phải từ chối")
	}
}
