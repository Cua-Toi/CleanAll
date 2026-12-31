package osfs

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var scripts = map[string]bool{"node.exe": true, "bun.exe": true, "deno.exe": true}

var interpreters = map[string]bool{"node.exe": true, "bun.exe": true, "deno.exe": true, "python.exe": true, "python3.exe": true, "pythonw.exe": true, "py.exe": true}

func cmdline(h windows.Handle) string {
	buf := make([]byte, 64<<10)
	var n uint32
	if windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)), &n) != nil {
		return ""
	}
	return (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0])).String()
}

// workDir đọc thư mục đang làm việc của một tiến trình khác. Windows chỉ để nó trong bộ nhớ của chính tiến trình đó.
func workDir(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	read := func(from uintptr, to unsafe.Pointer, n uintptr) bool {
		var got uintptr
		return from != 0 && windows.ReadProcessMemory(h, from, (*byte)(to), n, &got) == nil && got == n
	}
	var info windows.PROCESS_BASIC_INFORMATION
	var peb windows.PEB
	var par windows.RTL_USER_PROCESS_PARAMETERS
	if windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil) != nil ||
		!read(uintptr(unsafe.Pointer(info.PebBaseAddress)), unsafe.Pointer(&peb), unsafe.Sizeof(peb)) ||
		!read(uintptr(unsafe.Pointer(peb.ProcessParameters)), unsafe.Pointer(&par), unsafe.Sizeof(par)) {
		return ""
	}
	s := par.CurrentDirectory.DosPath
	if s.Length == 0 || s.Length > 64<<10-2 {
		return ""
	}
	buf := make([]uint16, s.Length/2)
	if !read(uintptr(unsafe.Pointer(s.Buffer)), unsafe.Pointer(&buf[0]), uintptr(s.Length)) {
		return ""
	}
	return filepath.Clean(windows.UTF16ToString(buf))
}

// alive chỉ sai khi chắc chắn tiến trình đã thoát.
func alive(pid uint32) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return !errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	const stillActive = 259
	var code uint32
	return windows.GetExitCodeProcess(h, &code) != nil || code == stillActive
}

func Processes() ([]Proc, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []Proc
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		p := Proc{Name: strings.ToLower(windows.UTF16ToString(e.ExeFile[:]))}
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID); err == nil {
			buf := make([]uint16, 1024)
			n := uint32(len(buf))
			if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
				p.Path = filepath.Clean(windows.UTF16ToString(buf[:n]))
			}
			if interpreters[p.Name] {
				p.Cmd = cmdline(h)
			}
			windows.CloseHandle(h)
		}
		if scripts[p.Name] {
			p.Dir = workDir(e.ProcessID)
			if p.Cmd == "" || p.Dir == "" { // vừa thoát, vừa khởi động, hoặc của tài khoản khác
				if !alive(e.ProcessID) {
					continue
				}
				time.Sleep(50 * time.Millisecond)
				if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID); err == nil {
					p.Cmd = cmdline(h)
					windows.CloseHandle(h)
				}
				if p.Dir = workDir(e.ProcessID); (p.Cmd == "" || p.Dir == "") && !alive(e.ProcessID) {
					continue
				}
			}
			p.Blind = p.Cmd == "" || p.Dir == ""
			argv, _ := windows.DecomposeCommandLine(p.Cmd)
			p.Uses = usedPaths(p.Dir, argv)
		}
		out = append(out, p)
	}
	if len(out) == 0 { // không thể không có tiến trình nào; danh sách rỗng sẽ bị hiểu là mọi ứng dụng đã đóng
		return nil, errors.New("không đọc được danh sách tiến trình")
	}
	return out, nil
}
