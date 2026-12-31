// Package osfs gom mọi khác biệt giữa các hệ điều hành: vị trí thư mục, ổ đĩa, thuộc tính file, tiến trình, khoá.
package osfs

import (
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const Sep = string(os.PathSeparator)

// Env là các gốc mà quy tắc được phép tham chiếu. Tách ra để chạy thử trên thư mục giả.
type Env struct {
	Home, Local, Roaming, ProgramData, Windows, SystemDrive string
	// Personal là nơi chứa dữ liệu do người dùng tạo; mặc định không bao giờ xoá trong đó.
	Personal []string
	// Drives là gốc của mọi ổ cục bộ được phép quét, ổ hệ thống đứng đầu.
	Drives []string
	Off    []string // ổ người dùng đã tắt
	// Vars là các biến chỉ có ở một hệ điều hành, hoặc nơi người dùng đã chuyển cache tới. Rỗng nghĩa là không có.
	Vars    map[string]string
	Sandbox bool

	ids map[string]string // gốc ổ → mã ổ, vì chữ cái của ổ ngoài đổi mỗi lần cắm
}

// Proc là một tiến trình đang chạy. Cmd và Dir (thư mục đang làm việc) chỉ có với trình thông dịch, vì tên file chạy
// không nói lên chúng đang chạy gì. Blind nghĩa là một trình chạy JavaScript mà hệ điều hành không cho biết nó đang làm gì.
// Uses là đường dẫn thật của thư mục làm việc và của từng tham số là đường dẫn.
type Proc struct {
	Name, Path, Cmd, Dir string
	Uses                 []string // nơi thật của thư mục làm việc và của từng tham số là đường dẫn
	Blind                bool
}

// usedPaths đi qua mọi liên kết: người dùng có thể đứng trong một junction, ổ subst hay symlink trỏ tới dự án.
func usedPaths(dir string, argv []string) (out []string) {
	add := func(p string) {
		// Ổ mạng có thể đang treo, mà CleanAll cũng không xoá gì ở đó.
		if remote(p) {
			return
		}
		real, err := Real(p)
		if err != nil { // "node src/a" chạy src/a.js: tên không có thật nhưng thư mục chứa nó thì có
			if real, err = Real(filepath.Dir(p)); err == nil {
				real = filepath.Join(real, filepath.Base(p))
			}
		}
		if err == nil && !slices.Contains(out, real) {
			out = append(out, real)
		}
	}
	if dir != "" {
		add(dir)
	}
	for _, a := range argv {
		if _, v, ok := strings.Cut(a, "="); ok && strings.HasPrefix(a, "-") {
			a = v
		}
		a = filepath.FromSlash(a)
		if a == "" || strings.HasPrefix(a, "-") {
			continue
		}
		if !filepath.IsAbs(a) {
			if dir == "" {
				continue
			}
			if os.IsPathSeparator(a[0]) { // Windows: \code\a.js tính từ gốc của ổ đang đứng
				a = filepath.VolumeName(dir) + a
			} else {
				a = filepath.Join(dir, a)
			}
		}
		add(a)
	}
	return
}

// Tag phân biệt các hồ sơ giả chạy song song; rỗng khi dùng thật.
func (e Env) Tag() string {
	if !e.Sandbox {
		return ""
	}
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(e.Home)))
	return fmt.Sprintf("-thu-%08x", h.Sum32())
}

// SandboxVar trỏ toàn bộ ứng dụng vào một hồ sơ giả để kiểm thử.
const SandboxVar = "CLEANALL_SANDBOX"

func NewEnv() Env {
	if s := os.Getenv(SandboxVar); s != "" {
		return SandboxEnv(s)
	}
	return realEnv()
}

// sandboxDrives: ổ hệ thống giả là chính root, các ổ khác là con của root/Drives.
func sandboxDrives(root string) []string {
	out := []string{strings.TrimRight(root, Sep) + Sep}
	es, _ := os.ReadDir(filepath.Join(root, "Drives"))
	for _, e := range es {
		if e.IsDir() {
			out = append(out, filepath.Join(root, "Drives", e.Name())+Sep)
		}
	}
	return out
}

// DataDir là nơi lưu cài đặt và lịch sử của CleanAll.
func (e Env) DataDir() string { return filepath.Join(e.Local, "CleanAll") }

// With đọc lại danh sách ổ (ổ ngoài có thể vừa cắm vào) và ghi nhận các ổ người dùng đã tắt.
func (e Env) With(off []string) Env {
	if e.Sandbox {
		e.Drives = sandboxDrives(strings.TrimRight(e.SystemDrive, Sep))
	} else {
		e.Drives = localDrives(e.SystemDrive)
	}
	e.Off, e.ids = off, map[string]string{}
	if !e.Sandbox {
		for _, d := range e.Drives {
			e.ids[d] = driveID(d)
		}
	}
	return e
}

// ID là tên không đổi của một ổ, dùng để nhớ ổ nào đã tắt.
func (e Env) ID(drive string) string {
	if id := e.ids[drive]; id != "" {
		return id
	}
	return drive
}

func (e Env) IsOff(drive string) bool {
	return slices.ContainsFunc(e.Off, func(o string) bool { return Same(o, drive) || Same(o, e.ID(drive)) })
}

// DriveOf là ổ chứa path, hoặc "" nếu path không nằm trên ổ cục bộ nào.
func (e Env) DriveOf(path string) (best string) {
	for _, d := range e.Drives {
		if len(d) > len(best) && (Within(d, path) || Same(d, path)) {
			best = d
		}
	}
	if foreign(best, path) {
		return ""
	}
	return
}

// On đúng khi path nằm trên một ổ cục bộ đang bật.
func (e Env) On(path string) bool {
	d := e.DriveOf(path)
	return d != "" && !e.IsOff(d)
}

// Elsewhere cho biết những thư mục phải bỏ qua khi đo một ổ: ổ khác và bản nhìn thứ hai của cùng dữ liệu.
func (e Env) Elsewhere(root string) func(string) bool {
	return func(p string) bool {
		return !Same(p, root) && slices.ContainsFunc(e.Drives, func(d string) bool { return Same(d, p) }) || twin(p)
	}
}

// Private cho biết những nơi mà chỉ cần đọc là macOS sẽ hiện hộp xin quyền. Có đủ quyền thì không có nơi nào như vậy.
func (e Env) Private() func(string) bool {
	if FullAccess(e) {
		return func(string) bool { return false }
	}
	return e.asks
}

// Find trả về những gì có thật khớp với một mẫu của quy tắc: một biến trong ngoặc nhọn, rồi các thành phần có thể chứa ký tự đại diện.
// Phần thay cho biến không bao giờ được hiểu là mẫu, vì tên người dùng có thể chứa dấu ngoặc vuông.
func (e Env) Find(p string) (out []string) {
	name, rest, ok := strings.Cut(strings.TrimPrefix(p, "{"), "}")
	if !ok {
		return nil
	}
	if name == "drives" {
		for _, d := range e.Drives {
			out = append(out, strings.TrimRight(d, Sep)+Sep)
		}
	} else {
		v := map[string]string{"home": e.Home, "local": e.Local, "roaming": e.Roaming, "programdata": e.ProgramData, "windows": e.Windows}[name]
		if v == "" {
			v = e.Vars[name]
		}
		if v == "" || !filepath.IsAbs(v) {
			return nil
		}
		out = []string{filepath.Clean(v)}
	}
	for _, part := range strings.Split(strings.Trim(rest, Sep), Sep) {
		if part == "" {
			continue
		}
		if part == "{uid}" {
			part = e.Vars["uid"]
		}
		var next []string
		for _, dir := range out {
			if !strings.ContainsAny(part, "*?[") {
				if p := filepath.Join(dir, part); Exists(p) {
					next = append(next, p)
				}
				continue
			}
			es, _ := os.ReadDir(dir)
			for _, x := range es {
				if ok, _ := filepath.Match(part, x.Name()); ok {
					next = append(next, filepath.Join(dir, x.Name()))
				}
			}
		}
		out = next
	}
	return
}

// Within cho biết child nằm bên trong parent (không tính bằng nhau). Không phân biệt hoa thường, kể cả trên ổ có phân biệt:
// với việc bảo vệ, nhầm hai tên gần giống nhau là một thì chỉ giữ lại nhiều hơn.
func Within(parent, child string) bool {
	p, c := Fold(strings.TrimRight(parent, Sep))+Sep, Fold(child)
	return len(c) > len(p) && strings.HasPrefix(c, p)
}

func Same(a, b string) bool {
	return Fold(strings.TrimRight(a, Sep)) == Fold(strings.TrimRight(b, Sep))
}

// Disk là một ổ. Root dùng để gọi lại, Drive để hiển thị.
type Disk struct {
	Root   string `json:"root"`
	Drive  string `json:"drive"`
	Label  string `json:"label"`
	Total  uint64 `json:"total"`
	Free   uint64 `json:"free"`
	System bool   `json:"system"`
	On     bool   `json:"on"`
}

func Exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// Gone chỉ đúng khi chắc chắn không còn; không đọc được (ổ đang khoá) thì chưa biết.
func Gone(p string) bool { _, err := os.Lstat(p); return errors.Is(err, os.ErrNotExist) }

// moved đọc nơi người dùng đã chuyển cache của công cụ tới. Chỉ các thư mục con có tên riêng bên trong mới được dọn.
func moved(get func(string) string) map[string]string {
	v := map[string]string{}
	for name, key := range map[string]string{"gocache": "GOCACHE", "npm": "npm_config_cache", "pip": "PIP_CACHE_DIR", "cargo": "CARGO_HOME", "gradle": "GRADLE_USER_HOME"} {
		if p := get(key); p != "" && filepath.IsAbs(p) {
			v[name] = filepath.Clean(p)
		}
	}
	return v
}

// temp nhận thư mục tạm của tài khoản, đã đi qua tên rút gọn và liên kết. TEMP=D:\ là cấu hình có thật, nên chỉ nhận thư mục có tên đúng nghĩa file tạm.
func temp(p string) string {
	if p == "" {
		return ""
	}
	p, err := Real(filepath.Clean(p))
	if err != nil || !tempName(p) {
		return ""
	}
	return p
}
