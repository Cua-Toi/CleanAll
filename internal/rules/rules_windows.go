package rules

import (
	"path/filepath"
	"regexp"
	"strings"

	"cleanall/internal/osfs"
)

// installer chỉ nhận đúng chỗ electron-updater để bộ cài. Thư mục trùng tên của phần mềm khác có thể chứa chương trình thật.
func installer(root, rel string) bool {
	ext := filepath.Ext(rel)
	if ext != ".exe" && ext != ".zip" && ext != ".msi" {
		return false
	}
	if !strings.HasSuffix(strings.ToLower(root), "-updater") {
		return true
	}
	return rel == "installer.exe" || (filepath.Dir(rel) == "pending" && osfs.Exists(filepath.Join(root, "pending", "update-info.json")))
}

func chromium(data string) []string {
	return append(join(data+`\*`, gpuDirs...), join(data, "ShaderCache", "GrShaderCache", "GraphiteDawnCache")...)
}

var rust = []Guard{{Exe: "cargo.exe", Label: "Cargo"}, {Exe: "rustc.exe", Label: "Cargo"}, {Exe: "rust-analyzer.exe", Label: "rust-analyzer"}}

func build() []Rule {
	return []Rule{
		{ID: "user-temp", Name: "File tạm cũ", Cadence: Daily, Level: Safe, Mode: Children, UserAge: true,
			Paths:  []string{`{local}\Temp`, `{temp}`},
			Skip:   []string{"claude"},
			What:   "File ứng dụng để lại trong thư mục Temp và đã nhiều ngày không dùng tới.",
			Effect: "Không ảnh hưởng gì. Thư mục nào có dù chỉ một file mới thì được giữ nguyên."},
		{ID: "app-logs", Name: "Nhật ký cũ của ứng dụng", Cadence: Daily, Level: Safe, Mode: Children, MinAge: 3 * day,
			Paths: []string{`{roaming}\Cursor\logs`, `{roaming}\Code\logs`, `{roaming}\Antigravity\logs`, `{roaming}\Postman\logs`,
				`{local}\npm-cache\_logs`, `{local}\Docker\log\host`},
			What:   "Nhật ký hoạt động cũ hơn 3 ngày của Cursor, VS Code, Antigravity, Postman, npm và Docker.",
			Effect: "Chỉ mất thông tin gỡ lỗi cũ."},
		{ID: "inet-cache", Name: "Cache mạng của Windows", Cadence: Daily, Level: Safe, Mode: Files, MinAge: day,
			Paths:  []string{`{local}\Microsoft\Windows\INetCache\IE`, `{local}\Microsoft\Windows\INetCache\Low`},
			What:   "File tải tạm của các thành phần Windows cũ dùng nhân Internet Explorer.",
			Effect: "Windows tự tải lại khi cần."},
		{ID: "win-temp", Name: "File tạm của Windows", Cadence: Daily, Level: Safe, Mode: Children, MinAge: 3 * day, Admin: true,
			Paths:  []string{`{windows}\Temp`},
			What:   "File tạm do dịch vụ hệ thống và bộ cài để lại.",
			Effect: "Không ảnh hưởng gì."},

		browser("chrome", "Chrome", chromium(`{local}\Google\Chrome\User Data`), Guard{Exe: "chrome.exe", In: `\Google\Chrome\`, Label: "Chrome"}),
		browser("edge", "Edge", chromium(`{local}\Microsoft\Edge\User Data`), Guard{Exe: "msedge.exe", In: ``, Label: "Edge"}),
		browser("brave", "Brave", chromium(`{local}\BraveSoftware\Brave-Browser\User Data`), Guard{Exe: "brave.exe", In: ``, Label: "Brave"}),
		browser("coccoc", "Cốc Cốc", chromium(`{local}\CocCoc\Browser\User Data`), Guard{Exe: "browser.exe", In: `\CocCoc\`, Label: "Cốc Cốc"}),
		browser("firefox", "Firefox", []string{`{local}\Mozilla\Firefox\Profiles\*\cache2`}, Guard{Exe: "firefox.exe", Label: "Firefox"}),
		desktop("cursor", "Cursor", `{roaming}\Cursor`, Guard{Exe: "cursor.exe"}, "CachedData", "CachedExtensionVSIXs"),
		desktop("vscode", "VS Code", `{roaming}\Code`, Guard{Exe: "code.exe"}, "CachedData", "CachedExtensionVSIXs"),
		desktop("antigravity", "Antigravity", `{roaming}\Antigravity`, Guard{Exe: "antigravity.exe"}, "CachedData", "CachedExtensionVSIXs"),
		desktop("zalo", "Zalo", `{roaming}\ZaloData`, Guard{Exe: "zalo.exe"}),
		desktop("postman", "Postman", `{roaming}\Postman`, Guard{Exe: "postman.exe"}),
		desktop("discord", "Discord", `{roaming}\discord`, Guard{Exe: "discord.exe"}),
		desktop("slack", "Slack", `{roaming}\Slack`, Guard{Exe: "slack.exe"}),
		{ID: "steam-web", Name: "Cache web của Steam", Cadence: Weekly, Level: Safe, Mode: Dir,
			Paths:  []string{`{local}\Steam\htmlcache\Cache`, `{local}\Steam\htmlcache\Code Cache`, `{local}\Steam\htmlcache\*\Cache`, `{local}\Steam\htmlcache\*\Code Cache`},
			What:   "Trang cửa hàng và cộng đồng mà Steam lưu lại.",
			Effect: "Steam tải lại khi mở. Game và phiên đăng nhập giữ nguyên.",
			Guards: []Guard{{Exe: "steam.exe", Label: "Steam"}, {Exe: "steamwebhelper.exe", Label: "Steam"}}},
		{ID: "rdp", App: "Remote Desktop", Name: "Cache Remote Desktop", Cadence: Weekly, Level: Safe, Mode: Files,
			Paths: []string{`{local}\Microsoft\Terminal Server Client\Cache`}, Glob: []string{"*.bmc", "*.bin"},
			What:   "Mảnh ảnh màn hình của các máy bạn từng điều khiển từ xa.",
			Effect: "Lần kết nối sau vẽ màn hình chậm hơn vài giây. Danh sách máy giữ nguyên.",
			Guards: []Guard{{Exe: "mstsc.exe", Label: "Remote Desktop"}}},
		{ID: "crash-dumps", Name: "Bản ghi ứng dụng bị lỗi", Cadence: Weekly, Level: Safe, Mode: Files, MinAge: 3 * day,
			Paths:  []string{`{local}\CrashDumps`, `{local}\Microsoft\Windows\WER\ReportArchive`, `{local}\Microsoft\Windows\WER\ReportQueue`},
			What:   "Ảnh chụp bộ nhớ Windows lưu khi một ứng dụng bị lỗi.",
			Effect: "Không ảnh hưởng gì, trừ khi bạn đang tìm lỗi của chính ứng dụng đó."},

		goBuild([]string{`{local}\go-build\[0-9a-f][0-9a-f]`, `{gocache}\[0-9a-f][0-9a-f]`}, Guard{Exe: "go.exe", Label: "Go"}, Guard{Exe: "gopls.exe", Label: "Go (gopls)"}),
		jsCache([]string{`{local}\npm-cache\_cacache`, `{npm}\_cacache`, `{local}\pnpm-cache\metadata*`, `{local}\Yarn\Cache\v*\npm-*`},
			Guard{Exe: "node.exe", Cmd: jsInstall, Label: "npm, pnpm hoặc Yarn"}, Guard{Exe: "pnpm.exe", Label: "pnpm"}),
		pip([]string{`{local}\pip\cache`, `{pip}\http-v2\[0-9a-f]`},
			Guard{Exe: "pip.exe", Label: "pip"}, Guard{Exe: "pip3.exe", Label: "pip"}, Guard{Exe: "python.exe", Cmd: pipRun, Label: "pip"},
			Guard{Exe: "python3.exe", Cmd: pipRun, Label: "pip"}, Guard{Exe: "py.exe", Cmd: pipRun, Label: "pip"}),
		uv([]string{`{local}\uv\cache`}, Guard{Exe: "uv.exe", Label: "uv"}, Guard{Exe: "uvx.exe", Label: "uv"}),
		nuget(`{local}\NuGet\v3-cache`),
		gradle(Guard{Exe: "java.exe", Label: "Java/Gradle"}),
		cargoSrc(rust...),
		buildTools(`{local}\electron\Cache`, `{local}\electron-builder\Cache`, `{local}\node-gyp\Cache`),
		{ID: "shader", Name: "Cache đồ hoạ", Cadence: Monthly, Level: Safe, Mode: Files, MinAge: 7 * day,
			Paths:  []string{`{local}\D3DSCache`, `{local}\NVIDIA\DXCache`, `{local}\NVIDIA\GLCache`, `{local}\AMD\DxCache`},
			What:   "Phần dựng hình mà card đồ hoạ chuẩn bị sẵn cho game và ứng dụng.",
			Effect: "Game có thể giật nhẹ trong vài phút đầu khi mở lại."},
		steamShader([]string{`{drives}\SteamLibrary\steamapps\shadercache`, `{drives}\Steam\steamapps\shadercache`}, Guard{Exe: "steam.exe", Label: "Steam"}),
		{ID: "installers", Name: "Bộ cài cập nhật đã tải", Cadence: Monthly, Level: Safe, Mode: Files, MinAge: 7 * day,
			Paths:  []string{`{local}\*-updater`, `{local}\Microsoft\PowerToys\Updates`, `{roaming}\ZaloData\media\update`},
			Accept: installer,
			What:   "File cài đặt mà ứng dụng tự tải để cập nhật, từ hơn 7 ngày trước.",
			Effect: "Ứng dụng tự tải lại nếu vẫn cần cập nhật."},
		{ID: "win-update", Name: "File tải của Windows Update", Cadence: Monthly, Level: Safe, Mode: Children, MinAge: 10 * day, Admin: true,
			Paths:  []string{`{windows}\SoftwareDistribution\Download`},
			What:   "Gói cập nhật Windows tải từ hơn 10 ngày trước.",
			Effect: "Windows tải lại nếu bản cập nhật đó chưa cài."},
		{ID: "cbs-logs", Name: "Nhật ký cập nhật cũ của Windows", Cadence: Monthly, Level: Safe, Mode: Files, MinAge: 7 * day, Admin: true,
			Paths: []string{`{windows}\Logs\CBS`}, Glob: []string{"CbsPersist_*"},
			What:   "Nhật ký cập nhật Windows đã được lưu trữ.",
			Effect: "Chỉ mất thông tin gỡ lỗi cũ."},
		{ID: "moved-temp", Name: "File tạm ở thư mục bạn đã dời", Cadence: Monthly, Level: Review, Mode: Children, UserAge: true,
			Paths:  []string{`{outtemp}`},
			Skip:   []string{"claude"},
			What:   "Thư mục Temp của bạn đã được dời ra ngoài hồ sơ người dùng. Ngoài file tạm, ở đó có thể có thứ bạn tự cất.",
			Effect: "File tạm thì không sao, nhưng file bạn tự để vào đó sẽ mất hẳn. Hãy xem danh sách trước."},
		recycle(`{drives}\$Recycle.Bin`),
		{ID: "old-versions", Name: "Phiên bản cũ của ứng dụng", Cadence: Monthly, Level: Review, Mode: OldVersions, MinAge: 3 * day,
			Paths:   []string{`{local}\Programs\Zalo`, `{local}\Postman`, `{local}\MongoDBCompass`, `{local}\Discord`, `{local}\slack`},
			Version: regexp.MustCompile(`(?i)^(?:app|zalo)-(\d+(?:\.\d+)+)$`),
			What:    "Bản trước mà Zalo, Postman, MongoDB Compass, Discord hoặc Slack để lại sau khi tự cập nhật.",
			Effect:  "Bản mới nhất và bản đang chạy luôn được giữ. Muốn quay về bản cũ thì phải tải lại bộ cài."},
		cargoTarget(rust...),
		nodeModules(Guard{Exe: "node.exe", Cmd: jsInstall, Label: "npm, pnpm hoặc Yarn"}, Guard{Exe: "pnpm.exe", Label: "pnpm"}, Guard{Exe: "bun.exe", Label: "Bun"}),
		{ID: "kernel-dumps", Name: "Bản ghi lỗi màn hình xanh", Cadence: Monthly, Level: Review, Mode: Files, MinAge: 7 * day, Admin: true,
			Paths: []string{`{windows}\Minidump`, `{windows}\LiveKernelReports`}, Glob: []string{"*.dmp"},
			What:   "Bản ghi bộ nhớ khi Windows gặp lỗi nghiêm trọng.",
			Effect: "Giữ lại nếu bạn đang tìm nguyên nhân máy bị màn hình xanh."},
	}
}

// Trang Quét sâu chỉ cần cargo không chạy: rust-analyzer mở cả ngày, và lúc build nó cũng gọi cargo.
var (
	cargoGuards = rust[:2:2]
	nodeGuards  = []Guard{{Exe: "node.exe", Cmd: jsInstall, Label: "npm, pnpm hoặc Yarn"}, {Exe: "pnpm.exe", Label: "pnpm"}, {Exe: "bun.exe", Label: "Bun"}, {Blind: true, Label: "Một máy chủ Node.js của tài khoản khác"}}
)

func exeName(n string) string { return strings.ToLower(n) + ".exe" }
