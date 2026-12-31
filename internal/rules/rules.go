// Package rules khai báo những gì CleanAll được phép dọn. Không có quy tắc nào tải từ bên ngoài.
package rules

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
)

type Cadence string

const (
	Daily   Cadence = "daily"
	Weekly  Cadence = "weekly"
	Monthly Cadence = "monthly"
)

type Level string

const (
	Safe   Level = "safe"   // mất đi thì tự tạo lại; được phép chạy tự động
	Review Level = "review" // người dùng phải tự quyết; không bao giờ chạy tự động
)

type Mode string

const (
	Children    Mode = "children"    // từng con trực tiếp của gốc
	Dir         Mode = "dir"         // nguyên thư mục khớp mẫu
	Files       Mode = "files"       // từng file trong gốc
	Recycle     Mode = "recycle"     // từng mục trong Thùng rác
	OldVersions Mode = "oldversions" // thư mục phiên bản không mới nhất
	Cargo       Mode = "cargo"       // file trung gian trong target
	NodeModules Mode = "nodemodules" // thư viện của dự án JavaScript cài lại được
	Artifact    Mode = "artifact"    // thư mục tạo lại được do trang Quét sâu nhận ra
	Tool        Mode = "tool"        // dữ liệu của Docker, Xcode: chỉ xoá qua chính công cụ đó
	Loose       Mode = "loose"       // từng file do người dùng tự chọn ở trang Quét sâu
)

// Guard mô tả ứng dụng phải đóng trước khi dọn.
type Guard struct {
	Exe   string // tên file, chữ thường; rỗng thì chỉ xét In
	In    string // nếu có: đường dẫn phải chứa đoạn này, để phân biệt các bản Chromium cùng tên chrome.exe
	Not   string // đi cùng In: bỏ qua đường dẫn chứa đoạn này. /usr/bin/python3 của macOS thật ra nằm trong Xcode.app
	Label string
	Blind bool           // khớp với trình chạy JavaScript mà không biết nó đang chạy dự án nào
	Cmd   *regexp.Regexp // nếu có: dòng lệnh phải khớp, dành cho node.exe và python.exe
}

func (g Guard) Match(p osfs.Proc) bool {
	if g.Blind {
		return p.Blind
	}
	if g.Exe == "" {
		return has(p.Path, g.In) && (g.Not == "" || !has(p.Path, g.Not))
	}
	if p.Name != g.Exe || (g.Cmd != nil && !g.Cmd.MatchString(p.Cmd)) {
		return false
	}
	return g.In == "" || p.Path == "" || has(p.Path, g.In)
}

func has(path, part string) bool {
	return strings.Contains(strings.ToLower(path), strings.ToLower(part))
}

type Rule struct {
	ID, Name, What, Effect string
	Cadence                Cadence
	Level                  Level
	Mode                   Mode
	Paths                  []string
	MinAge                 time.Duration
	UserAge                bool // dùng ngưỡng người dùng đặt thay cho MinAge
	Glob                   []string
	Skip                   []string // mẫu tên con trực tiếp không bao giờ đụng
	Guards                 []Guard
	Admin                  bool
	Version                *regexp.Regexp
	Linked                 bool   // file có thể dùng chung hardlink với nơi khác, chỉ tính phần thật sự lấy lại được
	Dev                    bool   // chỉ có ý nghĩa với người lập trình
	Kind                   string // nhóm ở trang Quét sâu, rỗng với mục của trang Dọn dẹp
	App                    string // nếu có: tên mục là "Cache <App>"
	// Accept thu hẹp thêm chế độ files: rel là đường dẫn tương đối từ gốc, chữ thường.
	Accept func(root, rel string) bool
}

// Title là tên mục theo ngôn ngữ đang dùng.
func (r Rule) Title() string {
	if r.App != "" {
		return i18n.T("Cache {app}", "app", r.App)
	}
	return i18n.T(r.Name)
}

// Project đúng với các quy tắc tìm trong thư mục dự án, nơi duy nhất trong vùng cá nhân được phép đụng tới,
// và chỉ khi đơn vị mang đúng dấu hiệu nhận dạng.
func (r Rule) Project() bool {
	return r.Mode == Cargo || r.Mode == NodeModules || r.Mode == Artifact
}

// Chosen đúng khi người dùng tự tay chọn từng mục. Chỉ khi đó file trong Tài liệu, Tải xuống mới được đụng tới.
func (r Rule) Chosen() bool { return r.Mode == Artifact || r.Mode == Loose || r.Mode == Tool }

// Shared đúng khi file của quy tắc thường có hardlink ở nơi khác và xoá một liên kết không ảnh hưởng ai.
func (r Rule) Shared() bool { return r.Linked || r.Project() || r.Mode == Recycle }

// Blocked trả về tên ứng dụng đang mở chặn quy tắc này, hoặc "".
func (r Rule) Blocked(ps []osfs.Proc) string {
	for _, g := range r.Guards {
		for _, p := range ps {
			if g.Match(p) {
				return g.Label
			}
		}
	}
	return ""
}

const day = 24 * time.Hour

// Lệnh có đọc ghi cache gói. "npm run dev" hay "npx <máy chủ MCP>" chạy cả ngày nhưng chỉ đụng cache vài giây đầu,
// nên không chặn; nếu không thì mục này chẳng bao giờ dọn được trên máy của người lập trình.
// Trên macOS npm tự đổi tên tiến trình thành "npm install ...", lệnh luôn đứng đầu. Ở đó npx hiện ra là "npm exec", nên không tính exec và x.
var jsInstall = regexp.MustCompile(`(?i)(?:\b(?:npm-cli|pnpm|yarn(?:-[\d.]+)?|yarnpkg|corepack)(?:\.[cm]?js)?"?(?:\s+-\S+)*(?:\s*$|\s+(?:\S+\s+)*?(?:i|in|ins|inst|insta|instal|isnt|isnta|isntal|isntall|it|ic|cit|sit|install|install-test|install-ci-test|clean-install|clean-install-test|install-clean|udpate|link|ln|ci|add|update|up|upgrade|exec|x|dlx|create|init|cache|fetch|store|prune|dedupe|rebuild|audit|pack|publish|global)(?:\s|$))|\bnpx-cli\.js"?\s+(?:-\S+\s+)*create-)|(?:^|[/\\])npm(?:\s+-\S+)*(?:\s*$|\s+(?:i|in|ins|inst|insta|instal|isnt|isnta|isntal|isntall|it|ic|cit|sit|install|install-test|install-ci-test|clean-install|clean-install-test|install-clean|udpate|link|ln|ci|add|update|up|upgrade|create|init|cache|dedupe|prune|rebuild|audit|pack|publish)(?:\s|$))`)
var pipRun = regexp.MustCompile(`(?i)(?:-m\s+pip\b|\bpip[\d.]*(?:\.exe|\.pyz)?"?\s)`)

var gpuDirs = []string{"Cache", "Code Cache", "GPUCache", "DawnCache", "DawnGraphiteCache", "DawnWebGPUCache"}

func join(base string, names ...string) (out []string) {
	for _, n := range names {
		out = append(out, base+osfs.Sep+n)
	}
	return
}

func browser(id, name string, paths []string, guards ...Guard) Rule {
	return Rule{ID: id, App: name, Name: "Cache " + name, Cadence: Weekly, Level: Safe, Mode: Dir, Paths: paths,
		What:   "Ảnh, mã và file trang web mà trình duyệt lưu lại để mở nhanh hơn.",
		Effect: "Lần đầu mở lại mỗi trang sẽ chậm hơn một chút. Mật khẩu, đăng nhập, dấu trang và lịch sử giữ nguyên.",
		Guards: guards}
}

func desktop(id, name, data string, g Guard, extra ...string) Rule {
	paths := join(data, gpuDirs...)
	paths = append(paths, join(data+osfs.Sep+"Partitions"+osfs.Sep+"*", gpuDirs...)...)
	paths = append(paths, join(data, extra...)...)
	g.Label = name
	return Rule{ID: id, App: name, Name: "Cache " + name, Cadence: Weekly, Level: Safe, Mode: Dir, Paths: paths,
		What:   "File tạm mà ứng dụng lưu để khởi động và hiển thị nhanh hơn.",
		Effect: "Ứng dụng tự tạo lại khi mở. Dữ liệu, cài đặt và phiên đăng nhập giữ nguyên.",
		Guards: []Guard{g}}
}

// goEntry là tên file trong cache của Go. Người dùng có thể đặt GOCACHE vào thư mục bất kỳ, nên phải nhận đúng tên.
var goEntry = regexp.MustCompile(`^[0-9a-f]{8,}-[ad](?:[\\/].+)?$`)

func goBuild(paths []string, guards ...Guard) Rule {
	return Rule{ID: "go-build", Name: "File biên dịch tạm của Go", Cadence: Monthly, Level: Safe, Mode: Files, MinAge: day, Dev: true,
		Paths: paths, Guards: guards, Accept: func(_, rel string) bool { return goEntry.MatchString(rel) },
		What:   "Kết quả biên dịch trung gian của Go.",
		Effect: "Lần build kế tiếp lâu hơn. Mã nguồn và thư viện đã tải giữ nguyên."}
}

// Chỉ mục và nội dung phải đi cùng nhau, nên xoá trọn từng cache. pnpm-cache\dlx là chương trình đang dùng, không phải cache.
func jsCache(paths []string, guards ...Guard) Rule {
	return Rule{ID: "js-cache", Name: "Gói JavaScript đã tải", Cadence: Monthly, Level: Safe, Mode: Dir, Dev: true, Paths: paths, Guards: guards,
		What:   "Bản lưu của npm, pnpm và Yarn để lần cài sau khỏi tải lại.",
		Effect: "Lần cài kế tiếp tải lại từ mạng. Dự án và kho pnpm giữ nguyên."}
}

func pip(paths []string, guards ...Guard) Rule {
	return Rule{ID: "pip", Name: "Gói Python đã tải (pip)", Cadence: Monthly, Level: Safe, Mode: Dir, Dev: true, Paths: paths, Guards: guards,
		What:   "Bản lưu của pip để lần cài sau khỏi tải lại.",
		Effect: "Lần cài kế tiếp tải lại từ mạng. Gói đã cài giữ nguyên."}
}

func uv(paths []string, guards ...Guard) Rule {
	return Rule{ID: "uv", Name: "Gói Python đã tải (uv)", Cadence: Monthly, Level: Safe, Mode: Dir, Linked: true, Dev: true, Paths: paths, Guards: guards,
		What:   "Gói Python mà uv đã tải và giải nén.",
		Effect: "Lần cài kế tiếp tải lại từ mạng. Môi trường ảo đã tạo giữ nguyên."}
}

func nuget(paths ...string) Rule {
	return Rule{ID: "nuget", Name: "Danh mục gói .NET đã tải", Cadence: Monthly, Level: Safe, Mode: Files, MinAge: 7 * day, Dev: true, Paths: paths,
		What:   "Bản lưu của NuGet để lần khôi phục gói sau nhanh hơn.",
		Effect: "Lần khôi phục gói kế tiếp chậm hơn vài giây."}
}

func gradle(guards ...Guard) Rule {
	return Rule{ID: "gradle", Name: "File biên dịch tạm của Gradle", Cadence: Monthly, Level: Safe, Mode: Dir, Dev: true, Guards: guards,
		Paths:  []string{"{home}/.gradle/caches/build-cache-*", "{gradle}/caches/build-cache-*"},
		What:   "Kết quả biên dịch trung gian của Gradle.",
		Effect: "Lần build kế tiếp lâu hơn. Thư viện đã tải giữ nguyên."}
}

func cargoSrc(guards ...Guard) Rule {
	return Rule{ID: "cargo-src", Name: "Thư viện Rust đã giải nén", Cadence: Monthly, Level: Safe, Mode: Children, MinAge: 7 * day, Dev: true, Guards: guards,
		Paths:  []string{"{home}/.cargo/registry/src/*", "{cargo}/registry/src/*"},
		What:   "Bản giải nén của các thư viện Rust. File gốc .crate vẫn được giữ.",
		Effect: "Cargo tự giải nén lại khi build."}
}

func buildTools(paths ...string) Rule {
	return Rule{ID: "build-tools", Name: "Bộ công cụ đóng gói đã tải", Cadence: Monthly, Level: Safe, Mode: Children, MinAge: 30 * day, Dev: true, Paths: paths,
		What:   "Bản Electron và header Node.js tải từ hơn 30 ngày trước.",
		Effect: "Lần đóng gói ứng dụng kế tiếp tải lại từ mạng."}
}

func steamShader(paths []string, guards ...Guard) Rule {
	return Rule{ID: "steam-shader", Name: "Cache dựng hình của Steam", Cadence: Monthly, Level: Safe, Mode: Children, MinAge: 30 * day, Paths: paths, Guards: guards,
		What:   "Phần dựng hình Steam chuẩn bị sẵn cho những game không chơi trong 30 ngày qua, ở mọi ổ có thư viện Steam.",
		Effect: "Steam tự tạo lại khi bạn mở game. Game và file lưu giữ nguyên."}
}

func recycle(paths ...string) Rule {
	return Rule{ID: "recycle", Name: "Thùng rác quá 30 ngày", Cadence: Monthly, Level: Review, Mode: Recycle, MinAge: 30 * day, Paths: paths,
		What:   "File bạn đã xoá từ hơn 30 ngày trước, ở mọi ổ đang bật. Thùng rác của tài khoản khác không bị đụng tới.",
		Effect: "Không khôi phục được nữa. File mới xoá gần đây vẫn nằm trong Thùng rác."}
}

func cargoTarget(guards ...Guard) Rule {
	return Rule{ID: "cargo-target", Name: "Bản build Rust cũ", Cadence: Monthly, Level: Review, Mode: Cargo, MinAge: 7 * day, Dev: true, Guards: guards,
		What:   "File trung gian trong thư mục target của các dự án không build trong 7 ngày qua.",
		Effect: "Lần build kế tiếp phải biên dịch lại từ đầu, có thể mất nhiều phút. File chạy đã build và file khác trong target giữ nguyên."}
}

func nodeModules(guards ...Guard) Rule {
	guards = append(guards, Guard{Blind: true, Label: "Một máy chủ Node.js của tài khoản khác"})
	return Rule{ID: "node-modules", Name: "Thư viện của dự án JavaScript cũ", Cadence: Monthly, Level: Review, Mode: NodeModules, MinAge: 30 * day, Dev: true, Linked: true, Guards: guards,
		What:   "Thư mục node_modules của các dự án có file khoá (package-lock, pnpm-lock, yarn.lock, bun.lock) và không đổi gì trong 30 ngày qua.",
		Effect: "Phải cài lại thư viện trước khi chạy dự án. Nếu đây là một dịch vụ đang dùng trên máy này thì hãy chọn Luôn giữ lại. Chỗ bạn tự sửa bên trong node_modules sẽ mất."}
}

// LockFiles là các file cho phép cài lại đúng từng phiên bản thư viện.
var LockFiles = []string{"package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb"}

var catalog = sync.OnceValue(func() []Rule {
	rs := build()
	for i := range rs {
		for j, p := range rs[i].Paths {
			rs[i].Paths[j] = filepath.FromSlash(p)
		}
	}
	return rs
})

// Catalog là toàn bộ danh mục, theo đúng thứ tự hiển thị.
func Catalog() []Rule { return slices.Clone(catalog()) }

func ByID(id string) (Rule, bool) {
	for _, r := range append(Catalog(), Deep()...) {
		if r.ID == id {
			return r, true
		}
	}
	return Rule{}, false
}

// CargoParts là các thư mục trung gian duy nhất được xoá trong một profile Cargo.
var CargoParts = []string{".fingerprint", "build", "deps", "incremental"}
