package osfs

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/text/unicode/norm"
)

// Fold: APFS coi hai cách viết dấu tiếng Việt là một tên, nên so sau khi đưa về cùng dạng.
func Fold(s string) string { return strings.ToLower(norm.NFC.String(s)) }

// tempName nhận đúng thư mục tạm riêng của tài khoản: /private/var/folders/<..>/<..>/T.
func tempName(p string) bool {
	return tempDir.MatchString(p)
}

var tempDir = regexp.MustCompile(`^(?:/private)?/var/folders/[^/]+/[^/]+/T$`)

func realEnv() Env {
	home, _ := os.UserHomeDir()
	e := darwinEnv(home)
	for k, v := range moved(os.Getenv) {
		e.Vars[k] = v
	}
	e.Vars["temp"] = temp(os.TempDir())
	e.SystemDrive = Sep
	e.Drives = localDrives(Sep)
	return e
}

func darwinEnv(home string) Env {
	lib := filepath.Join(home, "Library")
	e := Env{Home: home, Local: filepath.Join(lib, "Application Support"), Vars: map[string]string{
		"library": lib, "caches": filepath.Join(lib, "Caches"), "logs": filepath.Join(lib, "Logs"),
		"uid": strconv.Itoa(os.Getuid()),
	}}
	for _, n := range []string{"Desktop", "Documents", "Downloads", "Pictures", "Music", "Movies", "Public", ".ssh", ".gnupg", ".aws", ".kube",
		"Library/Mobile Documents", "Library/CloudStorage", "Library/Mail", "Library/Messages", "Library/Keychains", "Library/Photos", "Library/Calendars",
		"Library/Preferences", "Library/Containers", "Library/Group Containers", "Library/Safari", "Library/Cookies"} {
		e.Personal = append(e.Personal, filepath.Join(home, n))
	}
	return e
}

// foreign: mọi thứ trong /Volumes đều nằm "trong" /, nhưng nếu không phải ổ đã nhận ra thì là ổ mạng hoặc file .dmg đang mở.
func foreign(drive, path string) bool { return drive == Sep && Within("/Volumes", path) }

// twin: /System/Volumes/Data chính là dữ liệu đã thấy ở / qua firmlink; /Volumes, /dev, /net, /home là của nơi khác.
func twin(p string) bool {
	return slices.Contains([]string{"/System/Volumes", "/Volumes", "/dev", "/net", "/home", "/private/var/vm"}, p)
}

// localDrives là ổ hệ thống và các ổ ghi được, gắn trực tiếp vào máy. Ổ mạng, file .dmg đang mở và ổ ẩn bị loại.
func localDrives(string) []string {
	out := []string{Sep}
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return out
	}
	fs := make([]unix.Statfs_t, n)
	if n, err = unix.Getfsstat(fs, unix.MNT_NOWAIT); err != nil {
		return out
	}
	for _, s := range fs[:n] {
		on := unix.ByteSliceToString(s.Mntonname[:])
		kind := unix.ByteSliceToString(s.Fstypename[:])
		if !strings.HasPrefix(on, "/Volumes/") || s.Flags&unix.MNT_LOCAL == 0 || s.Flags&(unix.MNT_RDONLY|unix.MNT_DONTBROWSE) != 0 ||
			!slices.Contains([]string{"apfs", "hfs", "exfat", "msdos"}, kind) {
			continue
		}
		out = append(out, on+Sep)
	}
	return out
}

func SandboxEnv(root string) Env {
	root, _ = filepath.Abs(root)
	if r, err := filepath.EvalSymlinks(root); err == nil { // thư mục tạm của macOS nằm sau symlink /var
		root = r
	}
	e := darwinEnv(filepath.Join(root, "Users", "thu"))
	e.Vars["temp"] = filepath.Join(root, "T")
	e.SystemDrive, e.Drives, e.Sandbox = root+Sep, sandboxDrives(root), true
	return e
}

func CleanPath(p string) (string, bool) {
	p = filepath.Clean(p)
	return p, filepath.IsAbs(p) && p != Sep
}

func SafeName(p string) bool {
	return filepath.IsAbs(p) && filepath.Clean(p) == p && p != Sep && !strings.Contains(p, "\x00")
}

func OddName(string) bool { return false }

func Languages() []string {
	b, _ := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	return strings.FieldsFunc(string(b), func(r rune) bool { return strings.ContainsRune("()\", \n", r) })
}

const Unit = 1000

// Name là tên hệ điều hành trong câu chữ cho người dùng.
const Name = "macOS"

// driveID: tên trong /Volumes là tên ổ do người dùng đặt nên đã đủ bền.
func driveID(string) string { return "" }

// Spinning hỏi diskutil vì macOS không có lời gọi nào đơn giản hơn. Không biết chắc thì coi là SSD.
func Spinning(root string) bool {
	if root == Sep {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "/usr/sbin/diskutil", "info", root).Output()
	return noSolid.Match(out)
}

var noSolid = regexp.MustCompile(`Solid State:\s+No`)

// remote đúng khi path nằm trong /Volumes mà không thuộc ổ nào gắn trực tiếp vào máy.
func remote(path string) bool { return Env{Drives: localDrives(Sep)}.DriveOf(path) == "" }

// asks: vùng cá nhân, và thư mục com.apple.* ở hai tầng đầu của Library. Đọc dữ liệu Apple Music ở đó là macOS hỏi quyền xem thư viện nhạc.
func (e Env) asks(p string) bool {
	up, lib := filepath.Dir(p), e.Vars["library"]
	return strings.HasPrefix(Fold(filepath.Base(p)), "com.apple.") && (Same(up, lib) || Same(filepath.Dir(up), lib)) ||
		slices.ContainsFunc(e.Personal, func(x string) bool { return Same(x, p) })
}
