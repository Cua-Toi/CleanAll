package rules

import (
	"slices"
	"time"
)

// Các nhóm của trang Quét sâu, theo thứ tự hiển thị.
const (
	KindBuild = "build"
	KindSetup = "setup"
	KindDup   = "dup"
	KindZip   = "zip"
	KindBig   = "big"
	KindSave  = "backup"
	KindLog   = "log"
	KindDev   = "dev"
)

// Ngưỡng của trang Quét sâu.
const (
	DeepMin  = 1 << 20   // nhỏ hơn thì dọn cũng không đáng công xem
	DeepLog  = 10 << 20  // nhật ký
	DeepSet  = 5 << 20   // bộ cài: driver giải nén ra hàng chục file 2 MB, xem từng cái không đáng công
	DeepSave = 5 << 20   // bản sao lưu
	DeepBig  = 500 << 20 // file lớn để lâu
	DeepIdle = 180 * day
	DeepRest = 7 * day  // nhật ký và file tải dở
	DeepDev  = 10 * day // Docker và máy ảo điện thoại
)

func built(id, name, what, effect string, gs ...Guard) Rule {
	return Rule{ID: "d-" + id, Name: name, Kind: KindBuild, Cadence: Monthly, Level: Review, Mode: Artifact, Linked: true, What: what, Effect: effect, Guards: gs}
}

func loose(id, kind, name, what, effect string, age time.Duration) Rule {
	return Rule{ID: "d-" + id, Name: name, Kind: kind, Cadence: Monthly, Level: Review, Mode: Loose, MinAge: age, What: what, Effect: effect}
}

func dev(id string, mode Mode, name, what, effect string, gs ...Guard) Rule {
	return Rule{ID: "d-" + id, Name: name, Kind: KindDev, Cadence: Monthly, Level: Review, Mode: mode, Linked: mode == Artifact, MinAge: DeepDev, What: what, Effect: effect, Guards: gs}
}

// linked: file có thêm tên ở nơi khác thì xoá tên này không làm mất dữ liệu. rsync và nhiều phần mềm sao lưu dùng cách đó.
func (r Rule) linked() Rule {
	r.Linked = true
	return r
}

const again = "Lần build kế tiếp phải làm lại từ đầu, có thể mất nhiều phút. Mã nguồn và file chạy đã build ra giữ nguyên."

// Deep là các quy tắc của trang Quét sâu. Chúng không nằm trong Catalog nên lịch và trang Dọn dẹp không bao giờ dùng tới.
func Deep() []Rule {
	node := slices.Clone(nodeGuards)
	return []Rule{
		built("rust", "Bản build Rust", "File trung gian trong thư mục target.", again, cargoGuards...),
		built("node", "Thư viện JavaScript", "Thư mục node_modules của dự án có file khoá.", "Phải cài lại thư viện trước khi chạy dự án. Chỗ bạn tự sửa bên trong node_modules sẽ mất.", node...),
		built("web", "Bản build trang web", "Thư mục .next, .nuxt, .svelte-kit và tương tự.", "Phải build lại trước khi chạy bản chính thức. Mã nguồn giữ nguyên.", Guard{Blind: true, Label: "Một máy chủ Node.js của tài khoản khác"}),
		built("dotnet", "Bản build .NET", "Thư mục obj của dự án .NET.", again),
		built("java", "Bản build Java và Android", "File trung gian của Gradle và Maven. File JAR, APK và AAB giữ nguyên.", again, Guard{Exe: "java.exe", Label: "Java/Gradle"}, Guard{Exe: "java", Label: "Java/Gradle"}),
		built("python", "Môi trường Python", "Môi trường ảo có danh sách thư viện để cài lại, và cache của mypy, pytest, ruff.", "Phải tạo lại môi trường và cài lại thư viện trước khi chạy dự án. Gói cài thêm mà chưa ghi vào danh sách sẽ thiếu."),
		built("pyi", "Bản đóng gói tạm PyInstaller", "Thư mục build mà PyInstaller tạo ra trong lúc đóng gói.", "Ứng dụng đã đóng gói trong thư mục dist giữ nguyên. Lần đóng gói kế tiếp tự tạo lại."),
		built("native", "Bản build C và C++", "Thư mục CMakeFiles và file trung gian của Visual C++.", "Phải build lại từ đầu, có thể phải chạy lại cmake. File chạy đã build ra giữ nguyên."),
		built("game", "Bản build Unity và Unreal", "Thư mục Library của Unity, Intermediate và DerivedDataCache của Unreal.", "Lần mở dự án kế tiếp phải nhập lại toàn bộ tài nguyên, dự án lớn có thể mất hàng giờ.",
			app2("Unity"), app2("UnrealEditor")),
		built("mobile", "Thư viện iOS và Flutter", "Thư mục Pods, .dart_tool và file trung gian trong build của Flutter.", "Phải chạy lại pod install hoặc flutter pub get."),
		built("swift", "Bản build Swift", "Thư mục .build của Swift Package Manager.", "Phải build lại từ đầu, kể cả file chạy nằm trong .build. Mã nguồn giữ nguyên."),
		built("terraform", "Provider của Terraform", "Thư mục .terraform/providers khi có file khoá.", "Phải chạy lại terraform init. File trạng thái giữ nguyên."),
		built("pack", "Ứng dụng Electron chưa đóng gói", "Thư mục win-unpacked và tương tự, tạo ra trong lúc đóng gói.", "Bộ cài đã đóng gói giữ nguyên. Lần đóng gói kế tiếp tự tạo lại."),

		// Container đi trước, vì image và volume chỉ xoá được khi không còn container nào giữ chúng. Máy ảo Android cũng đi trước ảnh hệ điều hành.
		dev("dcon", Tool, "Container Docker đã dừng", "Container không chạy quá 10 ngày.", "Mất những gì ghi bên trong container mà không nằm trong volume."),
		dev("dimg", Tool, "Image Docker", "Image cũ hơn 10 ngày mà Docker không thấy dấu hiệu dùng trong thời gian đó.", "Lần dùng tới phải tải hoặc build lại. Image bạn tự build mà không còn Dockerfile thì không tạo lại được."),
		dev("dvol", Tool, "Volume Docker", "Volume cũ hơn 10 ngày mà Docker không thấy dấu hiệu dùng trong thời gian đó.", "Volume thường chứa cơ sở dữ liệu. Xoá là mất hẳn dữ liệu trong đó."),
		dev("dcache", Tool, "Build cache của Docker", "Kết quả build trung gian không dùng quá 10 ngày.", "Lần build image kế tiếp lâu hơn."),
		dev("simdev", Tool, "Máy ảo iOS", "Simulator không bật quá 10 ngày.", "Mất ứng dụng và dữ liệu bên trong máy ảo. Tạo lại máy trống được trong Xcode."),
		dev("simrun", Tool, "Hệ điều hành cho máy ảo iOS", "Runtime của simulator không dùng quá 10 ngày.", "Máy ảo dùng bản này không mở được cho tới khi bạn tải lại nó trong Xcode."),
		dev("simlog", Tool, "Nhật ký simulator", "File CoreSimulator.log mà Xcode ghi thêm mãi và không tự dọn.", "Chỉ mất nhật ký cũ. File được làm rỗng chứ không xoá, vì simulator luôn mở nó."),
		dev("avd", Artifact, "Máy ảo Android", "Máy ảo của Android emulator không dùng quá 10 ngày.", "Mất ứng dụng và dữ liệu bên trong máy ảo. Tạo lại máy trống được trong Android Studio.", emulator...),
		dev("sysimg", Artifact, "Hệ điều hành cho máy ảo Android", "Ảnh hệ điều hành mà Android emulator đã tải về, không dùng quá 10 ngày.", "Muốn dùng lại phải tải lại trong SDK Manager.", emulator...),

		// Bản sao lưu đi trước: thứ bên trong có thể là bản được giữ của một file trùng, và quy tắc File trùng hỏi lại điều đó.
		loose("backup", KindSave, "Bản sao lưu", "File và thư mục mang tên hoặc đuôi của bản sao lưu.", "Đây có thể là bản duy nhất còn giữ dữ liệu cũ. Hãy chắc rằng bản gốc còn dùng được, hoặc bạn còn một bản khác. Bản chia nhiều phần, hay bản nối tiếp chỉ ghi phần thay đổi, thì phải còn đủ cả bộ mới khôi phục được.", 0).linked(),

		loose("setup", KindSetup, "Bộ cài", "File cài đặt và ảnh đĩa. Cài xong thì chỉ cần khi muốn cài lại.", "Phần mềm đã cài vẫn chạy bình thường. Muốn cài lại thì phải tải lại.", 0),
		loose("old", KindSetup, "Bản phát hành cũ", "Gói phát hành đã có bản mới hơn nằm ngay cạnh.", "Bản mới nhất giữ nguyên. Không quay lại được bản cũ nếu không build lại từ đúng mã nguồn đó.", 0),
		loose("dup", KindDup, "File trùng", "Những file giống hệt nhau từng byte, nằm ở nhiều chỗ.", "Bản được giữ vẫn còn nguyên. Lối tắt hay ứng dụng đang trỏ tới bản bị xoá sẽ không tìm thấy nó nữa.", 0),
		loose("zip", KindZip, "File nén đã giải nén", "File .zip mà mọi file bên trong đã có sẵn ngay cạnh đó, đúng từng nội dung.", "Phần đã giải nén giữ nguyên.", 0),
		loose("big", KindBig, "File lớn để lâu", "File từ 500 MB trở lên và không đổi gì trong 180 ngày qua.", "Đây có thể là phim, bản sao lưu hay ổ của máy ảo. Hãy mở vị trí để xem trước khi xoá.", DeepIdle),
		loose("log", KindLog, "Nhật ký và bản ghi lỗi", "File .log, .dmp và .hprof từ 10 MB, để yên hơn 7 ngày.", "Chỉ mất thông tin gỡ lỗi cũ.", DeepRest),
		loose("part", KindLog, "File tải dở", "Phần tải chưa xong mà trình duyệt để lại hơn 7 ngày trước.", "Muốn có file đó thì phải tải lại từ đầu.", DeepRest),
	}
}

var emulator = []Guard{{In: "qemu-system-", Label: "Android Emulator"}, {Exe: exeName("emulator"), Label: "Android Emulator"}}

func app2(name string) Guard { return Guard{Exe: exeName(name), Label: name} }
