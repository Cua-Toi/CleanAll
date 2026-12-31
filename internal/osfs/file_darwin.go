package osfs

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func stat(fi fs.FileInfo) *syscall.Stat_t { s, _ := fi.Sys().(*syscall.Stat_t); return s }

// IsReparse đúng với symlink.
func IsReparse(fi fs.FileInfo) bool { return fi.Mode()&fs.ModeSymlink != 0 }

const dataless = 0x40000000 // SF_DATALESS: file chỉ có trên iCloud, đọc là tải về

// IsSpecial đúng với những thứ không phải file, thư mục hay symlink bình thường.
func IsSpecial(fi fs.FileInfo) bool {
	s := stat(fi)
	return fi.Mode()&(fs.ModeSocket|fs.ModeNamedPipe|fs.ModeDevice|fs.ModeCharDevice|fs.ModeIrregular) != 0 || s == nil || s.Flags&dataless != 0
}

func at(t syscall.Timespec) time.Time { return time.Unix(t.Sec, t.Nsec) }

// Newest là mốc muộn nhất giữa giờ sửa, giờ tạo và ctime. ctime đổi cả khi file cũ được chép hay chuyển tới.
func Newest(fi fs.FileInfo) time.Time {
	t := fi.ModTime()
	if s := stat(fi); s != nil {
		for _, x := range []time.Time{at(s.Birthtimespec), at(s.Ctimespec)} {
			if x.After(t) {
				t = x
			}
		}
	}
	return t
}

// ChangeTime là lúc chính mục đó được đổi tên hay chuyển tới gần nhất.
func ChangeTime(path string) (time.Time, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return time.Time{}, err
	}
	return at(stat(fi).Ctimespec), nil
}

// FileID định danh một file trên ổ, dùng để nhận ra hardlink.
type FileID struct {
	Volume uint32
	Index  uint64
}

func Links(path string) (id FileID, n uint32, err error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return id, 0, err
	}
	s := stat(fi)
	return FileID{uint32(s.Dev), s.Ino}, uint32(s.Nlink), nil
}

// OnDisk là chỗ file thật sự chiếm; ổ ảo của Docker chẳng hạn thưa hơn nhiều so với cỡ ghi trên nhãn.
func OnDisk(_ string, fi fs.FileInfo) int64 {
	if s := stat(fi); s != nil {
		return s.Blocks * 512
	}
	return fi.Size()
}

// Volume cho biết file nằm ở ổ gắn nào, để không đi lạc sang ổ gắn bên trong một thư mục.
func Volume(fi fs.FileInfo) uint64 {
	if s := stat(fi); s != nil {
		return uint64(uint32(s.Dev))
	}
	return 0
}

// Real là đường dẫn thật sau khi đi qua mọi symlink.
func Real(path string) (string, error) { return filepath.EvalSymlinks(path) }

func DiskOf(path string) (Disk, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(path, &s); err != nil {
		return Disk{}, err
	}
	name := filepath.Base(path)
	if path == Sep {
		name = "Macintosh HD"
	}
	b := uint64(s.Bsize)
	return Disk{Root: path, Drive: name, Total: s.Blocks * b, Free: s.Bavail * b}, nil
}

func Elevated() bool { return os.Geteuid() == 0 }

// FullAccess đúng khi người dùng đã cấp Full Disk Access. Thử mở đúng file mà macOS chỉ cho đọc khi có quyền này,
// vì chạm vào Desktop hay Tài liệu để thử sẽ làm bật hộp xin quyền.
func FullAccess(e Env) bool {
	if e.Sandbox {
		return true
	}
	f, err := os.Open(filepath.Join(e.Home, "Library/Application Support/com.apple.TCC/TCC.db"))
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// StampsMoves đúng khi ổ đổi ctime lúc đổi tên. FAT và exFAT không có ctime, macOS trả giờ sửa thay vào đó.
func StampsMoves(path string) bool {
	var s unix.Statfs_t
	if unix.Statfs(path, &s) != nil {
		return false
	}
	kind := unix.ByteSliceToString(s.Fstypename[:])
	return kind == "apfs" || kind == "hfs"
}

// Remote đúng với file chỉ có trên iCloud: đọc nội dung là bắt máy tải nó về.
func Remote(fi fs.FileInfo) bool { s := stat(fi); return s != nil && s.Flags&dataless != 0 }
