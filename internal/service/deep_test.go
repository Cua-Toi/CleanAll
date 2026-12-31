package service

import (
	"archive/zip"
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cleanall/internal/deep"
	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
)

type deepWorld struct {
	t  *testing.T
	a  *App
	e  *Engine
	ch chan any
}

func newDeep(t *testing.T) *deepWorld {
	t.Setenv(osfs.SandboxVar, t.TempDir())
	t.Setenv("CLEANALL_SHIFT_DAYS", "30") // không ai đặt lùi được ctime trên macOS
	e := NewEngine()
	i18n.Set("vi")
	ch := make(chan any, 1000)
	a := NewApp(e, Host{Emit: func(n string, d any) {
		if n == "deep:done" || n == "sweep:done" {
			ch <- d
		}
	}, SetTheme: func(string) {}})
	return &deepWorld{t, a, e, ch}
}

func (w *deepWorld) put(p string, seed, n int) string {
	w.t.Helper()
	p = filepath.Join(w.e.Env.Home, filepath.FromSlash(p))
	b := make([]byte, n)
	rand.New(rand.NewSource(int64(seed))).Read(b)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *deepWorld) scan() DeepDone {
	w.t.Helper()
	if err := w.a.StartDeep(); err != nil {
		w.t.Fatal(err)
	}
	return next[DeepDone](w)
}

func next[T any](w *deepWorld) T { return (<-w.ch).(T) }

func (w *deepWorld) id(items []deep.Item, path string) string {
	w.t.Helper()
	for _, it := range items {
		if it.Units[0].Path == path || !it.Dir && it.Path == path {
			return it.ID
		}
	}
	w.t.Fatal("không thấy", path)
	return ""
}

func (w *deepWorld) exists(p string, want bool) {
	w.t.Helper()
	if osfs.Exists(p) != want {
		w.t.Errorf("%s: muốn tồn tại=%v", p, want)
	}
}

const mb = 1 << 20

func TestSweep(t *testing.T) {
	w := newDeep(t)
	setup, part := w.put("Downloads/AppSetup.exe", 1, 6*mb), w.put("Downloads/AppSetup-1.bin", 2, 2*mb)
	a, b, c := w.put("Pictures/a.raw", 3, 2*mb), w.put("Downloads/a (1).raw", 3, 2*mb), w.put("Pictures/khac/a.raw", 3, 2*mb)
	lib := w.put("code/web/node_modules/x/i.js", 4, 3*mb)
	src := w.put("code/web/package.json", 5, 10)
	w.put("code/web/package-lock.json", 6, 10)

	d := w.scan()
	ids := []string{w.id(d.Items, setup), w.id(d.Items, a), w.id(d.Items, b), w.id(d.Items, filepath.Dir(filepath.Dir(lib)))}
	if err := w.a.StartSweep("cu", ids, false); err == nil {
		t.Fatal("mã quét cũ phải bị từ chối")
	}
	if err := w.a.StartSweep(d.ID, append(ids, w.id(d.Items, c)), false); err == nil {
		t.Fatal("chọn hết một nhóm trùng phải bị từ chối")
	}
	w.exists(setup, true)
	if err := w.a.StartSweep(d.ID, append(ids, ids[0], "la"), false); err != nil {
		t.Fatal(err)
	}
	s := next[SweepDone](w)
	if s.Error != "" || s.Run.Trigger != "deep" || s.Run.Bytes != 3*mb || s.Run.Trashed != 12*mb || s.Run.Skipped != 0 {
		t.Fatalf("%+v", s.Run)
	}
	for _, p := range []string{setup, part, a, b, filepath.Dir(filepath.Dir(lib))} {
		w.exists(p, false)
	}
	w.exists(c, true)
	w.exists(src, true)
	if es, _ := os.ReadDir(filepath.Join(w.e.Env.DataDir(), "Trash")); len(es) != 4 {
		t.Errorf("Thùng rác có %d file, muốn 4", len(es))
	}
	if len(s.Items) != 0 {
		t.Errorf("danh sách phải trống: %+v", s.Items)
	}
	p, _ := w.e.Store.LogPath(s.Run.ID)
	if l, _ := os.ReadFile(p); !strings.Contains(string(l), "Đã chuyển vào Thùng rác") || !strings.Contains(string(l), "AppSetup-1.bin") {
		t.Error("nhật ký thiếu file đã vào Thùng rác")
	}
}

// Mọi thứ đổi sau lúc quét đều phải được giữ lại.
func TestSweepNoticesChanges(t *testing.T) {
	w := newDeep(t)
	keep, twin := w.put("Pictures/a.raw", 3, 2*mb), w.put("Downloads/a (1).raw", 3, 2*mb)
	setup := w.put("Downloads/AppSetup.exe", 1, 6*mb)
	lib := w.put("code/web/node_modules/x/i.js", 4, 3*mb)
	w.put("code/web/package.json", 5, 10)
	lock := w.put("code/web/package-lock.json", 6, 10)
	held := w.put("Downloads/giu/BSetup.exe", 7, 6*mb)
	d := w.scan()
	ids := []string{w.id(d.Items, twin), w.id(d.Items, setup), w.id(d.Items, filepath.Dir(filepath.Dir(lib))), w.id(d.Items, held)}

	w.put("Pictures/a.raw", 30, 2*mb) // bản được giữ vừa bị sửa
	w.put("Downloads/AppSetup.exe", 1, 7*mb)
	os.Remove(lock)
	if _, err := w.a.Exclude(filepath.Dir(held)); err != nil {
		t.Fatal(err)
	}
	if err := w.a.StartSweep(d.ID, ids, true); err != nil {
		t.Fatal(err)
	}
	s := next[SweepDone](w)
	if s.Run.Bytes != 0 || s.Run.Trashed != 0 || s.Run.Skipped != 4 {
		t.Errorf("%+v", s.Run)
	}
	for _, p := range []string{keep, twin, setup, lib, held} {
		w.exists(p, true)
	}
}

func TestDeepCancel(t *testing.T) {
	w := newDeep(t)
	for i := range 200 {
		w.put(filepath.Join("d", string(rune('a'+i%26)), string(rune('a'+i/26)), "x"), i, 10)
	}
	if err := w.a.StartDeep(); err != nil {
		t.Fatal(err)
	}
	if w.a.StartDeep() == nil {
		t.Error("đang quét mà vẫn cho quét thêm")
	}
	w.a.CancelDeep()
	next[DeepDone](w)
	if w.scan().Part {
		t.Error("lần quét sau vẫn bị coi là dừng giữa chừng")
	}
}

// Bộ cài nhiều file mà Thùng rác không chứa nổi thì giữ nguyên cả bộ, không xé đôi.
func TestSweepSetTooBigForBin(t *testing.T) {
	w := newDeep(t)
	w.e.Env.Vars["binroom"] = "9437184"
	setup, one, two := w.put("Downloads/AppSetup.exe", 1, 6*mb), w.put("Downloads/AppSetup-1.bin", 2, 2*mb), w.put("Downloads/AppSetup-2.bin", 3, 2*mb)
	small := w.put("Downloads/BSetup.exe", 4, 6*mb)
	d := w.scan()
	if len(d.Room) != 1 {
		t.Errorf("room %v", d.Room)
	}
	ids := []string{w.id(d.Items, setup), w.id(d.Items, small)}
	if err := w.a.StartSweep(d.ID, ids, false); err != nil {
		t.Fatal(err)
	}
	s := next[SweepDone](w)
	if s.Run.Trashed != 6*mb || s.Run.Skipped != 3 || len(s.Items) != 1 || s.Items[0].Count != 3 {
		t.Errorf("%+v %+v", s.Run, s.Items)
	}
	for _, p := range []string{setup, one, two} {
		w.exists(p, true)
	}
	w.exists(small, false)
	if err := w.a.StartSweep(d.ID, ids[:1], true); err != nil {
		t.Fatal(err)
	}
	if s = next[SweepDone](w); s.Run.Bytes != 10*mb || len(s.Items) != 0 {
		t.Errorf("%+v", s.Run)
	}
}

func TestSweepOldNeedsNewer(t *testing.T) {
	w := newDeep(t)
	w.put("code/p/package.json", 1, 10)
	z1, z2 := w.put("code/p/dist/App-1.0.zip", 2, 2*mb), w.put("code/p/dist/App-1.1.zip", 3, 2*mb)
	s1, s2 := w.put("code/p/dist/App-Setup-1.0.exe", 4, 6*mb), w.put("code/p/dist/App-Setup-1.1.exe", 5, 6*mb)
	d := w.scan()
	old := []string{w.id(d.Items, z1), w.id(d.Items, s1)}
	os.Rename(z2, z2+".x")
	os.Rename(s2, s2+".x")
	if err := w.a.StartSweep(d.ID, old, true); err != nil {
		t.Fatal(err)
	}
	s := next[SweepDone](w)
	if s.Run.Skipped != 2 || s.Run.Bytes != 0 {
		t.Errorf("%+v", s.Run)
	}
	w.exists(z1, true)
	w.exists(s1, true)
	for _, it := range s.Items {
		if it.Pick || it.Newer != "" {
			t.Errorf("bản mới hơn đã đi mà vẫn gợi ý %s", it.Path)
		}
	}

	// Chọn cả hai bản bộ cài thì xoá cả hai.
	os.Rename(s2+".x", s2)
	d = w.scan()
	if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, s1), w.id(d.Items, s2)}, true); err != nil {
		t.Fatal(err)
	}
	if s = next[SweepDone](w); s.Run.Bytes != 12*mb {
		t.Errorf("%+v", s.Run)
	}
}

// Chọn cả file nén lẫn phần đã giải nén ra: phải còn lại một trong hai.
func TestSweepZipAndContents(t *testing.T) {
	w := newDeep(t)
	in := w.put("Downloads/a/Setup.exe", 1, 6*mb)
	b, _ := os.ReadFile(in)
	var z bytes.Buffer
	x := zip.NewWriter(&z)
	f, _ := x.CreateHeader(&zip.FileHeader{Name: "Setup.exe"})
	f.Write(b)
	x.Close()
	at := filepath.Join(w.e.Env.Home, "Downloads", "a.zip")
	os.WriteFile(at, z.Bytes(), 0o644)
	d := w.scan()
	if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, at), w.id(d.Items, in)}, true); err != nil {
		t.Fatal(err)
	}
	next[SweepDone](w)
	w.exists(in, false)
	w.exists(at, true)
}

// Một phần của bộ cài đã bị xoá tay từ trước thì phần còn lại vẫn dọn được.
func TestSweepSetWithMissingPart(t *testing.T) {
	w := newDeep(t)
	setup, one, two := w.put("Downloads/AppSetup.exe", 1, 6*mb), w.put("Downloads/AppSetup-1.bin", 2, 2*mb), w.put("Downloads/AppSetup-2.bin", 3, 2*mb)
	d := w.scan()
	os.Remove(one)
	if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, setup)}, false); err != nil {
		t.Fatal(err)
	}
	next[SweepDone](w)
	w.exists(setup, false)
	w.exists(two, false)
}
