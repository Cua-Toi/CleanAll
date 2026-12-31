package osfs

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// ps hỏi mọi tiến trình, hoặc chỉ các pid đưa vào.
func ps(column string, pids ...string) (map[string]string, error) {
	args := []string{"-axww", "-o", "pid=," + column + "="}
	if len(pids) > 0 {
		args = []string{"-ww", "-o", "pid=," + column + "=", "-p", strings.Join(pids, ",")}
	}
	b, err := exec.Command("/bin/ps", args...).Output()
	if err != nil && len(pids) == 0 { // hỏi riêng mà có pid vừa thoát thì ps cũng trả mã lỗi
		return nil, err
	}
	out := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if pid, rest, ok := strings.Cut(strings.TrimSpace(l), " "); ok {
			out[pid] = strings.TrimSpace(rest)
		}
	}
	return out, nil
}

// procArgs hỏi thẳng nhân đường dẫn file chạy và từng tham số. Tên mà ps in ra là thứ tiến trình tự đặt được: npm đổi thành
// "npm install", Next.js thành "next-server"; ps cũng nối tham số bằng dấu cách nên không biết đường dẫn có dấu cách hết ở đâu.
func procArgs(pid string) (string, []string) {
	n, err := strconv.Atoi(pid)
	if err != nil {
		return "", nil
	}
	b, err := unix.SysctlRaw("kern.procargs2", n)
	if err != nil {
		return "", nil
	}
	return parseArgs(b)
}

// parseArgs: 4 byte số tham số, đường dẫn file chạy, vài byte 0 đệm, các tham số, rồi tới biến môi trường (không đọc tới).
func parseArgs(b []byte) (string, []string) {
	if len(b) < 5 {
		return "", nil
	}
	n := int(binary.NativeEndian.Uint32(b))
	path, rest, _ := bytes.Cut(b[4:], []byte{0})
	rest = bytes.TrimLeft(rest, "\x00")
	var argv []string
	for len(argv) < n && len(rest) > 0 {
		var a []byte
		a, rest, _ = bytes.Cut(rest, []byte{0})
		argv = append(argv, string(a))
	}
	return string(path), argv
}

// gone đúng khi tiến trình đã hết hoặc đang thoát. Hỏi ps rồi mới hỏi lsof, nên lệnh node chạy chớp nhoáng hay rơi vào khoảng giữa.
func gone(pid string) bool {
	n, err := strconv.Atoi(pid)
	if err != nil {
		return true
	}
	k, err := unix.SysctlKinfoProc("kern.proc.pid", n)
	if err != nil { // nhân trả về rỗng khi không còn tiến trình đó
		return errors.Is(unix.Kill(n, 0), unix.ESRCH)
	}
	const zombie, exiting = 5, 0x2000 // SZOMB, P_WEXIT
	return k.Proc.P_stat == zombie || k.Proc.P_flag&exiting != 0
}

// workDirs cho biết các tiến trình này đang làm việc ở thư mục nào.
func workDirs(pids []string) map[string]string {
	out := map[string]string{}
	if len(pids) == 0 {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", "-b", "-n", "-P", "-w", "-a", "-d", "cwd", "-p", strings.Join(pids, ","), "-F", "n")
	cmd.Env = []string{"LC_ALL=en_US.UTF-8", "PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
	b, _ := cmd.Output() // một tiến trình vừa thoát cũng làm lsof trả mã lỗi
	pid := ""
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "p") {
			pid = l[1:]
		} else if strings.HasPrefix(l, "n/") {
			out[pid] = Unescape(l[1:])
		}
	}
	return out
}

// Unescape đổi \xNN mà lsof dùng cho ký tự nó không in được về lại byte thật.
func Unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) && s[i+1] == 'x' {
			if n, err := strconv.ParseUint(s[i+2:i+4], 16, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		if s[i] == '\\' && i+1 < len(s) && s[i+1] == '\\' {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func Processes() ([]Proc, error) {
	paths, err := ps("comm")
	if err != nil {
		return nil, err
	}
	args, err := ps("args")
	if err != nil {
		return nil, err
	}
	if len(paths) < 5 { // luôn có hàng trăm tiến trình; danh sách rỗng sẽ bị hiểu là mọi ứng dụng đã đóng
		return nil, errors.New("không đọc được danh sách tiến trình")
	}
	var out []Proc
	var js []string
	at, argv := map[string]int{}, map[string][]string{}
	for pid, p := range paths {
		real, av := procArgs(pid)
		if filepath.IsAbs(real) || real != "" && !filepath.IsAbs(p) { // chạy bằng "./node" thì chỉ có đường dẫn tương đối
			p = real
		}
		x := Proc{Name: strings.ToLower(filepath.Base(p)), Path: p}
		script := x.Name == "node" || x.Name == "bun" || x.Name == "deno"
		if script || strings.HasPrefix(x.Name, "python") || x.Name == "java" || x.Name == "ruby" {
			x.Cmd = args[pid]
			x.Uses = usedPaths("", av)
		}
		if script {
			js = append(js, pid)
			at[pid], argv[pid] = len(out), av
		}
		out = append(out, x)
	}
	dirs, left := workDirs(js), map[int]bool{}
	fill := func(pids []string) (blind []string) {
		for _, pid := range pids {
			p := &out[at[pid]]
			p.Cmd, p.Dir = args[pid], dirs[pid]
			p.Uses = usedPaths(p.Dir, argv[pid])
			if p.Blind = p.Cmd == "" || p.Dir == ""; !p.Blind {
				continue
			}
			if gone(pid) {
				left[at[pid]] = true
			} else {
				blind = append(blind, pid)
			}
		}
		return
	}
	if again := fill(js); len(again) > 0 { // vừa mở hoặc sắp thoát thì chốc nữa là rõ
		time.Sleep(50 * time.Millisecond)
		args, _ = ps("args", again...)
		dirs = workDirs(again)
		for _, pid := range again {
			if _, av := procArgs(pid); av != nil {
				argv[pid] = av
			}
		}
		fill(again)
	}
	kept := out[:0]
	for i, p := range out {
		if !left[i] {
			kept = append(kept, p)
		}
	}
	return kept, nil
}
