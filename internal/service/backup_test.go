package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cleanall/internal/deep"
	"cleanall/internal/osfs"
)

func entry(items []deep.Item, id string) *deep.Item {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}

func TestSweepBackups(t *testing.T) {
	w := newDeep(t)
	file := w.put(".app-backups/app-home-20261227.tgz", 1, 6*mb)
	w.put("Documents/Backup/May cu/a/x.bin", 2, 6*mb)
	w.put("Documents/Backup/May cu/a/chi-doc.bin", 3, 100)
	folder := filepath.Join(w.e.Env.Home, "Documents", "Backup", "May cu")
	os.Chmod(filepath.Join(folder, "a", "chi-doc.bin"), 0o444)
	w.put("Documents/Backup/May khac/x.bin", 4, 6*mb)
	other := filepath.Join(w.e.Env.Home, "Documents", "Backup", "May khac")

	d := w.scan()
	if d.Room == nil {
		t.Fatal("thiếu chỗ trống của Thùng rác")
	}
	if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, file), w.id(d.Items, folder)}, false); err != nil {
		t.Fatal(err)
	}
	s := next[SweepDone](w)
	if s.Error != "" || s.Run.Skipped != 0 || s.Run.Trashed != 12*mb+100 || s.Run.Bytes != 0 {
		t.Fatalf("%+v", s.Run)
	}
	w.exists(file, false)
	w.exists(folder, false)
	bin := filepath.Join(w.e.Env.DataDir(), "Trash")
	es, _ := os.ReadDir(bin)
	whole := false
	for _, e := range es {
		whole = whole || strings.HasSuffix(e.Name(), "-May cu") && osfs.Exists(filepath.Join(bin, e.Name(), "a", "x.bin"))
	}
	if len(es) != 2 || !whole {
		t.Errorf("Thùng rác phải có file và nguyên thư mục: %v", es)
	}
	if err := w.a.StartSweep(d.ID, []string{w.id(s.Items, other)}, true); err != nil {
		t.Fatal(err)
	}
	if s = next[SweepDone](w); s.Run.Bytes != 6*mb || s.Run.Trashed != 0 || osfs.Exists(other) || !osfs.Exists(filepath.Dir(other)) {
		t.Errorf("xoá hẳn: %+v", s.Run)
	}
}

// Thư mục đổi sau khi quét, hoặc có file đang mở, thì cả thư mục được giữ.
func TestSweepBackupChanged(t *testing.T) {
	w := newDeep(t)
	x := w.put("Backup/May cu/x.bin", 1, 6*mb)
	folder := filepath.Dir(x)
	d := w.scan()
	w.put("Backup/May cu/moi.txt", 2, 10)
	for _, forever := range []bool{false, true} {
		if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, folder)}, forever); err != nil {
			t.Fatal(err)
		}
		if s := next[SweepDone](w); s.Run.Skipped != 1 {
			t.Errorf("%+v", s.Run)
		}
		w.exists(x, true)
	}
	if osfs.Name != "Windows" {
		return
	}
	d = w.scan()
	f, err := os.Open(x)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, folder)}, false); err != nil {
		t.Fatal(err)
	}
	if s := next[SweepDone](w); s.Run.Skipped != 1 {
		t.Errorf("%+v", s.Run)
	}
	w.exists(x, true)
}

// Dọn cả thư mục sao lưu không được làm mất bản cuối cùng của một nhóm trùng, và không dọn hai lần thứ bên trong.
func TestSweepBackupHoldsKeptCopy(t *testing.T) {
	w := newDeep(t)
	in, out := w.put("Backup/May cu/anh.raw", 1, 6*mb), w.put("Pictures/anh.raw", 1, 6*mb)
	setup := w.put("Backup/May cu/AppSetup.exe", 2, 6*mb)
	folder := filepath.Dir(in)
	d := w.scan()
	if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, folder), w.id(d.Items, out)}, false); err == nil {
		t.Fatal("bản duy nhất ngoài thư mục sao lưu phải được giữ")
	}
	if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, folder), w.id(d.Items, in), w.id(d.Items, setup)}, false); err != nil {
		t.Fatal(err)
	}
	s := next[SweepDone](w)
	if s.Run.Count != 1 || s.Run.Skipped != 0 || s.Run.Trashed != 12*mb {
		t.Errorf("%+v", s.Run)
	}
	w.exists(out, true)
	w.exists(folder, false)
}

// Dọn một thứ bên trong rồi dọn cả thư mục ngay sau đó: thay đổi do chính CleanAll thì không phải là người dùng vừa sửa.
func TestSweepInsideThenWhole(t *testing.T) {
	w := newDeep(t)
	setup := w.put("Backup/May cu/AppSetup.exe", 2, 6*mb)
	w.put("Backup/May cu/x.bin", 3, 6*mb)
	folder := filepath.Dir(setup)
	d := w.scan()
	if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, setup)}, false); err != nil {
		t.Fatal(err)
	}
	s := next[SweepDone](w)
	it := entry(s.Items, w.id(s.Items, folder))
	if it == nil || it.Bytes != 6*mb {
		t.Fatalf("%+v", it)
	}
	if err := w.a.StartSweep(d.ID, []string{it.ID}, false); err != nil {
		t.Fatal(err)
	}
	if s = next[SweepDone](w); s.Run.Skipped != 0 || osfs.Exists(folder) {
		t.Errorf("%+v", s.Run)
	}
}

// Người dùng thêm file vào thư mục sau khi quét, rồi dọn một thứ bên trong: file đó vẫn chưa ai thấy, nên cả thư mục phải được giữ.
func TestSweepInsideKeepsNewFile(t *testing.T) {
	for _, moved := range []bool{false, true} { // file dời từ nơi khác tới vẫn mang ngày cũ
		w := newDeep(t)
		old := w.put("khac/luan-van.docx", 9, 1000)
		setup := w.put("Backup/May cu/AppSetup.exe", 2, 6*mb)
		w.put("Backup/May cu/x.bin", 3, 6*mb)
		folder := filepath.Dir(setup)
		d := w.scan()
		fresh := filepath.Join(folder, "luan-van.docx")
		if moved {
			if err := os.Rename(old, fresh); err != nil {
				t.Fatal(err)
			}
		} else {
			w.put("Backup/May cu/luan-van.docx", 5, 1000)
		}
		if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, setup)}, false); err != nil {
			t.Fatal(err)
		}
		s := next[SweepDone](w)
		if err := w.a.StartSweep(d.ID, []string{w.id(s.Items, folder)}, true); err != nil {
			t.Fatal(err)
		}
		if s = next[SweepDone](w); s.Run.Skipped != 1 {
			t.Errorf("moved=%v: %+v", moved, s.Run)
		}
		w.exists(fresh, true)
	}
}

// Kiểu rsync --link-dest: hai bản dùng chung file. Xoá một bản không làm mất file của bản kia.
func TestSweepLinkedBackup(t *testing.T) {
	for _, forever := range []bool{false, true} {
		w := newDeep(t)
		own, a := w.put("Backup/ngay1/rieng.bin", 1, 6*mb), w.put("Backup/ngay1/chung.bin", 2, 2*mb)
		b := w.put("Backup/ngay2/khac.bin", 3, 6*mb)
		b = filepath.Join(filepath.Dir(b), "chung.bin")
		if err := os.Link(a, b); err != nil {
			t.Skip(err)
		}
		d := w.scan()
		if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, filepath.Dir(own))}, forever); err != nil {
			t.Fatal(err)
		}
		if s := next[SweepDone](w); s.Run.Skipped != 0 {
			t.Errorf("%+v", s.Run)
		}
		w.exists(own, false)
		w.exists(b, true)
	}
}

func TestSweepSmallFiles(t *testing.T) {
	w := newDeep(t)
	w.put("Backup/May cu/x.bin", 9, 6*mb)
	a, b, c := w.put("Backup/1.jpg", 1, 2*mb), w.put("Backup/2.jpg", 2, 2*mb), w.put("Backup/3.jpg", 3, 2*mb)
	d := w.scan()
	if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, filepath.Dir(a))}, false); err != nil {
		t.Fatal(err)
	}
	if s := next[SweepDone](w); s.Run.Trashed != 6*mb || s.Run.Skipped != 0 || len(s.Items) != 1 {
		t.Errorf("%+v", s.Run)
	}
	for _, p := range []string{a, b, c} {
		w.exists(p, false)
	}
	w.exists(filepath.Join(filepath.Dir(a), "May cu", "x.bin"), true)
}
