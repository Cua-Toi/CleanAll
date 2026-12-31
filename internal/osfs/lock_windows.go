package osfs

import (
	"errors"
	"fmt"
	"runtime"
	"time"

	"golang.org/x/sys/windows"
)

// WithMutex chạy f khi giữ khoá liên tiến trình tên name. Chờ 10 giây không được thì trả lỗi và không chạy f.
func WithMutex(e Env, name string, f func() error) error {
	runtime.LockOSThread() // mutex của Windows thuộc về luồng
	defer runtime.UnlockOSThread()
	p, err := windows.UTF16PtrFromString(`Local\` + name + e.Tag())
	if err != nil {
		return err
	}
	h, err := windows.CreateMutex(nil, false, p) // đã có sẵn thì vẫn trả handle dùng được, kèm lỗi ERROR_ALREADY_EXISTS
	for i := 0; h == 0 && i < 200; i++ {         // cửa sổ quản trị đang giữ thì bị từ chối, nhưng nó chỉ giữ trong chốc lát
		time.Sleep(50 * time.Millisecond)
		h, err = windows.CreateMutex(nil, false, p)
	}
	if h == 0 {
		return fmt.Errorf("không lấy được khoá: %w", err)
	}
	defer windows.CloseHandle(h)
	if s, err := windows.WaitForSingleObject(h, 10_000); s != windows.WAIT_OBJECT_0 && s != windows.WAIT_ABANDONED {
		return fmt.Errorf("một cửa sổ CleanAll khác đang ghi, hãy thử lại (%v)", err)
	}
	defer windows.ReleaseMutex(h)
	return f()
}

var ErrLocked = errors.New("khoá đang được giữ")

// TryLock giữ khoá tên name cho tới khi gọi hàm trả về. Đang có nơi khác giữ thì trả ErrLocked ngay.
func TryLock(e Env, name string) (func(), error) {
	p, err := windows.UTF16PtrFromString(`Local\` + name + e.Tag())
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, p)
	if err != nil { // ERROR_ALREADY_EXISTS, hoặc bị từ chối vì tiến trình kia quyền cao hơn
		if h != 0 {
			windows.CloseHandle(h)
		}
		return nil, ErrLocked
	}
	return func() { windows.CloseHandle(h) }, nil
}
