package osfs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

var ErrLocked = errors.New("khoá đang được giữ")

// lockFile nằm ngoài thư mục tạm, vì macOS và chính CleanAll đều dọn thư mục đó. Hồ sơ giả thì khoá trong hồ sơ giả.
func lockFile(e Env, name string) (*os.File, error) {
	dir := filepath.Join(e.DataDir(), "locks")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(dir, name+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
}

// TryLock giữ khoá tên name cho tới khi gọi hàm trả về. Tiến trình chết thì hệ điều hành tự nhả.
func TryLock(e Env, name string) (func(), error) {
	f, err := lockFile(e, name)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, ErrLocked
	}
	return func() { f.Close() }, nil
}

// WithMutex chạy f khi giữ khoá liên tiến trình tên name. Chờ 10 giây không được thì trả lỗi và không chạy f.
func WithMutex(e Env, name string, f func() error) error {
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		unlock, err := TryLock(e, name)
		if err == nil {
			defer unlock()
			return f()
		}
		if !errors.Is(err, ErrLocked) || time.Now().After(end) {
			return fmt.Errorf("không lấy được khoá: %w", err)
		}
	}
}
