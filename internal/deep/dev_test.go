package deep

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cleanall/internal/osfs"
	"cleanall/internal/rules"
)

func (w *world) sdk() string {
	if lib := w.env.Vars["library"]; lib != "" {
		return "Library/Android/sdk/system-images/"
	}
	return "AppData/Local/Android/Sdk/system-images/"
}

func (w *world) image(name string) string {
	p := w.sdk() + name
	w.put(p+"/system.img", noise(1, 3*mb))
	w.touch(p + "/source.properties")
	return w.at(p)
}

func (w *world) avd(name, image string) string {
	p := ".android/avd/" + name
	w.put(p+".ini", []byte("avd.ini.encoding=UTF-8\npath="+w.at(p+".avd")+"\ntarget=android-35\n"))
	w.put(p+".avd/config.ini", []byte("avd.ini.displayname=May "+name+"\nimage.sysdir.1=system-images/"+image+"/\n"))
	w.put(p+".avd/userdata-qemu.img", noise(2, 2*mb))
	return w.at(p + ".avd")
}

func TestAndroid(t *testing.T) {
	w := newWorld(t, ".android/avd/giu.avd")
	old, live, kept, spare := w.image("android-30/google_apis/x86_64"), w.image("android-35/google_apis/x86_64"), w.image("android-34/google_apis/x86_64"), w.image("android-33/google_apis/x86_64")
	w.touch(w.sdk() + "android-32/google_apis/x86_64/readme.txt") // không phải ảnh hệ điều hành
	cu, moi, giu := w.avd("cu", "android-30/google_apis/x86_64"), w.avd("moi", "android-35/google_apis/x86_64"), w.avd("giu", "android-34/google_apis/x86_64")
	fresh := filepath.Join(moi, "emu-launch-params.txt") // emulator viết lại file này mỗi lần chạy
	os.WriteFile(fresh, nil, 0o644)
	os.Chtimes(fresh, w.o.Now.AddDate(0, 0, -3), w.o.Now.AddDate(0, 0, -3))
	items := w.run()
	a, b, c := find(items, cu), find(items, old), find(items, spare)
	if a == nil || a.Rule != "d-avd" || a.Name != "May cu" || a.Pick || a.Kind != rules.KindDev {
		t.Fatalf("%+v", a)
	}
	if b == nil || b.Rule != "d-sysimg" || !slices.Equal(b.Needs, []string{a.ID}) || b.Pick || b.Name != "android-30 google_apis x86_64" {
		t.Errorf("%+v", b)
	}
	if b != nil && b.Newest.Before(a.Newest) {
		t.Error("ảnh phải mang lần dùng cuối của máy ảo dùng nó", b.Newest, a.Newest)
	}
	if c == nil || !c.Pick || len(c.Needs) > 0 {
		t.Errorf("%+v", c)
	}
	for _, p := range []string{moi, giu, live, kept} {
		if x := find(items, p); x != nil {
			t.Errorf("không được đề nghị: %+v", x)
		}
	}
	r, _ := rules.ByID("d-sysimg")
	if Verify(t.Context(), w.env, r, b.Units[0]) == nil {
		t.Error("còn máy ảo dùng ảnh thì không được xoá ảnh")
	}
	os.RemoveAll(cu)
	os.Remove(strings.TrimSuffix(cu, ".avd") + ".ini")
	if err := Verify(t.Context(), w.env, r, b.Units[0]); err != nil {
		t.Error(err)
	}
	rest := Prune(w.env, items)
	if x := find(rest, old); x == nil || len(x.Needs) > 0 || x.Note != "" || find(rest, cu) != nil {
		t.Errorf("%+v", x)
	}
	// Có máy ảo không rõ dùng ảnh nào thì không đề nghị ảnh nào.
	w.put(".android/avd/la.ini", []byte("target=android-35\n"))
	w.put(".android/avd/la.avd/config.ini", []byte("hw.ramSize=2048\n"))
	rep := Run(t.Context(), w.o, &Progress{})
	if items = rep.Items; len(rep.Notes) != 1 || !strings.Contains(rep.Notes[0], ": la.") {
		t.Error("phải nói vì sao không có ảnh nào", rep.Notes)
	}
	if find(items, spare) != nil || find(items, old) != nil || find(items, w.at(".android/avd/la.avd")) != nil {
		t.Error("ảnh hệ điều hành được đề nghị dù chưa biết hết máy ảo")
	}
}

// Sót một máy ảo là đề nghị xoá nhầm ảnh nó đang cần.
func TestAndroidPlaces(t *testing.T) {
	w := newWorld(t)
	img := w.image("android-30/x/y")
	dir, home := w.avd("may", "android-30/x/y"), t.TempDir()
	cfg, link := filepath.Join(dir, "config.ini"), w.at(".android/avd/may.ini")
	free := func(name string, want bool) {
		t.Helper()
		if got := imageFree(w.env, img); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
	free("thường", false)
	os.WriteFile(link, []byte("path=/noi/cu/khong/con.avd\npath.rel=avd/may.avd\n"), 0o644)
	free("hồ sơ đã dời chỗ", false)
	os.WriteFile(cfg, []byte("image.sysdir.1="+img+"\n"), 0o644)
	free("đường dẫn đầy đủ", false)
	os.WriteFile(link, []byte("path=/o/dang/rut.avd\n"), 0o644)
	os.Rename(dir, filepath.Join(home, "may.avd"))
	free("không thấy máy ảo đâu", false)
	os.Remove(link)
	free("không còn máy nào", true)
	os.MkdirAll(filepath.Join(home, "avd"), 0o755)
	os.Rename(filepath.Join(home, "may.avd"), filepath.Join(home, "avd", "may.avd"))
	os.WriteFile(filepath.Join(home, "avd", "may.ini"), nil, 0o644)
	w.env.Sandbox = false
	t.Setenv("ANDROID_USER_HOME", home)
	free("ANDROID_USER_HOME", false)
	t.Setenv("ANDROID_USER_HOME", "")
	free("chỉ còn thư mục mặc định, trống", true)
	t.Setenv("ANDROID_AVD_HOME", filepath.Join(home, "o-da-rut"))
	free("ANDROID_AVD_HOME nằm ở ổ đã rút", false)
}

func TestAndroidTwoLinks(t *testing.T) {
	w := newWorld(t)
	img, dir := w.image("android-30/x/y"), w.avd("may", "android-30/x/y")
	w.put(".android/avd/ban-chep.ini", []byte("path="+dir+"\n"))
	items := w.run()
	if a, b := find(items, dir), find(items, img); a == nil || len(a.Units) != 1 || a.Bytes > 3*mb || b == nil || len(b.Needs) != 1 {
		t.Errorf("%+v %+v", a, b)
	}
}

func TestSimulatorLog(t *testing.T) {
	w := newWorld(t)
	w.env.Vars["library"] = filepath.Join(w.env.Home, "Library")
	w.env.Vars["logs"] = filepath.Join(w.env.Home, "Library", "Logs")
	p := w.put("Library/Logs/CoreSimulator/CoreSimulator.log", noise(1, 12*mb))
	os.Chtimes(p, w.o.Now, w.o.Now) // luôn mới, vì dịch vụ của Xcode ghi liên tục
	it := find(w.run(), p)
	if it == nil || it.Rule != "d-simlog" || !it.Pick || it.Bytes < 12*mb || len(it.Drives) != 1 || it.Drives[w.env.DriveOf(p)] != it.Bytes {
		t.Fatalf("%+v", it)
	}
	*it.Units[0].Gone = true
	if left := Prune(w.env, []Item{*it}); len(left) > 0 {
		t.Error("đã làm rỗng thì không còn trong danh sách")
	}
	os.Truncate(p, 100)
	if find(w.run(), p) != nil {
		t.Error("log nhỏ thì để yên")
	}
	if !osfs.Exists(p) {
		t.Error("quét không được đụng tới file")
	}
}
