package clean

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"

	"golang.org/x/sys/windows"
)

// removeFile xoá một file khi chắc chắn không ai đang mở nó. os.Remove vẫn xoá được file mà ứng dụng
// mở kèm FILE_SHARE_DELETE, và ứng dụng đó sẽ mất dữ liệu khi đóng.
func removeFile(_ context.Context, p, parent string, shared bool) error {
	return classify(dispose(p, parent, shared, true))
}

// dispose mở file độc quyền rồi đánh dấu xoá. really=false thì gỡ dấu ngay: Windows đã trả lời là xoá được
// hay không mà file vẫn còn nguyên. Chỉ cách hỏi này lộ ra exe đang chạy, DLL đã nạp và file ánh xạ bộ nhớ,
// vì chúng không còn handle nào để đụng.
//
// shared=false thì từ chối file còn hardlink ở nơi khác: khi đó Windows cho đánh dấu xoá cả file đang được nạp.
//
// parent là nơi thật của thư mục cha lúc nó qua lớp bảo vệ: file mở được mà nằm chỗ khác thì đường dẫn vừa bị tráo.
func dispose(p, parent string, shared, really bool) error {
	n, err := windows.UTF16PtrFromString(`\\?\` + p) // không để Win32 hiểu nhầm tên như "nul"
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(n, windows.DELETE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if parent != "" {
		if real, err := osfs.RealHandle(h); err != nil || !osfs.Same(filepath.Dir(real), parent) {
			return guard.ErrLink
		}
	}
	if !shared {
		var fi windows.ByHandleFileInformation
		if err := windows.GetFileInformationByHandle(h, &fi); err != nil {
			return err
		}
		if fi.NumberOfLinks > 1 {
			return errShared
		}
	}
	const del, ignoreReadOnly = 1, 0x10 // FILE_DISPOSITION_INFO_EX.Flags
	set := func(flags uint32) error {
		return windows.SetFileInformationByHandle(h, windows.FileDispositionInfoEx, (*byte)(unsafe.Pointer(&flags)), 4)
	}
	if err := set(del | ignoreReadOnly); err != nil {
		if errors.Is(err, os.ErrPermission) { // file vẫn đang được nạp hay ánh xạ
			return errBusy
		}
		return err
	}
	if !really {
		if err := set(0); err != nil {
			return fmt.Errorf("%w: %v", errUnmark, err)
		}
	}
	return nil
}

// held tìm chương trình đang chạy qua một tên khác của cùng file: khi đó Windows vẫn cho đánh dấu xoá, nhưng không cho ghi.
func held(p string, shared bool) error {
	if !shared {
		return nil
	}
	if _, n, err := osfs.Links(p); err != nil || n < 2 {
		return classify(err)
	}
	n, err := windows.UTF16PtrFromString(`\\?\` + p)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(n, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err == nil {
		windows.CloseHandle(h)
	} else if err = classify(err); errors.Is(err, errBusy) {
		return err
	}
	return nil
}

func classify(err error) error {
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_USER_MAPPED_FILE) {
		return errBusy
	}
	return err
}

// probe trả lỗi nếu có file nào trong cây không xoá được ngay lúc này. Đổi tên thư mục không đủ để biết:
// Windows vẫn cho đổi tên thư mục chứa chương trình đang chạy, rồi mọi file dữ liệu cạnh nó sẽ bị xoá.
func probe(ctx context.Context, dir string, shared bool) error {
	return filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			return err
		}
		fi, err := e.Info()
		if err != nil {
			return err
		}
		if osfs.IsReparse(fi) {
			if e.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if fi.IsDir() {
			return nil
		}
		if err := dispose(p, "", shared, false); err != nil {
			return classify(err)
		}
		return held(p, shared)
	})
}

func unsupported(err error) bool {
	return errors.Is(err, windows.ERROR_INVALID_PARAMETER) || errors.Is(err, windows.ERROR_NOT_SUPPORTED) || errors.Is(err, windows.ERROR_INVALID_FUNCTION)
}

// sameDir đúng khi thư mục đang mở nằm đúng ở want.
func sameDir(r *os.Root, _, want string) bool {
	f, err := r.Open(".")
	if err != nil {
		return false
	}
	defer f.Close()
	real, err := osfs.RealHandle(windows.Handle(f.Fd()))
	return err == nil && osfs.Same(real, want)
}

// probeFile trả lỗi nếu file đang được dùng. Ổ không hỏi trước được (FAT, exFAT) thì để chính Windows từ chối lúc chuyển vào Thùng rác.
func probeFile(_ context.Context, p, parent string, shared bool) error {
	if err := dispose(p, parent, shared, false); err != nil && !unsupported(err) {
		return classify(err)
	}
	return held(p, shared)
}
