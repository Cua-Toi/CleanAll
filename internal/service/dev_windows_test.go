package service

import (
	"os"
	"testing"

	"cleanall/internal/osfs"

	"golang.org/x/sys/windows"
)

// Ổ ảo thưa phải xoá được, và chỉ tính phần thật sự chiếm chỗ.
func TestSweepSparseDisk(t *testing.T) {
	w := newDeep(t)
	t.Setenv("CLEANALL_SHIFT_DAYS", "400")
	w.e = NewEngine()
	w.a.e = w.e
	make := func(p string, real int64) string {
		p = w.put(p, 1, 1)
		f, err := os.OpenFile(p, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		var n uint32
		if err := windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_SPARSE, nil, 0, nil, 0, &n, nil); err != nil {
			t.Fatal(err)
		}
		b := [1 << 20]byte{1}
		for at := int64(0); at < real; at += 1 << 20 {
			f.WriteAt(b[:], at)
		}
		f.Truncate(real + 300<<20)
		return p
	}
	big, small := make("Videos/lon.vhdx", 520<<20), make("Videos/rong.vhdx", 2<<20)
	done := w.scan()
	it := pickOf(t, done.Items, "lon.vhdx")
	if len(done.Items) != 1 || it.Bytes < 520<<20 || it.Bytes > 530<<20 {
		t.Fatalf("%+v", done.Items)
	}
	if err := w.a.StartSweep(done.ID, []string{it.ID}, true); err != nil {
		t.Fatal(err)
	}
	if r := next[SweepDone](w); r.Run.Count != 1 || r.Run.Bytes != it.Bytes || osfs.Exists(big) || !osfs.Exists(small) {
		t.Errorf("%+v", r.Run)
	}
}
