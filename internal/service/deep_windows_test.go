package service

import (
	"testing"

	"golang.org/x/sys/windows"
)

// Bộ cài đang chạy: Windows khoá file .exe, và không phần dữ liệu nào của nó được phép đi trước.
func TestSweepRunningSet(t *testing.T) {
	for _, forever := range []bool{false, true} {
		w := newDeep(t)
		setup, part := w.put("Downloads/AppSetup.exe", 1, 6*mb), w.put("Downloads/AppSetup-1.bin", 2, 2*mb)
		d := w.scan()
		p, _ := windows.UTF16PtrFromString(setup)
		h, err := windows.CreateFile(p, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.a.StartSweep(d.ID, []string{w.id(d.Items, setup)}, forever); err != nil {
			t.Fatal(err)
		}
		s := next[SweepDone](w)
		windows.CloseHandle(h)
		if s.Run.Skipped != 2 {
			t.Errorf("%+v", s.Run)
		}
		w.exists(setup, true)
		w.exists(part, true)
	}
}
