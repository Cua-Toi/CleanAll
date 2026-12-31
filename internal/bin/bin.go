// Package bin chuyển file vào Thùng rác của hệ điều hành.
package bin

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"
	"unicode/utf16"

	"cleanall/internal/i18n"
	"cleanall/internal/osfs"
)

var (
	errBinOff  = i18n.Msg("ổ này không dùng Thùng rác")
	ErrSmall   = i18n.Msg("Thùng rác không đủ chỗ cho mục này")
	errBinPath = i18n.Msg("đường dẫn quá dài nên không vào được Thùng rác")
)

// Unlimited: hệ điều hành này không giới hạn Thùng rác.
const Unlimited = math.MaxInt64

// Room là số byte Thùng rác của ổ chứa path còn nhận được. Lỗi nghĩa là ổ đó không dùng Thùng rác.
func Room(env osfs.Env, path string) (int64, error) {
	if !env.Sandbox {
		return room(path)
	}
	n, err := strconv.ParseInt(env.Vars["binroom"], 10, 64) // chỉ để thử nghiệm
	if err != nil {
		return Unlimited, nil
	}
	es, _ := os.ReadDir(filepath.Join(env.DataDir(), "Trash"))
	for _, e := range es {
		_ = filepath.WalkDir(filepath.Join(env.DataDir(), "Trash", e.Name()), func(_ string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			fi, err := e.Info()
			if err == nil {
				n -= fi.Size()
			}
			return err
		})
	}
	return max(0, n), nil
}

// Trash chuyển một file hoặc cả một thư mục vào Thùng rác của hệ điều hành. Không chuyển được thì báo lỗi và để nguyên, không bao giờ xoá hẳn thay.
func Trash(env osfs.Env, path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	size, longest := fi.Size(), 0
	if fi.IsDir() {
		size = 0
		if err := filepath.WalkDir(path, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			fi, err := e.Info()
			if err == nil && !fi.IsDir() {
				size += fi.Size()
			}
			longest = max(longest, len(utf16.Encode([]rune(p)))-len(utf16.Encode([]rune(path))))
			return err
		}); err != nil {
			return err
		}
	}
	left, err := Room(env, path)
	if err != nil {
		return err
	}
	if size > left {
		return ErrSmall
	}
	if !env.Sandbox {
		if err := trash(path, longest, fi.IsDir()); err != nil {
			return err
		}
		if osfs.Exists(path) {
			return fmt.Errorf("%s", i18n.T("{os} không chuyển được file vào Thùng rác", "os", osfs.Name))
		}
		return nil
	}
	dir := filepath.Join(env.DataDir(), "Trash")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Rename(path, filepath.Join(dir, fmt.Sprintf("%d-%s", time.Now().UnixNano(), filepath.Base(path))))
}
