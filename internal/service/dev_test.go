package service

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cleanall/internal/deep"
	"cleanall/internal/osfs"
	"cleanall/internal/tools"
	"cleanall/internal/tools/faketool"
)

func pickOf(t *testing.T, items []deep.Item, name string) deep.Item {
	t.Helper()
	for _, it := range items {
		if it.Name == name {
			return it
		}
	}
	t.Fatal("không thấy ", name)
	return deep.Item{}
}

func TestSweepDocker(t *testing.T) {
	old := time.Now().AddDate(0, 0, -60)
	id := func(c string) string { return strings.Repeat(c, 64) }
	d := &faketool.Docker{
		Containers: []*faketool.Container{{ID: id("a"), Image: "sha256:" + id("1"), Name: "db", Finished: old, Volumes: []string{"data"}}, {ID: id("b"), Image: "sha256:" + id("2"), Name: "web", Finished: old}},
		Images:     []*faketool.Image{{ID: "sha256:" + id("1"), Tags: []string{"postgres:16"}, Size: 300 << 20, Created: old}, {ID: "sha256:" + id("2"), Tags: []string{"nginx:1"}, Size: 100 << 20, Created: old}},
		Volumes:    []*faketool.Volume{{Name: "data", Size: 40 << 20, Created: old}},
	}
	s := httptest.NewServer(d)
	defer s.Close()
	w := newDeep(t)
	t.Setenv(tools.FakeDocker, s.Listener.Addr().String())
	done := w.scan()
	if len(done.Items) != 5 || len(done.Room) > 0 {
		t.Fatalf("%d %+v", len(done.Items), done)
	}
	ids := func(names ...string) (out []string) {
		for _, n := range names {
			out = append(out, pickOf(t, done.Items, n).ID)
		}
		return
	}
	d.Edit(func() { d.Containers[1].Running = true }) // người dùng vừa bật lại web
	if err := w.a.StartSweep(done.ID, ids("data", "postgres:16", "db", "web", "nginx:1"), false); err != nil {
		t.Fatal(err)
	}
	r := next[SweepDone](w)
	if r.Error != "" || r.Run.Trashed != 0 || r.Run.Count != 3 || r.Run.Skipped != 2 || r.Run.Bytes != 340<<20+4096 {
		t.Errorf("%+v", r.Run)
	}
	if len(d.Containers) != 1 || len(d.Images) != 1 || len(d.Volumes) != 0 || len(r.Items) != 2 {
		t.Error("còn lại sai", len(d.Containers), len(d.Images), len(d.Volumes), r.Items)
	}
	if osfs.Name == "Windows" && len(r.Run.Drives) > 0 {
		t.Error("ổ ảo của Docker không tự nhỏ lại, nên không được nói là ổ đĩa đã trống ra", r.Run.Drives)
	}
	for _, it := range r.Run.Items {
		if it.Skipped > 0 && it.Reason != "vừa được dùng lại" && it.Reason != "còn thứ khác đang dùng" {
			t.Error(it.Reason)
		}
	}
	b, _ := os.ReadFile(filepath.Join(w.e.Store.Dir, "logs", r.Run.ID+".log"))
	if !strings.Contains(string(b), "postgres:16") || !strings.Contains(string(b), "web") {
		t.Errorf("nhật ký phải ghi tên:\n%s", b)
	}
}

func TestSweepAndroid(t *testing.T) {
	w := newDeep(t)
	sdk := "AppData/Local/Android/Sdk/"
	if w.e.Env.Vars["library"] != "" {
		sdk = "Library/Android/sdk/"
	}
	w.put(sdk+"system-images/android-30/x/y/system.img", 1, 3<<20)
	w.put(sdk+"system-images/android-30/x/y/source.properties", 1, 10)
	tool := w.put(sdk+"platform-tools/adb", 1, 10)
	w.put(".android/avd/cu.avd/userdata-qemu.img", 2, 2<<20)
	cfg := w.put(".android/avd/cu.avd/config.ini", 1, 1)
	os.WriteFile(cfg, []byte("image.sysdir.1=system-images/android-30/x/y/\n"), 0o644)
	ini := w.put(".android/avd/cu.ini", 1, 1)
	os.WriteFile(ini, []byte("path="+filepath.Dir(cfg)+"\n"), 0o644)
	done := w.scan()
	img, avd := pickOf(t, done.Items, "android-30 x y"), pickOf(t, done.Items, "cu")
	run := func(ids ...string) SweepDone {
		if err := w.a.StartSweep(done.ID, ids, false); err != nil {
			t.Fatal(err)
		}
		return next[SweepDone](w)
	}
	if r := run(img.ID); r.Run.Count != 0 || !osfs.Exists(img.Path) {
		t.Errorf("ảnh còn máy ảo dùng mà bị xoá: %+v", r.Run)
	}
	if r := run(img.ID, avd.ID); r.Run.Count != 2 || r.Run.Trashed != 0 || len(r.Items) != 0 {
		t.Errorf("%+v", r.Run)
	}
	for _, p := range []string{avd.Path, ini, img.Path} {
		if osfs.Exists(p) {
			t.Error("còn lại", p)
		}
	}
	if !osfs.Exists(tool) {
		t.Error("đụng tới phần khác của SDK")
	}
}

func TestSweepSimulatorLog(t *testing.T) {
	w := newDeep(t)
	w.e.Env.Vars["library"] = filepath.Join(w.e.Env.Home, "Library")
	w.e.Env.Vars["logs"] = filepath.Join(w.e.Env.Home, "Library", "Logs")
	p := w.put("Library/Logs/CoreSimulator/CoreSimulator.log", 1, 12<<20)
	f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0) // như dịch vụ của Xcode đang giữ nó mở
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	done := w.scan()
	it := pickOf(t, done.Items, "CoreSimulator.log")
	if err := w.a.StartSweep(done.ID, []string{it.ID}, false); err != nil {
		t.Fatal(err)
	}
	r := next[SweepDone](w)
	f.WriteString("moi")
	b, err := os.ReadFile(p)
	if r.Run.Bytes < 12<<20 || string(b) != "moi" || err != nil || len(r.Items) != 0 {
		t.Errorf("%+v %d %v", r.Run, len(b), err)
	}
}
