package osfs

import (
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Fold đưa hai cách viết của cùng một đường dẫn về một dạng để so sánh.
func Fold(s string) string { return strings.ToLower(s) }

func tempName(p string) bool {
	n := strings.ToLower(filepath.Base(p))
	return n == "temp" || n == "tmp"
}

func known(id *windows.KNOWNFOLDERID) string {
	p, err := windows.KnownFolderPath(id, 0)
	if err != nil {
		return ""
	}
	return p
}

func realEnv() Env {
	win := known(windows.FOLDERID_Windows)
	e := Env{
		Home:        known(windows.FOLDERID_Profile),
		Local:       known(windows.FOLDERID_LocalAppData),
		Roaming:     known(windows.FOLDERID_RoamingAppData),
		ProgramData: known(windows.FOLDERID_ProgramData),
		Windows:     win,
		SystemDrive: filepath.VolumeName(win) + `\`,
		Vars:        moved(userVar),
	}
	// TEMP đã dời ra ngoài hồ sơ, như D:\Temp, thường cũng là nơi người ta tự cất đồ: để riêng cho người dùng tự xem.
	if t := temp(userVar("TEMP")); Within(e.Home, t) {
		e.Vars["temp"] = t
	} else {
		e.Vars["outtemp"] = t
	}
	for _, id := range []*windows.KNOWNFOLDERID{
		windows.FOLDERID_Desktop, windows.FOLDERID_Documents, windows.FOLDERID_Downloads,
		windows.FOLDERID_Pictures, windows.FOLDERID_Music, windows.FOLDERID_Videos, windows.FOLDERID_SkyDrive,
	} {
		if p := known(id); p != "" {
			e.Personal = append(e.Personal, p)
		}
	}
	e.Personal = append(e.Personal, filepath.Join(e.Home, ".ssh"))
	e.Drives = localDrives(e.SystemDrive)
	return e
}

// foreign: trên Windows, path không thuộc ổ nào trong danh sách thì đã là ổ lạ.
func foreign(string, string) bool { return false }

// twin: Windows không gắn cùng một ổ ở hai chỗ mà không qua junction.
func twin(string) bool { return false }

// userVar đọc biến môi trường đã đặt cho tài khoản, không lấy của tiến trình: nơi mở CleanAll có thể đã đổi tạm TEMP
// cho riêng nó, và lịch với giao diện phải thấy cùng một thứ.
func userVar(name string) string {
	for _, k := range []struct {
		root registry.Key
		path string
	}{{registry.CURRENT_USER, `Environment`}, {registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`}} {
		h, err := registry.OpenKey(k.root, k.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, kind, err := h.GetStringValue(name)
		h.Close()
		if err != nil || v == "" {
			continue
		}
		if kind == registry.EXPAND_SZ {
			if x, err := registry.ExpandString(v); err == nil {
				v = x
			}
		}
		return v
	}
	return ""
}

// localDrives là các ổ cứng thật. Ổ mạng, ổ SUBST và ổ ảo của dịch vụ đám mây (Google Drive tự khai là ổ cố định) bị loại
// bằng tên thiết bị: ổ thật luôn là \Device\HarddiskVolume<n>.
func localDrives(system string) []string {
	out := []string{system}
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return out
	}
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		name := string(rune('A'+i)) + ":"
		root := name + `\`
		p, _ := windows.UTF16PtrFromString(root)
		if strings.EqualFold(root, system) || windows.GetDriveType(p) != windows.DRIVE_FIXED {
			continue
		}
		buf := make([]uint16, 512)
		n, _ := windows.UTF16PtrFromString(name)
		if _, err := windows.QueryDosDevice(n, &buf[0], uint32(len(buf))); err != nil ||
			!strings.HasPrefix(windows.UTF16ToString(buf), `\Device\HarddiskVolume`) {
			continue
		}
		out = append(out, root)
	}
	return out
}

func SandboxEnv(root string) Env {
	root, _ = filepath.Abs(root)
	if long, err := Real(root); err == nil { // TEMP có thể viết kiểu RUNNER~1, còn lớp bảo vệ so với tên đầy đủ
		root = long
	}
	home := filepath.Join(root, "Users", "thu")
	e := Env{
		Home:        home,
		Local:       filepath.Join(home, "AppData", "Local"),
		Roaming:     filepath.Join(home, "AppData", "Roaming"),
		ProgramData: filepath.Join(root, "ProgramData"),
		Windows:     filepath.Join(root, "Windows"),
		SystemDrive: root + `\`,
		Drives:      sandboxDrives(root),
		Vars:        map[string]string{},
		Sandbox:     true,
	}
	for _, n := range []string{"Desktop", "Documents", "Downloads", "Pictures", "Music", "Videos", "OneDrive", ".ssh"} {
		e.Personal = append(e.Personal, filepath.Join(home, n))
	}
	return e
}

// CleanPath chuẩn hoá đường dẫn người dùng nhập. ok=false khi không phải đường dẫn đầy đủ trên một ổ.
func CleanPath(p string) (string, bool) {
	p = filepath.Clean(strings.ReplaceAll(p, "/", `\`))
	return p, filepath.IsAbs(p) && len(filepath.VolumeName(p)) == 2
}

// SafeName đúng khi path không có thành phần nào mà Win32 hiểu sang chỗ khác.
func SafeName(p string) bool {
	if !filepath.IsAbs(p) || filepath.Clean(p) != p || len(filepath.VolumeName(p)) != 2 || strings.ContainsAny(p[2:], ":*?\"<>|\x00") {
		return false
	}
	// Win32 tự bỏ dấu chấm và dấu cách ở cuối tên, nên "claude." sẽ trỏ sang "claude".
	for _, part := range strings.Split(p[2:], `\`) {
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return true
}

// OddName đúng với tên mà các hàm xoá thường hiểu sang file khác, như "nul" hay "x.".
func OddName(n string) bool {
	return !filepath.IsLocal(n) || strings.HasSuffix(n, ".") || strings.HasSuffix(n, " ")
}

// Languages là các ngôn ngữ người dùng chọn cho hệ điều hành, ưu tiên trước.
func Languages() []string {
	l, _ := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	return l
}

// Unit là cỡ của 1 KB như trình quản lý file của hệ điều hành hiển thị.
const Unit = 1024

// Name là tên hệ điều hành trong câu chữ cho người dùng.
const Name = "Windows"

// driveID là tên bền của ổ, không đổi khi Windows cấp chữ cái khác.
func driveID(root string) string {
	buf := make([]uint16, 64)
	p, err := windows.UTF16PtrFromString(root)
	if err != nil || windows.GetVolumeNameForVolumeMountPoint(p, &buf[0], uint32(len(buf))) != nil {
		return ""
	}
	return windows.UTF16ToString(buf)
}

// Spinning đúng khi ổ có đầu đọc cơ: đọc nhiều nơi cùng lúc chỉ làm nó chậm đi.
func Spinning(root string) bool {
	p, err := windows.UTF16PtrFromString(`\\.\` + strings.TrimRight(root, `\`))
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	const ioctlQueryProperty, seekPenalty = 0x2D1400, 7
	ask := [3]uint32{seekPenalty}
	var answer struct {
		version, size uint32
		slow          byte
	}
	var n uint32
	err = windows.DeviceIoControl(h, ioctlQueryProperty, (*byte)(unsafe.Pointer(&ask)), uint32(unsafe.Sizeof(ask)), (*byte)(unsafe.Pointer(&answer)), uint32(unsafe.Sizeof(answer)), &n, nil)
	return err == nil && n >= 9 && answer.slow != 0
}

// remote đúng khi path nằm trên ổ mạng. Ổ do lệnh subst tạo thì không: nó chỉ là tên khác của một thư mục trên máy.
func remote(path string) bool {
	vol := filepath.VolumeName(path)
	if len(vol) != 2 {
		return true
	}
	p, _ := windows.UTF16PtrFromString(vol + `\`)
	return windows.GetDriveType(p) == windows.DRIVE_REMOTE
}

// asks: Windows không hỏi quyền khi đọc thư mục.
func (Env) asks(string) bool { return false }
