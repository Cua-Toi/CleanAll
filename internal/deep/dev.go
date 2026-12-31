package deep

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
	"cleanall/internal/tools"
)

// toolbox thêm những gì Docker và Xcode đang giữ, đã hỏi song song với lúc đi các ổ.
func (f *finder) toolbox(ts []tools.Thing) {
	home := f.o.Env.DriveOf(f.o.Env.Home)
	for _, t := range ts {
		if t.Path != "" && (!f.o.Env.On(t.Path) || f.o.Guard.Excluded(t.Path)) {
			continue
		}
		u := scan.Unit{Path: t.Path, Tool: t.ID, Bytes: t.Bytes, Files: 1, Newest: t.Newest, Label: t.Name, Root: home}
		if osfs.Name == "Windows" && strings.HasPrefix(t.Rule, "d-d") { // ổ ảo của Docker trên Windows không tự nhỏ lại
			u.Root = ""
		}
		it := Item{ID: t.Rule + "|" + t.ID, Rule: t.Rule, Name: t.Name, Path: t.Path, Note: t.Note, Bytes: t.Bytes, Files: 1, Newest: t.Newest, Pick: t.Pick, Units: []scan.Unit{u}}
		for _, n := range t.Needs {
			it.Needs = append(it.Needs, "d-dcon|"+n)
		}
		f.items = append(f.items, it)
	}
	// Dịch vụ của Xcode luôn mở file này để ghi thêm, nên chỉ làm rỗng được chứ không xoá.
	if logs := f.o.Env.Vars["logs"]; logs != "" {
		p := filepath.Join(logs, "CoreSimulator", "CoreSimulator.log")
		if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() && fi.Size() >= rules.DeepLog {
			u := scan.Unit{Path: p, Tool: "log", Bytes: osfs.OnDisk(p, fi), Files: 1, Newest: osfs.Newest(fi), Root: f.o.Env.Home}
			if f.allowed("d-simlog", []scan.Unit{u}) {
				f.items = append(f.items, Item{Rule: "d-simlog", Name: "CoreSimulator.log", Path: p, Bytes: u.Bytes, Files: 1, Newest: u.Newest, Pick: true, Units: []scan.Unit{u}})
			}
		}
	}
}

// sdks là những nơi có thể có Android SDK.
func sdks(env osfs.Env) (out []string) {
	list := []string{filepath.Join(env.Local, "Android", "Sdk")}
	if lib := env.Vars["library"]; lib != "" {
		list = []string{filepath.Join(lib, "Android", "sdk")}
	}
	if !env.Sandbox {
		list = append(list, os.Getenv("ANDROID_HOME"), os.Getenv("ANDROID_SDK_ROOT"))
	}
	for _, p := range list {
		if filepath.IsAbs(p) && osfs.Exists(p) && !slices.ContainsFunc(out, func(x string) bool { return osfs.Same(x, p) }) {
			out = append(out, filepath.Clean(p))
		}
	}
	return
}

// ini đọc file cấu hình của AVD: mỗi dòng một cặp khoá=giá trị.
func ini(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	for s := bufio.NewScanner(f); s.Scan(); {
		if k, v, ok := strings.Cut(s.Text(), "="); ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

// avdHomes là mọi nơi emulator có thể để máy ảo. Phải xem hết, vì sót một máy là đề nghị xoá nhầm ảnh nó đang cần.
func avdHomes(env osfs.Env) []string {
	out := []string{filepath.Join(env.Home, ".android", "avd")}
	for _, v := range [][2]string{{"ANDROID_AVD_HOME", ""}, {"ANDROID_USER_HOME", "avd"}, {"ANDROID_EMULATOR_HOME", "avd"}, {"ANDROID_SDK_HOME", ".android/avd"}} {
		if p := os.Getenv(v[0]); !env.Sandbox && filepath.IsAbs(p) {
			p = filepath.Join(p, filepath.FromSlash(v[1]))
			if !slices.ContainsFunc(out, func(x string) bool { return osfs.Same(x, p) }) {
				out = append(out, p)
			}
		}
	}
	return out
}

type avd struct{ dir, image string } // image: phần sau SDK, như system-images/android-35/google_apis/arm64-v8a

// avds liệt kê mọi máy ảo Android, kể cả máy được dời đi nơi khác. lost là những máy hay thư mục không đọc được.
func avds(env osfs.Env) (out []avd, lost []string) {
	for i, home := range avdHomes(env) {
		es, err := os.ReadDir(home)
		if err != nil {
			if i > 0 || !os.IsNotExist(err) { // nơi được chỉ định riêng mà vắng mặt thì có thể nằm ở ổ đang rút ra
				lost = append(lost, home)
			}
			continue
		}
		for _, e := range es {
			name, is := strings.CutSuffix(e.Name(), ".ini")
			if !is || e.IsDir() {
				continue
			}
			c := ini(filepath.Join(home, e.Name()))
			dirs := []string{c["path"]} // hồ sơ người dùng dời chỗ thì path trỏ sai, và emulator dùng path.rel
			if c["path.rel"] != "" {
				dirs = append(dirs, filepath.Join(filepath.Dir(home), filepath.FromSlash(c["path.rel"])))
			}
			dirs = append(dirs, filepath.Join(home, name+".avd"))
			i := slices.IndexFunc(dirs, func(d string) bool { return filepath.IsAbs(d) && osfs.Exists(d) })
			if i < 0 { // có thể nằm ở ổ đang rút ra
				lost = append(lost, name)
				continue
			}
			img := ini(filepath.Join(dirs[i], "config.ini"))["image.sysdir.1"]
			if img == "" {
				lost = append(lost, name)
			}
			if slices.ContainsFunc(out, func(a avd) bool { return osfs.Same(a.dir, dirs[i]) }) { // hai file .ini cùng trỏ tới một máy
				continue
			}
			out = append(out, avd{filepath.Clean(dirs[i]), strings.Trim(filepath.Clean(filepath.FromSlash(strings.ReplaceAll(img, `\`, "/"))), osfs.Sep)})
		}
	}
	return
}

func (a avd) uses(image string) bool {
	return a.image != "" && a.image != "." && strings.HasSuffix(osfs.Sep+osfs.Fold(image), osfs.Fold(osfs.Sep+a.image)) // image.sysdir.1 có thể là đường dẫn đầy đủ
}

// android thêm máy ảo và ảnh hệ điều hành của emulator vào danh sách cần đo.
func (f *finder) android() {
	add := func(rule, p string) {
		if r, _ := artifact(p); r == rule && f.o.Env.On(p) && !f.o.Veiled(p) {
			at := place{drive: f.o.Env.DriveOf(p)}
			if osfs.Within(f.o.Env.Home, p) {
				at.drive = f.o.Env.Home
			}
			f.build(rule, p, p, p, at)
		}
	}
	vs, lost := avds(f.o.Env)
	for _, a := range vs {
		if slices.ContainsFunc(avdHomes(f.o.Env), func(h string) bool { return osfs.Same(filepath.Dir(a.dir), h) }) {
			add("d-avd", a.dir)
		}
	}
	if len(lost) > 0 { // không biết hết máy ảo nào dùng ảnh nào thì không đề nghị ảnh nào
		if len(sdks(f.o.Env)) > 0 {
			f.notes = append(f.notes, i18n.T("Không tìm thấy hoặc không đọc được máy ảo Android: {list}. Không biết chúng cần ảnh hệ điều hành nào, nên CleanAll không đề nghị xoá ảnh nào.", "list", strings.Join(lost, ", ")))
		}
		return
	}
	for _, s := range sdks(f.o.Env) {
		found, _ := filepath.Glob(filepath.Join(guardGlob(s), "system-images", "*", "*", "*"))
		for _, p := range found {
			add("d-sysimg", p)
		}
	}
}

func guardGlob(p string) string {
	if osfs.Sep == `\` {
		return p // Windows không cho [ đứng riêng làm ký tự thoát, và tên có [ rất hiếm
	}
	return strings.NewReplacer("*", `\*`, "?", `\?`, "[", `\[`).Replace(p)
}

// settle bỏ máy ảo và ảnh vừa dùng gần đây, rồi nối ảnh với các máy ảo phải đi cùng nó.
func (f *finder) settle() {
	vs, _ := avds(f.o.Env)
	old := func(t time.Time) bool { return f.o.Now.Sub(t) >= rules.DeepDev }
	idle, used := map[string]string{}, map[string]time.Time{} // theo thư mục AVD đã lâu không dùng: ID và lần dùng cuối
	for _, it := range f.items {
		if it.Rule == "d-avd" && old(it.Newest) {
			idle[osfs.Fold(it.Path)], used[osfs.Fold(it.Path)] = "d-avd|"+it.Units[0].Path, it.Newest
		}
	}
	f.items = slices.DeleteFunc(f.items, func(it Item) bool {
		return (it.Rule == "d-avd" || it.Rule == "d-sysimg") && !old(it.Newest)
	})
	out := f.items[:0]
next:
	for _, it := range f.items {
		switch it.Rule {
		case "d-avd":
			c := ini(filepath.Join(it.Path, "config.ini"))
			if it.Name = c["avd.ini.displayname"]; it.Name == "" {
				it.Name = strings.ReplaceAll(strings.TrimSuffix(filepath.Base(it.Path), ".avd"), "_", " ")
			}
		case "d-sysimg":
			parts := strings.Split(it.Path, osfs.Sep)
			it.Name, it.Pick = strings.Join(parts[len(parts)-3:], " "), true
			for _, a := range vs {
				if !a.uses(it.Path) || !osfs.Exists(a.dir) {
					continue
				}
				id := idle[osfs.Fold(a.dir)]
				if id == "" { // máy ảo đó vừa dùng, bị giữ lại, hoặc nằm ở nơi khác
					continue next
				}
				it.Needs, it.Pick = append(it.Needs, id), false
				if t := used[osfs.Fold(a.dir)]; t.After(it.Newest) { // bản thân ảnh chỉ đổi lúc tải về
					it.Newest = t
				}
				it.Note = i18n.T("Xoá kèm {n} máy ảo đang dùng nó", "n", len(it.Needs))
			}
		}
		out = append(out, it)
	}
	f.items = out
}

// imageFree đúng khi không còn máy ảo nào cần ảnh hệ điều hành này.
func imageFree(env osfs.Env, image string) bool {
	vs, lost := avds(env)
	return len(lost) == 0 && !slices.ContainsFunc(vs, func(a avd) bool { return a.uses(image) && osfs.Exists(a.dir) })
}

// androidPart nhận ra máy ảo và ảnh hệ điều hành của Android emulator.
func androidPart(path string) string {
	has := func(names ...string) bool {
		return !slices.ContainsFunc(names, func(n string) bool { return !osfs.Exists(filepath.Join(path, n)) })
	}
	if stem, ok := strings.CutSuffix(path, ".avd"); ok && has("config.ini") && osfs.Exists(stem+".ini") && ini(filepath.Join(path, "config.ini"))["image.sysdir.1"] != "" {
		return "d-avd"
	}
	if up := filepath.Dir(filepath.Dir(filepath.Dir(path))); filepath.Base(up) == "system-images" && has("source.properties") && (has("system.img") || has("vendor.img") || has("ramdisk.img")) {
		return "d-sysimg"
	}
	return ""
}
