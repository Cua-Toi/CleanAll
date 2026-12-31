package deep

import (
	"archive/zip"
	"bytes"
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
	"cleanall/internal/rules"
	"cleanall/internal/scan"
)

const mb = 1 << 20

type world struct {
	t   *testing.T
	env osfs.Env
	o   scan.Options
}

// Thế giới giả ở 400 ngày sau: mọi thứ vừa tạo đều đã cũ, vì không ai đặt lùi được ctime trên macOS.
func newWorld(t *testing.T, excl ...string) *world {
	env := osfs.SandboxEnv(t.TempDir())
	os.MkdirAll(filepath.Join(env.SystemDrive, "Drives", "D"), 0o755)
	env = env.With(nil)
	for i, e := range excl {
		excl[i] = filepath.Join(env.Home, filepath.FromSlash(e))
	}
	return &world{t, env, scan.Options{Env: env, Guard: guard.New(env, excl), Now: time.Now().AddDate(0, 0, 400)}}
}

// at: đường dẫn bắt đầu bằng "D:" nằm ở ổ thứ hai, còn lại nằm trong thư mục cá nhân.
func (w *world) at(p string) string {
	p = filepath.FromSlash(p)
	if rest, ok := strings.CutPrefix(p, "D:"); ok {
		return filepath.Join(w.env.Drives[1], rest)
	}
	return filepath.Join(w.env.Home, p)
}

func (w *world) put(p string, b []byte) string {
	w.t.Helper()
	p = w.at(p)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *world) touch(ps ...string) {
	for _, p := range ps {
		w.put(p, nil)
	}
}

// sparse tạo file lớn mà không tốn chỗ thật.
func (w *world) sparse(p string, n int64) string {
	p = w.put(p, nil)
	if err := os.Truncate(p, n); err != nil {
		w.t.Fatal(err)
	}
	return p
}

// large tạo file thật sự chiếm chỗ: trên macOS, file kéo dài bằng Truncate là file thưa.
func (w *world) large(p string, n int64) string {
	if osfs.Name == "Windows" {
		return w.sparse(p, n)
	}
	p = w.put(p, nil)
	f, err := os.Create(p)
	if err != nil {
		w.t.Fatal(err)
	}
	defer f.Close()
	for b := make([]byte, 8*mb); n > 0; n -= int64(len(b)) {
		if _, err := f.Write(b[:min(n, int64(len(b)))]); err != nil {
			w.t.Fatal(err)
		}
	}
	return p
}

func noise(seed, n int) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(int64(seed))).Read(b)
	return b
}

func (w *world) run() []Item {
	return Run(context.Background(), w.o, &Progress{}).Items
}

func find(items []Item, path string) *Item {
	for i := range items {
		if slices.ContainsFunc(items[i].Units, func(u scan.Unit) bool { return u.Path == path }) {
			return &items[i]
		}
	}
	return nil
}

func (w *world) want(items []Item, rule string, paths ...string) {
	w.t.Helper()
	for _, p := range paths {
		it := find(items, w.at(p))
		switch {
		case rule == "" && it != nil:
			w.t.Errorf("%s không được đề nghị, nhưng %s nhận", p, it.Rule)
		case rule != "" && it == nil:
			w.t.Errorf("%s bị bỏ sót, muốn %s", p, rule)
		case rule != "" && it.Rule != rule:
			w.t.Errorf("%s: %s, muốn %s", p, it.Rule, rule)
		}
	}
}

func TestBuilds(t *testing.T) {
	w := newWorld(t)
	big := noise(1, 2*mb)
	real := map[string][]string{ // đơn vị → những gì phải có cạnh nó
		"D:/a/rs/target/debug/deps":                         {"D:/a/rs/target/CACHEDIR.TAG", "D:/a/rs/target/.rustc_info.json", "D:/a/rs/target/debug/.fingerprint/x"},
		"D:/a/rs2/target/release/build":                     {"D:/a/rs2/target/CACHEDIR.TAG", "D:/a/rs2/target/.rustc_info.json", "D:/a/rs2/target/release/.cargo-lock"}, // Cargo 1.100
		"D:/a/rs3/target/x86_64-pc-windows-msvc/debug/deps": {"D:/a/rs3/target/CACHEDIR.TAG", "D:/a/rs3/target/.rustc_info.json", "D:/a/rs3/target/x86_64-pc-windows-msvc/debug/.fingerprint/x"},
		"Documents/web/node_modules":                        {"Documents/web/package.json", "Documents/web/package-lock.json"},
		"D:/next/.next":                                     {"D:/next/package.json", "D:/next/.next/BUILD_ID"},
		"D:/turbo/.turbo/cache":                             {"D:/turbo/package.json"},
		"D:/net/obj":                                        {"D:/net/App.csproj", "D:/net/obj/project.assets.json"},
		"D:/gradle/.gradle":                                 {"D:/gradle/build.gradle.kts"},
		"D:/gradle/app/build/intermediates":                 {"D:/gradle/app/build.gradle"},
		"D:/py/.venv":                                       {"D:/py/pyproject.toml", "D:/py/.venv/pyvenv.cfg"},
		"D:/py2/venv":                                       {"D:/py2/requirements.txt", "D:/py2/venv/pyvenv.cfg"},
		"D:/pyi/build/App":                                  {"D:/pyi/build/App/Analysis-00.toc"},
		"D:/c/out/CMakeFiles":                               {"D:/c/out/CMakeCache.txt"},
		"D:/unity/Library":                                  {"D:/unity/Assets/a", "D:/unity/ProjectSettings/ProjectVersion.txt"},
		"D:/ue/Intermediate":                                {"D:/ue/G.uproject"},
		"D:/ios/Pods":                                       {"D:/ios/Podfile.lock"},
		"D:/dart/.dart_tool":                                {"D:/dart/pubspec.yaml"},
		"D:/el/dist/win-unpacked":                           {"D:/el/dist/builder-debug.yml", "D:/el/dist/El Setup.exe"},
		"D:/ws/packages/a/node_modules":                     {"D:/ws/packages/a/package.json", "D:/ws/package.json"},
		"D:/target/debug/deps":                              {"D:/target/CACHEDIR.TAG", "D:/target/.rustc_info.json", "D:/target/debug/.cargo-lock"},
		"D:/mvn/target/classes":                             {"D:/mvn/pom.xml", "D:/mvn/target/maven-status/x"},
		"D:/fl/build/app/intermediates":                     {"D:/fl/pubspec.yaml"},
		"D:/sw/.build":                                      {"D:/sw/Package.swift"},
		"D:/tf/.terraform/providers":                        {"D:/tf/.terraform.lock.hcl", "D:/tf/main.tf"},
		"D:/tox/.tox":                                       {"D:/tox/tox.ini"},
		"D:/vc/x64/Debug":                                   {"D:/vc/a.vcxproj", "D:/vc/x64/Debug/a.tlog/x.tlog"},
		"D:/cm/a.dir":                                       {"D:/cm/a.vcxproj"},
		"D:/vs/.vs/a/v17/ipch":                              {"D:/vs/a.sln"},
		"D:/oldnet/obj":                                     {"D:/oldnet/a.csproj", "D:/oldnet/obj/Debug/x"},
	}
	rule := map[string]string{"rs": "d-rust", "rs2": "d-rust", "rs3": "d-rust", "web": "d-node", "next": "d-web", "turbo": "d-web", "net": "d-dotnet", "gradle": "d-java",
		"py": "d-python", "py2": "d-python", "pyi": "d-pyi", "c": "d-native", "unity": "d-game", "ue": "d-game", "ios": "d-mobile", "dart": "d-mobile", "el": "d-pack", "ws": "d-node", "target": "d-rust",
		"mvn": "d-java", "fl": "d-mobile", "sw": "d-swift", "tf": "d-terraform", "tox": "d-python", "vc": "d-native", "cm": "d-native", "vs": "d-native", "oldnet": "d-dotnet"}
	for unit, need := range real {
		w.put(unit+"/sub/x.obj", big)
		w.touch(need...)
	}
	// Cùng tên nhưng thiếu bằng chứng: có thể là dữ liệu của người dùng.
	fake := []string{"D:/f/target/debug/deps", "D:/f1/node_modules", "D:/f2/.next", "D:/f3/obj", "D:/f4/venv", "D:/f5/CMakeFiles", "D:/f6/Library", "D:/f7/Intermediate",
		"D:/f8/Pods", "D:/f9/win-unpacked", "D:/f10/build/App", "D:/f11/build/intermediates", "node_modules",
		"D:/f12/dist/win-unpacked", "D:/f13/x64/Debug", "D:/f14/target/classes", "D:/f15/packages/a/node_modules", "D:/f16/Release"}
	for i, p := range fake {
		w.put(p+"/sub/x", noise(100+i, 2*mb))
	}
	w.put("D:/ws/pnpm-lock.yaml", []byte("importers:\n\n  .:\n    x\n\n  packages/a:\n    x\n"))
	w.put("D:/f15/package-lock.json", []byte(`{"packages": {"packages/b": {}}}`))                                                                                                                                                                                      // a không thuộc workspace
	w.touch("D:/f12/dist/builder-debug.yml", "D:/f13/a.vcxproj", "D:/f13/x64/Debug/a.tlog/x.tlog", "D:/f13/x64/Debug/AppX/a.exe", "D:/f16/a.vcxproj", "D:/f16/Release/a.tlog/x.tlog", "D:/f16/Release/Synth.vst3", "D:/f14/pom.xml", "D:/f15/packages/a/package.json") // f12, f13: thành phẩm duy nhất nằm trong đó
	w.touch("D:/f1/package.json", "package.json", "package-lock.json")                                                                                                                                                                                                 // f1 không có file khoá; node_modules ngay trong thư mục cá nhân không thuộc dự án nào
	// Cả một dự án nằm trong thư mục công cụ, chỉ worktree của git mới tính.
	w.touch(".tool/x/package.json", ".tool/x/package-lock.json", ".tool/wt/.git", ".tool/wt/package.json", ".tool/wt/package-lock.json")
	w.put(".tool/x/node_modules/x", big)
	w.put(".tool/wt/node_modules/x", big)

	items := w.run()
	for unit := range real {
		parts := strings.Split(unit, "/")
		name := parts[1]
		if name == "a" {
			name = parts[2]
		}
		w.want(items, rule[name], unit)
	}
	w.want(items, "", fake...)
	w.want(items, "", ".tool/x/node_modules")
	w.want(items, "d-node", ".tool/wt/node_modules")
	for _, it := range items {
		r, _ := rules.ByID(it.Rule)
		for _, u := range it.Units {
			if err := Verify(context.Background(), w.env, r, u); err != nil {
				t.Errorf("%s: %v", u.Path, err)
			}
			if it.Pick {
				t.Errorf("%s: bản build không được tự gợi ý", u.Path)
			}
		}
	}
	// Mất bằng chứng sau lúc quét thì không xoá nữa.
	os.Remove(w.at("D:/ios/Podfile.lock"))
	r, _ := rules.ByID("d-mobile")
	if Verify(context.Background(), w.env, r, scan.Unit{Path: w.at("D:/ios/Pods")}) == nil {
		t.Error("Podfile.lock đã mất mà vẫn cho xoá Pods")
	}
}

func TestSetups(t *testing.T) {
	w := newWorld(t)
	b := noise(2, 6*mb)
	w.put("Downloads/ChromeSetup.exe", b)
	w.put("Downloads/driver.msi", noise(3, 6*mb))
	w.put("Downloads/Game_Full_10.exe", noise(4, 6*mb)) // không có chữ setup, nhận ra nhờ nội dung
	for _, n := range []string{"1", "2", "3a"} {
		w.put("Downloads/ChromeSetup-"+n+".bin", noise(5, 2*mb))
	}
	w.put("Downloads/khac-1.bin", noise(6, 2*mb))
	w.put("Downloads/putty.exe", noise(7, 6*mb)) // chương trình chạy ngay, không phải bộ cài
	w.put("Downloads/ToolSetupPortable.exe", noise(8, 6*mb))
	w.put("Downloads/App.pkg", noise(9, 6*mb)) // không phải gói xar
	w.put("Downloads/Mac.pkg", append([]byte("xar!"), noise(10, 6*mb)...))
	w.put("Downloads/tiny-setup.exe", noise(11, 2*mb))
	// Phần mềm đã cài ở ổ khác: setup.exe của nó là để sửa hay gỡ.
	w.put("D:/App/unins000.exe", noise(12, 2*mb))
	w.put("D:/App/setup.exe", noise(13, 6*mb))
	w.put("D:/App/data/big-setup.exe", noise(14, 6*mb))
	for _, v := range []string{"1.0.9", "1.0.10", "1.0.2"} {
		w.put("D:/proj/dist/App-Setup-"+v+".exe", noise(15, 2*mb))
		w.put("D:/proj/dist/App-"+v+"-x64.zip", noise(16, 2*mb))
		w.put("D:/kho/Sach-"+v+".zip", noise(17, 2*mb))
	}
	w.touch("D:/proj/package.json")

	items := w.run()
	w.want(items, "d-setup", "Downloads/ChromeSetup.exe", "Downloads/driver.msi", "Downloads/ChromeSetup-1.bin", "Downloads/ChromeSetup-3a.bin", "Downloads/Mac.pkg", "D:/proj/dist/App-Setup-1.0.2.exe", "D:/proj/dist/App-Setup-1.0.9.exe")
	w.want(items, "", "Downloads/khac-1.bin", "Downloads/putty.exe", "Downloads/ToolSetupPortable.exe", "Downloads/App.pkg", "Downloads/tiny-setup.exe", "D:/App/setup.exe", "D:/App/data/big-setup.exe", "Downloads/Game_Full_10.exe")
	w.want(items, "d-old", "D:/proj/dist/App-1.0.2-x64.zip", "D:/proj/dist/App-1.0.9-x64.zip")
	w.want(items, "", "D:/proj/dist/App-1.0.10-x64.zip", "D:/proj/dist/App-Setup-1.0.10.exe")
	if it := find(items, w.at("Downloads/ChromeSetup.exe")); it == nil || it.Count != 4 || it.Bytes != 12*mb || it.Pick {
		t.Errorf("%+v", it)
	}
	if it := find(items, w.at("D:/proj/dist/App-Setup-1.0.9.exe")); it == nil || it.Newer != "1.0.10" || !it.Pick {
		t.Errorf("%+v", it)
	}
	if it := find(items, w.at("D:/kho/Sach-1.0.2.zip")); it != nil && it.Rule == "d-old" {
		t.Error("ngoài dự án thì file nén có số không phải bản phát hành")
	}
}

func TestSetupMarks(t *testing.T) {
	exe, err := os.ReadFile(os.Args[0])
	if err != nil || !bytes.HasPrefix(exe, []byte("MZ")) {
		t.Skip("cần một file .exe thật")
	}
	p := filepath.Join(t.TempDir(), "x.exe")
	os.WriteFile(p, exe, 0o644)
	if madeBySetupTool(p) {
		t.Error("chương trình thường bị coi là bộ cài")
	}
	i := bytes.Index(exe, []byte(".pdata\x00\x00"))
	if i < 0 {
		t.Skip("không có mục để đổi tên")
	}
	copy(exe[i:], ".wixburn")
	os.WriteFile(p, exe, 0o644)
	if !madeBySetupTool(p) {
		t.Error("không nhận ra bộ cài WiX")
	}
}

func (w *world) zip(p string, files map[string][]byte) string {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for n, c := range files {
		f, _ := z.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Store})
		f.Write(c)
	}
	z.Close()
	return w.put(p, b.Bytes())
}

func TestUnzipped(t *testing.T) {
	w := newWorld(t)
	x, y := noise(20, mb), noise(21, mb)
	w.zip("Downloads/a.zip", map[string][]byte{"x.dat": x, "sub/y.dat": y}) // giải nén vào thư mục cùng tên
	w.put("Downloads/a/x.dat", x)
	keep := w.put("Downloads/a/sub/y.dat", y)
	w.zip("Downloads/b.zip", map[string][]byte{"b/x.dat": noise(22, 2*mb)}) // giải nén tại chỗ
	w.put("Downloads/b/x.dat", noise(22, 2*mb))
	w.zip("Downloads/thieu.zip", map[string][]byte{"x.dat": x, "y.dat": y})
	w.put("Downloads/thieu/x.dat", x)
	w.zip("Downloads/khac.zip", map[string][]byte{"x.dat": x})
	w.put("Downloads/khac/x.dat", x[:mb-1])
	w.zip("Downloads/doc.zip", map[string][]byte{"../../x.dat": x})
	w.put("Downloads/hong.zip", noise(23, 2*mb))
	items := w.run()
	w.want(items, "d-zip", "Downloads/a.zip", "Downloads/b.zip")
	w.want(items, "", "Downloads/thieu.zip", "Downloads/khac.zip", "Downloads/doc.zip", "Downloads/hong.zip")
	it := find(items, w.at("Downloads/a.zip"))
	if it == nil || !it.Pick || it.Where != w.at("Downloads/a") {
		t.Fatalf("%+v", it)
	}
	r, _ := rules.ByID("d-zip")
	os.Remove(keep)
	if Verify(context.Background(), w.env, r, it.Units[0]) == nil {
		t.Error("phần đã giải nén vừa mất một file mà vẫn cho xoá file nén")
	}
}

func TestTwins(t *testing.T) {
	w := newWorld(t, "Pictures/giu")
	a, b, c, d := noise(30, 3*mb), noise(31, 2*mb), noise(32, 2*mb), noise(33, 2*mb)
	w.put("Pictures/anh.raw", a)
	w.put("Downloads/anh (1).raw", a)
	w.put("D:/x/anh.raw", a)
	near := slices.Clone(a)
	near[mb+7]++ // ba mẫu ở đầu, giữa, cuối vẫn giống hệt
	w.put("D:/x/gan-giong.raw", near)
	w.put("Pictures/giu/b.raw", b)
	w.put("Pictures/b.raw", b)
	w.put("D:/Backup/c.raw", c)
	w.put("Downloads/c.raw", c)
	w.put("D:/code/go.mod", nil)
	w.put("D:/code/data.raw", d)
	w.put("Pictures/d.raw", d)
	w.put("D:/p/a.dll", noise(34, 2*mb))
	w.put("D:/q/a.dll", noise(34, 2*mb))
	w.put("D:/prof/Local State", nil)
	w.put("D:/prof/Default/cache", noise(35, 2*mb))
	w.put("D:/prof2/Local State", nil)
	w.put("D:/prof2/Default/cache", noise(35, 2*mb))
	h := w.put("D:/h/goc.raw", noise(36, 2*mb))
	if err := os.Link(h, w.at("D:/h/ten-hai.raw")); err != nil {
		t.Fatal(err)
	}
	items := w.run()
	w.want(items, "d-dup", "Pictures/anh.raw", "Downloads/anh (1).raw", "D:/x/anh.raw", "Pictures/giu/b.raw", "Pictures/b.raw", "D:/Backup/c.raw", "Downloads/c.raw")
	w.want(items, "", "D:/x/gan-giong.raw", "D:/code/data.raw", "Pictures/d.raw", "D:/p/a.dll", "D:/prof/Default/cache", "D:/h/goc.raw", "D:/h/ten-hai.raw")
	keep := map[string]string{}
	for _, it := range items {
		if it.Keep {
			if keep[it.Group] != "" {
				t.Error("hai bản cùng được giữ trong một nhóm")
			}
			keep[it.Group] = it.Path
		}
	}
	copyOf := find(items, w.at("Downloads/anh (1).raw"))
	if !copyOf.Pick || copyOf.Keep || find(items, w.at("D:/x/anh.raw")).Pick {
		t.Errorf("chỉ bản ở Tải xuống mới được gợi ý: %+v", copyOf)
	}
	if l := find(items, w.at("Pictures/giu/b.raw")); !l.Locked || !l.Keep || l.Pick {
		t.Errorf("bản trong thư mục luôn giữ lại phải là bản được giữ: %+v", l)
	}
	if find(items, w.at("Downloads/c.raw")).Pick {
		t.Error("có bản sao lưu thì không gợi ý")
	}
	// Bản được giữ đổi nội dung, biến mất, hay chính là file sắp xoá: đều phải từ chối.
	r, _ := rules.ByID("d-dup")
	ctx, u := context.Background(), copyOf.Units[0]
	check := func(want bool, what string) {
		t.Helper()
		if got := Verify(ctx, w.env, r, u) == nil; got != want {
			t.Errorf("%s: %v", what, got)
		}
	}
	check(false, "chưa biết giữ bản nào")
	u.Keep = u.Path
	check(false, "bản giữ chính là nó")
	u.Keep = w.at("Pictures/anh.raw")
	check(true, "bình thường")
	os.WriteFile(u.Keep, near, 0o644)
	check(false, "bản giữ vừa đổi một byte")
	os.WriteFile(u.Keep, a[:mb], 0o644)
	check(false, "bản giữ ngắn hơn")
	os.Remove(u.Keep)
	check(false, "bản giữ đã mất")
	os.Link(u.Path, u.Keep)
	check(false, "bản giữ là tên khác của chính nó")
}

func TestPrune(t *testing.T) {
	w := newWorld(t)
	a := noise(40, 2*mb)
	w.put("Pictures/a.raw", a)
	w.put("Downloads/a.raw", a)
	w.put("D:/a.raw", a)
	items := w.run()
	os.Remove(w.at("Pictures/a.raw"))
	items = Prune(w.env, items)
	if len(items) != 2 || items[0].Keep == items[1].Keep {
		t.Fatalf("%+v", items)
	}
	os.Remove(items[0].Path)
	if items = Prune(w.env, items); len(items) != 0 {
		t.Errorf("còn một bản thì không gọi là trùng nữa: %+v", items)
	}
}

func TestLoose(t *testing.T) {
	w := newWorld(t)
	w.large("Videos/phim.mkv", 600*mb)
	w.sparse("Videos/nho.mkv", 400*mb)
	w.sparse("D:/game/data.pak", 603*mb)
	w.put("D:/game/game.exe", noise(50, mb))
	w.touch("D:/game/a.dll", "D:/game/b.dll")
	w.sparse(".tool/logs/x.log", 20*mb)
	w.sparse(".tool/logs/model.bin", 602*mb)
	w.sparse("D:/srv/x.log.3", 21*mb)
	w.sparse("D:/srv/nho.log", 5*mb)
	w.sparse("Downloads/phim.mkv.crdownload", 20*mb)
	fresh := w.sparse("Downloads/dang-tai.crdownload", 20*mb)
	later := w.o.Now.Add(-time.Hour)
	os.Chtimes(fresh, later, later)
	new := w.sparse("Videos/moi.mkv", 601*mb)
	os.Chtimes(new, later, later)
	items := w.run()
	w.want(items, "d-big", "Videos/phim.mkv")
	w.want(items, "d-log", ".tool/logs/x.log", "D:/srv/x.log.3")
	w.want(items, "d-part", "Downloads/phim.mkv.crdownload")
	w.want(items, "", "Videos/nho.mkv", "D:/game/data.pak", ".tool/logs/model.bin", "D:/srv/nho.log", "Downloads/dang-tai.crdownload", "Videos/moi.mkv")
	for _, it := range items {
		if it.Pick {
			t.Errorf("%s không được tự gợi ý", it.Path)
		}
	}
}

func TestLimits(t *testing.T) {
	w := newWorld(t)
	b := noise(60, 6*mb)
	w.put(".git/a-setup.exe", b)
	w.put("D:/OneDrive/b-setup.exe", b)
	out := w.put("D:/that/c-setup.exe", b)
	if err := os.Symlink(filepath.Dir(out), w.at("lien-ket")); err != nil {
		t.Log("không tạo được liên kết:", err)
	}
	items := w.run()
	w.want(items, "", ".git/a-setup.exe", "D:/OneDrive/b-setup.exe", "lien-ket/c-setup.exe")
	w.want(items, "d-setup", "D:/that/c-setup.exe")

	w.o.Env = w.env.With([]string{w.env.Drives[1]})
	w.o.Guard = guard.New(w.o.Env, nil)
	w.want(w.run(), "", "D:/that/c-setup.exe")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := Run(ctx, w.o, &Progress{}); !r.Part {
		t.Error("bị dừng mà không nói là còn thiếu")
	}
}

// Các ca mà bản duyệt đầu tiên gợi ý nhầm.
func TestNotRedundant(t *testing.T) {
	w := newWorld(t)
	b := noise(70, 2*mb)
	w.touch("D:/p/package.json")
	pairs := []string{"D:/p/dist/report 30.12.2024.zip", "D:/p/dist/report 05.01.2025.zip", "D:/p/dist/dump-2024.01.05.sql.gz", "D:/p/dist/dump-2024.02.05.sql.gz",
		"D:/p/dist/tool-cuda11.8.zip", "D:/p/dist/tool-cuda12.1.zip", "D:/p/offline-cache/ts-4.9.5.tgz", "D:/p/offline-cache/ts-5.0.1.tgz",
		"D:/p/dist/bao-cao 30.12.24.zip", "D:/p/dist/bao-cao 05.01.25.zip", "D:/p/dist/ngay 5.2.25.zip", "D:/p/dist/ngay 6.1.25.zip", "D:/p/dist/db-2024.11.sql.gz", "D:/p/dist/db-2024.12.sql.gz",
		"D:/p/dist/app-ubuntu-20.04.deb", "D:/p/dist/app-ubuntu-22.04.deb", "D:/p/dist/tool-python-3.8.zip", "D:/p/dist/tool-python-3.12.zip", "D:/p/dist/x-win-8.1.zip", "D:/p/dist/x-win-10.0.zip"}
	for _, p := range pairs {
		w.put(p, b)
	}
	w.want(w.run(), "", pairs...)

	w = newWorld(t)
	six := func(i int) []byte { return noise(i, 6*mb) }
	w.put("Pictures/Album 2023.05.iso", six(71))
	w.put("Pictures/Album 2023.06.iso", six(72))
	w.put("Pictures/Photos 1.1.dmg", six(76))
	w.put("Pictures/Photos 1.2.dmg", six(77))
	w.put("Pictures/Phim (2019).mkv", six(73))
	w.put("Videos/Phim.mkv", six(73))
	w.put("Pictures/Ha Noi/IMG (1).raw", six(74)) // xếp vào album khác thì là chủ ý
	w.put("Pictures/IMG.raw", six(74))
	w.put("Pictures/B.raw", six(75))
	w.put("Pictures/B - Copy.raw", six(75))
	w.put("D:/FileHistory/a/IMG (2024_05_01 10_20_30 UTC).raw", six(74))
	items := w.run()
	for _, it := range items {
		if it.Pick != (it.Name == "B - Copy.raw") {
			t.Errorf("%s: gợi ý=%v", it.Path, it.Pick)
		}
	}
	w.want(items, "", "D:/FileHistory/a/IMG (2024_05_01 10_20_30 UTC).raw")
}

func TestExtractedContents(t *testing.T) {
	w := newWorld(t)
	x := noise(80, 2*mb)
	w.zip("Downloads/db.zip", map[string][]byte{"db.sqlite": x})
	edited := slices.Clone(x)
	edited[mb]++
	w.put("Downloads/db/db.sqlite", edited)
	w.zip("Downloads/hoa.zip", map[string][]byte{"R.dat": x, "r.dat": x})
	w.put("Downloads/hoa/R.dat", x)
	w.zip("Downloads/mac.zip", map[string][]byte{"m.dat": x, "__MACOSX/._m.dat": noise(81, 10)})
	w.put("Downloads/mac/m.dat", x)
	items := w.run()
	w.want(items, "", "Downloads/db.zip", "Downloads/hoa.zip")
	w.want(items, "d-zip", "Downloads/mac.zip")
}

func TestDatabaseLogs(t *testing.T) {
	w := newWorld(t)
	data := []string{"D:/kafka/00000000000000000000.log", "D:/ora/REDO01.LOG", "D:/ldb/000123.log", "D:/ese/x.log", "D:/ora2/expdp.dmp", "D:/o3/O1_MF_1_GH2XK_.LOG", "D:/ONLINELOG/abc.log"}
	for _, p := range data {
		w.sparse(p, 20*mb)
	}
	w.touch("D:/kafka/00000000000000000000.index", "D:/ldb/CURRENT", "D:/ldb/MANIFEST-1", "D:/ese/a.edb")
	w.put("D:/crash/a.dmp", append([]byte("MDMP"), noise(82, 11*mb)...))
	w.sparse("D:/srv/20240105.log", 20*mb)
	items := w.run()
	w.want(items, "", data...)
	w.want(items, "d-log", "D:/crash/a.dmp", "D:/srv/20240105.log")
}

func TestInstalledSoftware(t *testing.T) {
	w := newWorld(t)
	w.touch("D:/g/Game.exe", "D:/g/Engine/x", "D:/g2/Game.exe", "D:/g2/Game_Data/x")
	w.sparse("D:/g/Game/Content/a.pak", 600*mb)
	w.put("D:/g/Engine/Extras/UE4PrereqSetup_x64.exe", noise(90, 6*mb))
	w.touch("D:/g3/Launcher.exe", "D:/g3/.build.info")
	w.sparse("D:/g3/Data/data/data.000", 603*mb)
	w.sparse("D:/g2/Game_Data/a.resS", 601*mb)
	w.sparse("Videos/x.imovielibrary/a.mov", 602*mb)
	w.put("D:/Downloads/a-setup.exe", noise(91, 6*mb)) // một .dll lạc vào không biến thư mục tải về thành phần mềm
	w.touch("D:/Downloads/x.dll", "D:/Downloads/putty.exe")
	w.put("D:/Kho/b-setup.exe", noise(92, 6*mb))
	w.touch("D:/Kho/x.dll")
	items := w.run()
	w.want(items, "", "D:/g/Game/Content/a.pak", "D:/g/Engine/Extras/UE4PrereqSetup_x64.exe", "D:/g2/Game_Data/a.resS", "D:/g3/Data/data/data.000", "Videos/x.imovielibrary/a.mov")
	w.want(items, "d-setup", "D:/Downloads/a-setup.exe", "D:/Kho/b-setup.exe")
}

// Bản được giữ bị thay bằng liên kết trỏ về chính file sắp xoá.
func TestKeptCopyBecomesLink(t *testing.T) {
	w := newWorld(t)
	a := w.put("Pictures/a.raw", noise(95, 2*mb))
	b := w.at("Pictures/b.raw")
	if err := os.Symlink(a, b); err != nil {
		t.Skip("máy không cho tạo symlink:", err)
	}
	if identical(context.Background(), a, b) {
		t.Error("liên kết bị coi là một bản sao")
	}
}

// Nhiều ổ cùng so nội dung một lúc: từng làm Go dừng cả ứng dụng vì đọc và ghi chung một map.
func TestManyDrives(t *testing.T) {
	w := newWorld(t)
	for i := range 12 {
		os.MkdirAll(filepath.Join(w.env.SystemDrive, "Drives", string(rune('E'+i))), 0o755)
	}
	w.env = w.env.With(nil)
	var us []scan.Unit
	for i, d := range w.env.Drives {
		p := filepath.Join(d, "x.raw")
		os.WriteFile(p, noise(1, 1000), 0o644)
		us = append(us, scan.Unit{Path: p, Bytes: 1000, Root: d})
		_ = i
	}
	for range 100 {
		if g := findTwins(context.Background(), w.env, us, &Progress{}); len(g) != 1 || len(g[0].units) != len(us) {
			t.Fatal(g)
		}
	}
}

func TestReleaseNames(t *testing.T) {
	for name, want := range map[string]bool{
		"App-win-1.0.1.zip": true, "App-1.0.6-x64.zip": true, "report-5.2.25.zip": false, "mod-1.19.2-1.0.zip": false, "a-0.1.15.zip": true, "x 05.01.25.zip": false, "cuda11.8.zip": false,
	} {
		if _, ok := releaseOf(name, false); ok != want {
			t.Errorf("%s: %v", name, ok)
		}
	}
	for name, want := range map[string]bool{
		"El Setup 1.9.12.exe": true, "Tool Setup 2.3.1.exe": true, "7-Zip-24.08-setup.exe": true, "python-3.12.1-amd64.exe": true, "Setup 05.01.2025.exe": false, "Setup 05.01.25.exe": false,
	} {
		if _, ok := releaseOf(name, true); ok != want {
			t.Errorf("%s: %v", name, ok)
		}
	}
}
