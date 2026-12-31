package rules

import (
	"regexp"
	"strings"
)

func app(name, bundle string) Guard { return Guard{In: "/" + bundle + ".app/", Label: name} }

// chromium: trên macOS, cache trang web nằm ở Caches còn cache đồ hoạ nằm cạnh hồ sơ.
func chromium(caches, data string) []string {
	out := join("{caches}/"+caches+"/*", "Cache", "Code Cache")
	out = append(out, join("{local}/"+data+"/*", "GPUCache", "DawnCache", "DawnGraphiteCache", "DawnWebGPUCache")...)
	return append(out, join("{local}/"+data, "ShaderCache", "GrShaderCache", "GraphiteDawnCache")...)
}

var rust = []Guard{{Exe: "cargo", Label: "Cargo"}, {Exe: "rustc", Label: "Cargo"}, {Exe: "rust-analyzer", Label: "rust-analyzer"}}

var (
	brewRun = regexp.MustCompile(`(?i)brew\.rb`)
	podRun  = regexp.MustCompile(`(?i)/pod(?:\s|$)`)
	pyNames = []string{"python", "python3", "python3.9", "python3.10", "python3.11", "python3.12", "python3.13", "python3.14"}
)

func pipGuards() (out []Guard) {
	for _, n := range pyNames {
		out = append(out, Guard{Exe: n, Cmd: pipRun, Label: "pip"})
	}
	return
}

func build() []Rule {
	npm := Guard{Exe: "node", Cmd: jsInstall, Label: "npm, pnpm hoặc Yarn"}
	xcode := []Guard{{In: "/Xcode.app/", Not: ".app/Contents/Developer/Library/Frameworks/Python", Label: "Xcode"}, {Exe: "xcodebuild", Label: "Xcode"}}
	editor := []string{"CachedData", "CachedExtensionVSIXs"}
	return []Rule{
		{ID: "user-temp", Name: "File tạm cũ", Cadence: Daily, Level: Safe, Mode: Children, UserAge: true,
			Paths:  []string{"{temp}"},
			Skip:   []string{"com.apple.*", "TemporaryItems", "claude*"},
			What:   "File ứng dụng để lại trong thư mục Temp và đã nhiều ngày không dùng tới.",
			Effect: "Không ảnh hưởng gì. Thư mục nào có dù chỉ một file mới thì được giữ nguyên."},
		{ID: "app-logs", Name: "Nhật ký cũ của ứng dụng", Cadence: Daily, Level: Safe, Mode: Children, MinAge: 7 * day,
			Paths:  []string{"{logs}", "{local}/Cursor/logs", "{local}/Code/logs", "{local}/Antigravity/logs", "{home}/.npm/_logs"},
			Skip:   []string{"com.apple.*", "DiagnosticReports", "CleanAll"},
			What:   "Nhật ký hoạt động mà ứng dụng để lại từ hơn 7 ngày trước.",
			Effect: "Chỉ mất thông tin gỡ lỗi cũ."},

		browser("chrome", "Chrome", chromium("Google/Chrome", "Google/Chrome"), app("Chrome", "Google Chrome")),
		browser("edge", "Edge", chromium("Microsoft Edge", "Microsoft Edge"), app("Edge", "Microsoft Edge")),
		browser("brave", "Brave", chromium("BraveSoftware/Brave-Browser", "BraveSoftware/Brave-Browser"), app("Brave", "Brave Browser")),
		browser("coccoc", "Cốc Cốc", chromium("Coccoc", "Coccoc"), app("Cốc Cốc", "CocCoc")),
		browser("firefox", "Firefox", []string{"{caches}/Firefox/Profiles/*/cache2"}, app("Firefox", "Firefox")),
		desktop("cursor", "Cursor", "{local}/Cursor", app("", "Cursor"), editor...),
		desktop("vscode", "VS Code", "{local}/Code", app("", "Visual Studio Code"), editor...),
		desktop("antigravity", "Antigravity", "{local}/Antigravity", app("", "Antigravity"), editor...),
		desktop("zalo", "Zalo", "{local}/ZaloData", app("", "Zalo")),
		desktop("postman", "Postman", "{local}/Postman", app("", "Postman")),
		desktop("discord", "Discord", "{local}/discord", app("", "Discord")),
		desktop("slack", "Slack", "{local}/Slack", app("", "Slack")),
		{ID: "crash-dumps", Name: "Bản ghi ứng dụng bị lỗi", Cadence: Weekly, Level: Safe, Mode: Files, MinAge: 3 * day,
			Paths: []string{"{logs}/DiagnosticReports"}, Glob: []string{"*.ips", "*.crash", "*.hang", "*.diag", "*.spin"},
			What:   "Báo cáo macOS lưu khi một ứng dụng bị lỗi hoặc bị treo.",
			Effect: "Không ảnh hưởng gì, trừ khi bạn đang tìm lỗi của chính ứng dụng đó."},

		goBuild([]string{"{caches}/go-build/[0-9a-f][0-9a-f]", "{gocache}/[0-9a-f][0-9a-f]"}, Guard{Exe: "go", Label: "Go"}, Guard{Exe: "gopls", Label: "Go (gopls)"}),
		jsCache([]string{"{home}/.npm/_cacache", "{npm}/_cacache", "{caches}/pnpm/metadata*", "{caches}/Yarn/v*/npm-*"}, npm, Guard{Exe: "pnpm", Label: "pnpm"}),
		pip([]string{"{caches}/pip", "{pip}/http-v2/[0-9a-f]"}, pipGuards()...),
		uv([]string{"{home}/.cache/uv"}, Guard{Exe: "uv", Label: "uv"}, Guard{Exe: "uvx", Label: "uv"}),
		{ID: "homebrew", Name: "Gói Homebrew đã tải", Cadence: Monthly, Level: Safe, Mode: Files, MinAge: 30 * day, Dev: true,
			Paths:  []string{"{caches}/Homebrew/downloads"},
			What:   "File cài đặt mà Homebrew đã tải từ hơn 30 ngày trước.",
			Effect: "Phần mềm đã cài giữ nguyên. Cài lại đúng bản đó thì phải tải lại.",
			Guards: []Guard{{Exe: "ruby", Cmd: brewRun, Label: "Homebrew"}}},
		{ID: "xcode-derived", Name: "File biên dịch tạm của Xcode", Cadence: Monthly, Level: Safe, Mode: Children, MinAge: 14 * day, Dev: true,
			Paths:  []string{"{library}/Developer/Xcode/DerivedData"},
			What:   "Chỉ mục và kết quả biên dịch của các dự án Xcode không mở trong 14 ngày qua.",
			Effect: "Lần mở và build kế tiếp lâu hơn. Mã nguồn và bản Archive giữ nguyên.",
			Guards: xcode},
		{ID: "cocoapods", Name: "Thư viện CocoaPods đã tải", Cadence: Monthly, Level: Safe, Mode: Dir, Dev: true,
			Paths:  []string{"{caches}/CocoaPods"},
			What:   "Bản lưu của CocoaPods để lần cài sau khỏi tải lại.",
			Effect: "Lần chạy pod install kế tiếp tải lại từ mạng. Dự án giữ nguyên.",
			Guards: []Guard{{Exe: "ruby", Cmd: podRun, Label: "CocoaPods"}}},
		nuget("{home}/.local/share/NuGet/http-cache"),
		gradle(Guard{Exe: "java", Label: "Java/Gradle"}),
		cargoSrc(rust...),
		buildTools("{caches}/electron", "{caches}/electron-builder", "{caches}/node-gyp"),
		steamShader([]string{"{local}/Steam/steamapps/shadercache", "{drives}/SteamLibrary/steamapps/shadercache"}, app("Steam", "Steam"), app("Steam", "steam_osx")),
		{ID: "installers", Name: "Bộ cài cập nhật đã tải", Cadence: Monthly, Level: Safe, Mode: Children, MinAge: 7 * day,
			Paths:  []string{"{caches}/*.ShipIt"},
			What:   "File cài đặt mà ứng dụng tự tải để cập nhật, từ hơn 7 ngày trước.",
			Effect: "Ứng dụng tự tải lại nếu vẫn cần cập nhật."},
		recycle("{home}/.Trash", "{drives}/.Trashes/{uid}"),
		{ID: "xcode-devices", Name: "File hỗ trợ thiết bị cũ của Xcode", Cadence: Monthly, Level: Review, Mode: Children, MinAge: 90 * day, Dev: true,
			Paths:  []string{"{library}/Developer/Xcode/iOS DeviceSupport", "{library}/Developer/Xcode/watchOS DeviceSupport", "{library}/Developer/Xcode/tvOS DeviceSupport"},
			What:   "File gỡ lỗi mà Xcode chép từ iPhone, iPad, Apple Watch khi cắm vào máy, cũ hơn 90 ngày.",
			Effect: "Xcode chép lại từ thiết bị khi cắm vào, mất vài phút. Nếu thiết bị đã lên hệ điều hành mới thì bản cũ không lấy lại được.",
			Guards: xcode},
		cargoTarget(rust...),
		nodeModules(npm, Guard{Exe: "pnpm", Label: "pnpm"}, Guard{Exe: "bun", Label: "Bun"}),
	}
}

// Trang Quét sâu chỉ cần cargo không chạy: rust-analyzer mở cả ngày, và lúc build nó cũng gọi cargo.
var (
	cargoGuards = rust[:2:2]
	nodeGuards  = []Guard{{Exe: "node", Cmd: jsInstall, Label: "npm, pnpm hoặc Yarn"}, {Exe: "pnpm", Label: "pnpm"}, {Exe: "bun", Label: "Bun"}, {Blind: true, Label: "Một máy chủ Node.js của tài khoản khác"}}
)

func exeName(n string) string { return strings.ToLower(n) }
