package osfs

import (
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IsReparse đúng với symlink, junction và mọi reparse point khác.
func IsReparse(fi fs.FileInfo) bool {
	if fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		return true
	}
	d, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

// IsSpecial đúng với reparse point là file nhưng không phải symlink, như Unix socket hay file chỉ có trên đám mây.
func IsSpecial(fi fs.FileInfo) bool {
	d, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return IsReparse(fi) && fi.Mode()&fs.ModeSymlink == 0 && (!ok || d.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0)
}

// Newest là mốc muộn nhất giữa giờ sửa và giờ tạo: file giải nén giữ giờ sửa cũ nhưng giờ tạo mới.
func Newest(fi fs.FileInfo) time.Time {
	t := fi.ModTime()
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		if c := time.Unix(0, d.CreationTime.Nanoseconds()); c.After(t) {
			t = c
		}
	}
	return t
}

// basicInfo là FILE_BASIC_INFO.
type basicInfo struct {
	Creation, Access, Write, Change int64
	Attributes                      uint32
	_                               uint32
}

// ChangeTime là lúc NTFS ghi nhận thay đổi gần nhất của chính mục đó, kể cả khi nó vừa được chuyển tới.
// Chuyển trong cùng ổ giữ nguyên giờ tạo và giờ sửa, nên chỉ mốc này cho biết file cũ vừa được đưa vào.
func ChangeTime(path string) (time.Time, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return time.Time{}, err
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return time.Time{}, err
	}
	defer windows.CloseHandle(h)
	var b basicInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&b)), uint32(unsafe.Sizeof(b))); err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, (b.Change-116444736000000000)*100), nil
}

// OnDisk là chỗ file thật sự chiếm. File thưa và file nén có thể nhỏ hơn cỡ ghi trên nhãn rất nhiều.
func OnDisk(path string, fi fs.FileInfo) int64 {
	d, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	if !ok || d.FileAttributes&(windows.FILE_ATTRIBUTE_SPARSE_FILE|windows.FILE_ATTRIBUTE_COMPRESSED|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS|windows.FILE_ATTRIBUTE_OFFLINE) == 0 {
		return fi.Size()
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return fi.Size()
	}
	var hi uint32
	lo, _, e := getCompressedSize.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&hi)))
	if uint32(lo) == 0xffffffff && e != windows.ERROR_SUCCESS {
		return fi.Size()
	}
	return int64(hi)<<32 | int64(uint32(lo))
}

var getCompressedSize = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

// Volume cho biết file nằm ở ổ gắn nào. Trên Windows ổ gắn vào thư mục là reparse point nên đã bị bỏ qua từ trước.
func Volume(fs.FileInfo) uint64 { return 0 }

// FullAccess luôn đúng: Windows không giấu thư mục của chính người dùng khỏi ứng dụng.
func FullAccess(Env) bool { return true }

// FileID định danh một file trên ổ, dùng để nhận ra hardlink.
type FileID struct {
	Volume uint32
	Index  uint64
}

func Links(path string) (id FileID, n uint32, err error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return id, 0, err
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return id, 0, err
	}
	defer windows.CloseHandle(h)
	var i windows.ByHandleFileInformation
	if err = windows.GetFileInformationByHandle(h, &i); err != nil {
		return id, 0, err
	}
	return FileID{i.VolumeSerialNumber, uint64(i.FileIndexHigh)<<32 | uint64(i.FileIndexLow)}, i.NumberOfLinks, nil
}

// Real là đường dẫn thật theo Windows, sau khi đi qua mọi junction và symlink.
// filepath.EvalSymlinks không dùng được ở đây vì nó coi junction là thư mục thường.
func Real(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	return RealHandle(h)
}

// RealHandle là Real cho một handle đang mở.
func RealHandle(h windows.Handle) (string, error) {
	buf := make([]uint16, 512)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if int(n) > len(buf) { // Windows trả về độ dài cần có
		buf = make([]uint16, n)
		n, err = windows.GetFinalPathNameByHandle(h, &buf[0], n, 0)
	}
	if err != nil {
		return "", err
	}
	s := windows.UTF16ToString(buf[:n])
	if u, ok := strings.CutPrefix(s, `\\?\UNC\`); ok {
		return `\\` + u, nil
	}
	return strings.TrimPrefix(s, `\\?\`), nil
}

func DiskOf(path string) (Disk, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return Disk{}, err
	}
	var avail, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &avail, &total, &free); err != nil {
		return Disk{}, err
	}
	d := Disk{Root: path, Drive: filepath.Base(strings.TrimRight(path, `\`)), Total: total, Free: avail}
	if v := filepath.VolumeName(path); len(path) <= 3 && v != "" {
		d.Drive = strings.ToUpper(v)
		buf := make([]uint16, 64)
		if windows.GetVolumeInformation(p, &buf[0], uint32(len(buf)), nil, nil, nil, nil, 0) == nil {
			d.Label = windows.UTF16ToString(buf)
		}
	}
	return d, nil
}

func Elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// Remote đúng với file chỉ có trên đám mây: đọc nội dung là bắt máy tải nó về.
func Remote(fi fs.FileInfo) bool {
	d, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&(windows.FILE_ATTRIBUTE_OFFLINE|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS|windows.FILE_ATTRIBUTE_RECALL_ON_OPEN) != 0
}
