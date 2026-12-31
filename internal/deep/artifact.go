package deep

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
)

// artifact cho biết path thuộc loại bản build nào và của dự án nào. Tên thôi thì chưa đủ: phải có đúng file của dự án ở cạnh.
// Lúc quét và lúc sắp xoá đều hỏi hàm này.
func artifact(path string) (rule, project string) {
	dir, name := filepath.Dir(path), strings.ToLower(filepath.Base(path))
	in := func(d string, names ...string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return osfs.Exists(filepath.Join(d, n)) })
	}
	near := func(names ...string) bool { return in(dir, names...) }
	inside := func(names ...string) bool { return in(path, names...) }
	// PyInstaller để lại build\<tên> với danh sách phân tích của nó; ứng dụng đóng gói xong nằm ở dist.
	if strings.EqualFold(filepath.Base(dir), "build") && inside("Analysis-00.toc") {
		return "d-pyi", filepath.Dir(dir)
	}
	if stem, ok := strings.CutSuffix(filepath.Base(path), ".dir"); ok && near(stem+".vcxproj") && onlyScraps(path) { // CMake sinh dự án Visual Studio
		return "d-native", dir
	}
	maven := filepath.Base(dir) == "target" && near("maven-status", "maven-archiver") && in(filepath.Dir(dir), "pom.xml")
	if r := androidPart(path); r != "" {
		return r, path
	}
	switch name {
	case "node_modules":
		if guard.NodeUnit(path) {
			return "d-node", dir
		}
	case ".next":
		if near("package.json") && inside("build-manifest.json", "BUILD_ID", "cache", "dev", "server") {
			return "d-web", dir
		}
	case ".nuxt", ".svelte-kit", ".parcel-cache", ".angular":
		if near("package.json") {
			return "d-web", dir
		}
	case "cache":
		if up := filepath.Dir(dir); strings.EqualFold(filepath.Base(dir), ".turbo") && in(up, "package.json") {
			return "d-web", up
		}
	case "obj":
		if inside("project.assets.json", "Debug", "Release", "x64", "x86") && beside(dir, ".csproj", ".fsproj", ".vbproj") {
			return "d-dotnet", dir
		}
	case ".gradle":
		if near("build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts") {
			return "d-java", dir
		}
	case "intermediates", "tmp", "kotlin", "classes":
		up := filepath.Dir(dir)
		if strings.EqualFold(filepath.Base(dir), "build") && in(up, "build.gradle", "build.gradle.kts") || name == "classes" && maven {
			return "d-java", up
		}
		if app := filepath.Dir(up); name != "classes" && strings.EqualFold(filepath.Base(up), "build") && in(app, "pubspec.yaml") { // Flutter: build\<module>\intermediates
			return "d-mobile", app
		}
	case "test-classes":
		if maven {
			return "d-java", filepath.Dir(dir)
		}
	case "debug", "release":
		if project := msvc(path); project != "" {
			return "d-native", project
		}
	case "ipch":
		for up, n := dir, 0; n < 4; up, n = filepath.Dir(up), n+1 {
			if filepath.Base(up) == ".vs" {
				return "d-native", filepath.Dir(up)
			}
		}
	case ".build":
		if near("Package.swift") {
			return "d-swift", dir
		}
	case "providers":
		if up := filepath.Dir(dir); filepath.Base(dir) == ".terraform" && in(up, ".terraform.lock.hcl") {
			return "d-terraform", up
		}
	case ".tox", ".nox":
		if near("tox.ini", "noxfile.py", "pyproject.toml", "setup.cfg") {
			return "d-python", dir
		}
	case "venv", ".venv", "env":
		if inside("pyvenv.cfg") && near("requirements.txt", "pyproject.toml", "Pipfile", "poetry.lock", "uv.lock", "setup.py") {
			return "d-python", dir
		}
	case ".mypy_cache", ".pytest_cache", ".ruff_cache":
		if inside("CACHEDIR.TAG") {
			return "d-python", dir
		}
	case "cmakefiles":
		if near("CMakeCache.txt") {
			return "d-native", dir
		}
	case "library":
		if near("Assets") && in(filepath.Join(dir, "ProjectSettings"), "ProjectVersion.txt") {
			return "d-game", dir
		}
	case "intermediate", "deriveddatacache":
		if beside(dir, ".uproject") {
			return "d-game", dir
		}
	case "pods":
		if near("Podfile.lock") {
			return "d-mobile", dir
		}
	case ".dart_tool":
		if near("pubspec.yaml") {
			return "d-mobile", dir
		}
	case "win-unpacked", "win-ia32-unpacked", "win-arm64-unpacked", "linux-unpacked", "linux-arm64-unpacked":
		if near("builder-debug.yml", "builder-effective-config.yaml") && beside(dir, ".exe", ".msi", ".appx", ".zip", ".7z", ".appimage", ".deb", ".rpm", ".snap", ".gz") {
			return "d-pack", dir
		}
	}
	return "", ""
}

// scraps là mọi loại file trung gian mà trình biên dịch Visual C++ để lại.
var scraps = []string{".obj", ".pch", ".pdb", ".ilk", ".idb", ".tlog", ".log", ".res", ".iobj", ".ipdb", ".recipe", ".lastbuildstate", ".unsuccessfulbuild", ".manifest", ".exp", ".bsc", ".sbr", ".ipch", ".ifc", ".enc", ".cache"}

// onlyScraps đúng khi cả cây chỉ có file trung gian. Có bất cứ thứ gì lạ thì đó có thể là thành phẩm duy nhất, hoặc dữ liệu của người dùng.
func onlyScraps(dir string) bool {
	return filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || !e.IsDir() && (!e.Type().IsRegular() || !slices.Contains(scraps, strings.ToLower(filepath.Ext(p))) && !strings.HasSuffix(p, ".FileListAbsolute.txt") && e.Name() != "unsuccessfulbuild") {
			return os.ErrExist
		}
		return nil
	}) == nil
}

// msvc trả về dự án Visual C++ khi path là thư mục file trung gian của nó.
func msvc(path string) string {
	es, _ := os.ReadDir(path)
	if !slices.ContainsFunc(es, func(e os.DirEntry) bool { return e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".tlog") }) {
		return ""
	}
	for up, n := filepath.Dir(path), 0; n < 3; up, n = filepath.Dir(up), n+1 {
		if beside(up, ".vcxproj") {
			if onlyScraps(path) {
				return up
			}
			return ""
		}
	}
	return ""
}

func beside(dir string, exts ...string) bool {
	es, _ := os.ReadDir(dir)
	return slices.ContainsFunc(es, func(e os.DirEntry) bool {
		return !e.IsDir() && slices.Contains(exts, strings.ToLower(filepath.Ext(e.Name())))
	})
}

// cargoParts là các thư mục trung gian trong một target của Cargo.
func cargoParts(target string) (out []string) {
	var visit func(dir string, depth int)
	visit = func(dir string, depth int) {
		es, _ := os.ReadDir(dir)
		if depth > 0 && guard.CargoProfile(dir) {
			for _, e := range es {
				if p := filepath.Join(dir, e.Name()); e.IsDir() && guard.CargoUnit(p) {
					out = append(out, p)
				}
			}
			return
		}
		for _, e := range es {
			if e.IsDir() && depth < 3 {
				visit(filepath.Join(dir, e.Name()), depth+1)
			}
		}
	}
	visit(target, 0)
	return
}
