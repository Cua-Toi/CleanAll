package deep

import (
	"archive/zip"
	"bytes"
	"context"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"debug/pe"

	"cleanall/internal/osfs"
	"cleanall/internal/scan"
)

var (
	packages = []string{".msi", ".msix", ".msixbundle", ".appx", ".appxbundle", ".iso", ".dmg", ".pkg", ".xip"}
	archives = []string{".zip", ".7z", ".rar", ".gz", ".tgz", ".xz", ".zst", ".appimage", ".deb", ".rpm", ".apk", ".aab"}
	partials = []string{".crdownload", ".part", ".partial", ".opdownload"}

	setupName = regexp.MustCompile(`(?i)setup|install`)
	notSetup  = regexp.MustCompile(`(?i)unins|portable`)
	logName   = regexp.MustCompile(`(?i)\.(?:log(?:\.\d+)?|dmp|mdmp|hprof)$`)
	// Nhật ký giao dịch của Kafka, LevelDB, Oracle, Windows ESE: xoá là hỏng dữ liệu. 20240105.log thì chỉ là nhật ký theo ngày.
	journal = regexp.MustCompile(`(?i)^(?:\d{1,7}|\d{9,}|redo.*|o1_mf_.*|edb.*|.*journal.*)\.log`)
	tables  = []string{".index", ".timeindex", ".ctl", ".dbf", ".ibd", ".frm", ".mdf", ".ldf", ".edb", ".jrs", ".chk", ".sst", ".ldb", ".wt"}
	dated   = regexp.MustCompile(`^(?:\d{1,2}\.\d{1,2}\.(?:19|20)\d\d|(?:19|20)\d\d\.(?:0\d|1[0-2]$|\d\d\.\d\d).*|\d\d\.\d\d\.\d\d)$`)
	padded  = regexp.MustCompile(`(?:^|\.)0\d(?:\.|$)`)
	day     = regexp.MustCompile(`^(?:[1-9]|[12]\d|3[01])\.(?:[1-9]|1[0-2])\.[12]\d$`) // 5.2.25 trong tên file nén thì nhiều khả năng là ngày
	more    = regexp.MustCompile(`\d\.\d`)
	// Số đứng sau những tên này là phiên bản của thứ khác. Riêng hệ điều hành thì "App-win-1.0.1" vẫn là phiên bản của App.
	target  = regexp.MustCompile(`[-_ .+](?:ubuntu|debian|fedora|centos|rhel|alpine|python|py|cp|node|nodejs|net|dotnet|netcoreapp|netstandard|cuda|cu|rocm|jdk|jre|java|php|ruby|qt|vs|msvc|gcc|glibc|manylinux|scala|mc|minecraft|electron|postgres|pg)[-_ .]*v?$`)
	system  = regexp.MustCompile(`[-_ .+](?:windows|win|macos|osx|mac|android|ios)[-_ .]*v?$`)
	version = regexp.MustCompile(`^(.*?)(\d+(?:\.\d+){1,3})(.*)$`)
	// Mảnh của một phần mềm: phần mềm nào cũng cần bản của riêng nó.
	pieces = []string{".dll", ".pyd", ".so", ".dylib", ".node", ".sys", ".ocx", ".jar", ".asar", ".pak", ".wasm"}

	parts = regexp.MustCompile(`(?i)^(.+)-\d+[a-z]?\.bin$`)
)

// isSetup đúng khi file .exe là bộ cài: hoặc tên nói vậy, hoặc bên trong có dấu của công cụ làm bộ cài.
func isSetup(path string) bool {
	name := filepath.Base(path)
	return !notSetup.MatchString(name) && (setupName.MatchString(name) || madeBySetupTool(path))
}

// isPackage: PyInstaller cũng đặt đuôi .pkg cho file trung gian của nó, còn gói cài của macOS luôn là một file xar.
func isPackage(path, ext string) bool {
	if !slices.Contains(packages, ext) {
		return false
	}
	if ext != ".pkg" && ext != ".xip" {
		return true
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 4)
	_, err = io.ReadFull(f, b)
	return err == nil && string(b) == "xar!"
}

func wide(s string) []byte {
	var b []byte
	for _, c := range utf16.Encode([]rune(s)) {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}

var marks = [][]byte{[]byte("Nullsoft.NSIS"), []byte("JR.Inno.Setup"), wide("Inno Setup"), wide("InstallShield"), []byte("InstallShield"), []byte("WixBundle"), wide("WixBundle")}

func madeBySetupTool(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	x, err := pe.NewFile(f)
	if err != nil {
		return false
	}
	if x.Section(".wixburn") != nil {
		return true
	}
	rc := x.Section(".rsrc")
	if rc == nil {
		return false
	}
	b, _ := io.ReadAll(io.LimitReader(rc.Open(), 8<<20))
	return slices.ContainsFunc(marks, func(m []byte) bool { return bytes.Contains(b, m) })
}

// extracted đúng khi mọi file trong zip đều đã có ở cạnh nó với đúng nội dung. Cùng dung lượng thôi thì chưa đủ:
// một file cơ sở dữ liệu bị sửa tại chỗ vẫn giữ nguyên cỡ, và bản gốc duy nhất nằm trong zip.
func extracted(ctx context.Context, path string, read func(int64)) (where string, ok bool) {
	files, ats := unpacked(path)
	for _, at := range ats {
		if slices.ContainsFunc(files, func(e *zip.File) bool { return !sums(ctx, inside(at, e), e.CRC32, read) }) {
			continue
		}
		if at != filepath.Dir(path) {
			return at, true
		}
		return filepath.Join(at, strings.Split(filepath.FromSlash(files[0].Name), osfs.Sep)[0]), true
	}
	return "", false
}

func inside(at string, e *zip.File) string { return filepath.Join(at, filepath.FromSlash(e.Name)) }

// unpacked trả về các file trong zip, và những nơi đã có đủ chúng với đúng dung lượng.
func unpacked(path string) (files []*zip.File, ats []string) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return
	}
	defer z.Close()
	seen := map[string]bool{}
	for _, e := range z.File {
		if strings.HasSuffix(e.Name, "/") || strings.HasPrefix(e.Name, "__MACOSX/") {
			continue
		}
		name := filepath.FromSlash(e.Name)
		k := osfs.Fold(filepath.Clean(name))
		if !filepath.IsLocal(name) || seen[k] { // hai mục trùng tên thì trên đĩa chỉ còn một
			return nil, nil
		}
		seen[k] = true
		files = append(files, e)
	}
	if len(files) == 0 {
		return
	}
	for _, at := range []string{strings.TrimSuffix(path, filepath.Ext(path)), filepath.Dir(path)} {
		if !slices.ContainsFunc(files, func(e *zip.File) bool {
			fi, err := os.Lstat(inside(at, e))
			return err != nil || !fi.Mode().IsRegular() || osfs.Remote(fi) || uint64(fi.Size()) != e.UncompressedSize64
		}) {
			ats = append(ats, at)
		}
	}
	return
}

func sums(ctx context.Context, path string, want uint32, read func(int64)) bool {
	f, _ := openFile(path)
	if f == nil {
		return false
	}
	defer f.Close()
	h, buf := crc32.NewIEEE(), make([]byte, 1<<20)
	for ctx.Err() == nil {
		n, err := f.Read(buf)
		h.Write(buf[:n])
		read(int64(n))
		if err != nil {
			return err == io.EOF && h.Sum32() == want
		}
	}
	return false
}

type release struct {
	key string
	n   []int
	raw string
}

// releaseOf tách "App-1.0.6-x64.exe" thành phần tên và số phiên bản. Số phải đứng riêng: 11.8 trong "cuda11.8" là thứ khác.
// Ngày tháng không phải phiên bản. Tên bộ cài thì ít khi mang ngày, nên chỉ xét chặt với file nén.
func releaseOf(name string, setup bool) (r release, ok bool) {
	m := version.FindStringSubmatch(strings.ToLower(name))
	if m == nil || strings.Trim(m[1], "-_ .v") == "" || dated.MatchString(m[2]) || m[3] != "" && !strings.Contains("-_ .+(", m[3][:1]) {
		return r, false
	}
	if head := strings.TrimSuffix(m[1], "v"); !strings.Contains("-_ .", head[len(head)-1:]) {
		return r, false
	}
	n := scan.ParseVersion(m[2])
	if !setup && day.MatchString(m[2]) || padded.MatchString(m[2]) && (!setup || len(n) > 2) || more.MatchString(m[1]+" "+m[3]) || target.MatchString(m[1]) || system.MatchString(m[1]) && n[0] >= 7 {
		return r, false
	}
	return release{m[1] + "|" + m[3], n, m[2]}, true
}

// outputs là tên các thư mục mà công cụ đóng gói để thành phẩm vào.
var outputs = []string{"dist", "release", "releases", "out", "output", "build", "artifacts", "publish", "installer", "installers", "bundle", "make"}

// inOutput đúng khi dir nằm trong thư mục thành phẩm của dự án.
func inOutput(project, dir string) bool {
	rel, err := filepath.Rel(project, dir)
	return project != "" && err == nil && slices.ContainsFunc(append(strings.Split(strings.ToLower(rel), osfs.Sep), strings.ToLower(filepath.Base(project))), func(n string) bool { return slices.Contains(outputs, n) })
}

// isDump phân biệt bản ghi lỗi của Windows với file sao lưu cơ sở dữ liệu cũng mang đuôi .dmp.
func isDump(path string) bool {
	f, _ := openFile(path)
	if f == nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 4)
	_, err := io.ReadFull(f, b)
	return err == nil && (string(b) == "MDMP" || string(b) == "PAGE")
}

// hasDatabase đúng khi thư mục là kho của một cơ sở dữ liệu: file .log trong đó chính là dữ liệu.
func hasDatabase(names map[string]bool) bool {
	for n := range names {
		if slices.Contains(tables, filepath.Ext(n)) || names["current"] && strings.HasPrefix(n, "manifest-") {
			return true
		}
	}
	return false
}
