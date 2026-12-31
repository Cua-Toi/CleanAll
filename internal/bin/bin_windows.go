package bin

import (
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	shell32         = windows.NewLazySystemDLL("shell32.dll")
	fileOperation   = shell32.NewProc("SHFileOperationW")
	queryRecycleBin = shell32.NewProc("SHQueryRecycleBinW")
)

type shFileOp struct { // SHFILEOPSTRUCTW
	hwnd     uintptr
	fn       uint32
	from, to *uint16
	flags    uint16
	aborted  int32
	mappings uintptr
	title    *uint16
}

type binInfo struct { // SHQUERYRBINFO
	cb          uint32
	size, items int64
}

// inBin là độ dài của C:\$Recycle.Bin\<SID>\$RXXXXXX.đuôi, nơi thư mục sẽ nằm.
const inBin = 80

// trash: longest là phần đường dẫn dài nhất bên trong thư mục. Đường dẫn quá dài thì Windows không cho vào Thùng rác được.
func trash(path string, longest int, _ bool) error {
	if max(len(windows.StringToUTF16(path)), inBin+len(filepath.Ext(path)))+longest > windows.MAX_PATH {
		return errBinPath
	}
	from, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0) // danh sách kết thúc bằng hai số 0
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Windows vẫn định xoá hẳn thì nó phải hỏi người dùng (FOF_WANTNUKEWARNING), không được im lặng làm.
	const remove, silent, noConfirm, undo, noErrorUI, warnNuke = 3, 0x4, 0x10, 0x40, 0x400, 0x4000
	op := shFileOp{fn: remove, from: &from[0], flags: silent | noConfirm | undo | noErrorUI | warnNuke}
	if code, _, _ := fileOperation.Call(uintptr(unsafe.Pointer(&op))); code != 0 || op.aborted != 0 {
		return i18n.E("{os} không chuyển được file vào Thùng rác (mã {code})", "os", osfs.Name, "code", int(code))
	}
	return nil
}

// room hỏi trước: Thùng rác bị tắt, hoặc quá nhỏ, thì Windows xoá hẳn file mới hay đẩy hẳn các file cũ trong đó đi.
func room(path string) (int64, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	mount := make([]uint16, windows.MAX_PATH+1)
	if err := windows.GetVolumePathName(p, &mount[0], uint32(len(mount))); err != nil {
		return 0, err
	}
	root := windows.UTF16ToString(mount)
	if t := windows.GetDriveType(&mount[0]); t != windows.DRIVE_FIXED {
		return 0, errBinOff
	}
	number := func(k registry.Key, path, name string) (uint64, bool) {
		h, err := registry.OpenKey(k, path, registry.QUERY_VALUE)
		if err != nil {
			return 0, false
		}
		defer h.Close()
		n, _, err := h.GetIntegerValue(name)
		return n, err == nil
	}
	for _, k := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		if n, _ := number(k, `Software\Microsoft\Windows\CurrentVersion\Policies\Explorer`, "NoRecycleFiles"); n != 0 {
			return 0, errBinOff
		}
	}
	d, err := osfs.DiskOf(root)
	if err != nil {
		return 0, err
	}
	const gb = 1 << 30
	limit := d.Total / 10 // mặc định của Windows: 10% của 40 GB đầu, 5% của phần còn lại
	if d.Total > 40*gb {
		limit = 4*gb + (d.Total-40*gb)/20
	}
	vol := make([]uint16, 64)
	if err := windows.GetVolumeNameForVolumeMountPoint(&mount[0], &vol[0], uint32(len(vol))); err == nil {
		s := windows.UTF16ToString(vol)
		if i := strings.Index(s, "{"); i >= 0 {
			key := `Software\Microsoft\Windows\CurrentVersion\Explorer\BitBucket\Volume\` + strings.TrimRight(s[i:], `\`)
			if n, _ := number(registry.CURRENT_USER, key, "NukeOnDelete"); n != 0 {
				return 0, errBinOff
			}
			if n, ok := number(registry.CURRENT_USER, key, "MaxCapacity"); ok {
				limit = n << 20
			}
		}
	}
	info := binInfo{}
	info.cb = uint32(unsafe.Sizeof(info))
	if r, _, _ := queryRecycleBin.Call(uintptr(unsafe.Pointer(&mount[0])), uintptr(unsafe.Pointer(&info))); r != 0 {
		info.size = 0 // Thùng rác chưa từng dùng thì chưa có gì để hỏi
	}
	return max(0, int64(limit)-info.size), nil
}
