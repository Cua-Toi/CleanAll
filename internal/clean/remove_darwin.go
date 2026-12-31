package clean

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"cleanall/internal/guard"
	"cleanall/internal/osfs"
)

// macOS cho xoá cả file đang mở, nên phải hỏi hệ thống xem những file nào đang mở hoặc đang được ánh xạ vào bộ nhớ.
// lsof chỉ thấy tiến trình của chính tài khoản này, đủ vì CleanAll chỉ đụng tới file của tài khoản này.
const lsofEvery = 5 * time.Second

var lsof = "/usr/sbin/lsof" // test thay bằng lệnh hỏng

var open struct {
	sync.Mutex
	at    time.Time
	paths []string // đã đưa về một dạng và xếp thứ tự
}

func openFiles(ctx context.Context) ([]string, error) {
	open.Lock()
	defer open.Unlock()
	if time.Since(open.at) < lsofEvery {
		return open.paths, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	start := time.Now() // -b: không chạm vào ổ, để một ổ mạng đang treo không giữ lsof lại
	cmd := exec.CommandContext(ctx, lsof, "-b", "-n", "-P", "-w", "-u", strconv.Itoa(os.Getuid()), "-F", "n")
	cmd.Env = []string{"LC_ALL=en_US.UTF-8", "PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
	out, _ := cmd.Output() // lsof trả mã lỗi cả khi chỉ có một tiến trình vừa thoát giữa chừng
	if ctx.Err() != nil {
		return nil, errNoList
	}
	paths, self := []string{}, false
	for _, l := range bytes.Split(out, []byte("\n")) {
		if len(l) > 2 && l[0] == 'n' && l[1] == '/' {
			paths = append(paths, osfs.Fold(osfs.Unescape(string(l[1:]))))
		}
		self = self || string(l) == "p"+strconv.Itoa(os.Getpid())
	}
	if !self || len(paths) == 0 { // danh sách mà thiếu cả chính CleanAll thì không tin được
		return nil, errNoList
	}
	sort.Strings(paths)
	open.at, open.paths = start, paths
	return paths, nil
}

// inUse đúng khi chính path hoặc thứ gì bên trong nó đang được mở.
func inUse(ctx context.Context, path string) error {
	paths, err := openFiles(ctx)
	if err != nil {
		return err
	}
	real, err := osfs.Real(path)
	if err != nil {
		return err
	}
	p := osfs.Fold(real)
	has := func(prefix string, whole bool) bool {
		i := sort.SearchStrings(paths, prefix)
		return i < len(paths) && (paths[i] == prefix || !whole && strings.HasPrefix(paths[i], prefix))
	}
	if has(p, true) || has(p+"/", false) {
		return errBusy
	}
	return nil
}

func removeFile(ctx context.Context, p, parent string, shared bool) error {
	if err := probeFile(ctx, p, parent, shared); err != nil {
		return err
	}
	return os.Remove(p)
}

// probeFile trả lỗi nếu file đang được dùng, còn hardlink ở nơi khác, hoặc thư mục cha không còn là nơi đã kiểm tra.
func probeFile(ctx context.Context, p, parent string, shared bool) error {
	if !shared {
		if _, n, err := osfs.Links(p); err != nil {
			return err
		} else if n > 1 {
			return errShared
		}
	}
	if err := inUse(ctx, p); err != nil {
		return err
	}
	if now, err := osfs.Real(filepath.Dir(p)); err != nil || !osfs.Same(now, parent) { // lsof mất vài trăm mili giây, đủ để thư mục cha bị tráo
		return guard.ErrLink
	}
	return nil
}

func classify(err error) error {
	if errors.Is(err, syscall.EBUSY) || errors.Is(err, syscall.ETXTBSY) {
		return errBusy
	}
	return err
}

func unsupported(error) bool { return false }

// probe trả lỗi nếu cây có file đang được dùng hoặc còn hardlink ở nơi khác.
func probe(ctx context.Context, dir string, shared bool) error {
	if !shared {
		err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
			if err == nil {
				err = ctx.Err()
			}
			if err != nil || !e.Type().IsRegular() {
				return err
			}
			if _, n, err := osfs.Links(p); err != nil {
				return err
			} else if n > 1 {
				return errShared
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return inUse(ctx, dir)
}

// sameDir đúng khi thư mục đang mở chính là dir, không phải nơi mà một symlink vừa tráo vào trỏ tới.
func sameDir(r *os.Root, dir, _ string) bool {
	in, err := r.Stat(".")
	if err != nil {
		return false
	}
	out, err := os.Lstat(dir)
	return err == nil && out.IsDir() && os.SameFile(in, out)
}
