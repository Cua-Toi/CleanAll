package osfs

import (
	"encoding/binary"
	"os/exec"
	"slices"
	"strconv"
	"testing"
)

func TestParseArgs(t *testing.T) {
	pack := func(n uint32, s string) []byte { return append(binary.NativeEndian.AppendUint32(nil, n), s...) }
	for _, c := range []struct {
		name string
		raw  []byte
		path string
		argv []string
	}{
		{"có dấu cách, không lấn sang biến môi trường", pack(3, "/bin/node\x00\x00\x00\x00node\x00/a b/c d.js\x00--x\x00HOME=/Users/a\x00"), "/bin/node", []string{"node", "/a b/c d.js", "--x"}},
		{"tham số rỗng ở giữa", pack(3, "/bin/node\x00node\x00\x00/a\x00K=1\x00"), "/bin/node", []string{"node", "", "/a"}},
		{"bị cắt giữa chừng", pack(9, "/bin/node\x00node\x00/a"), "/bin/node", []string{"node", "/a"}},
		{"không có gì", []byte{1, 0, 0, 0}, "", nil},
	} {
		if p, av := parseArgs(c.raw); p != c.path || !slices.Equal(av, c.argv) {
			t.Errorf("%s: %q %q", c.name, p, av)
		}
	}
}

func TestGone(t *testing.T) {
	c := exec.Command("/bin/sleep", "60")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	pid := strconv.Itoa(c.Process.Pid)
	if gone(pid) || gone("1") { // tiến trình của root không cho gửi tín hiệu nhưng vẫn đang sống
		t.Error("còn sống mà bảo đã thoát")
	}
	c.Process.Kill()
	c.Wait()
	if !gone(pid) {
		t.Error("đã thoát mà bảo còn sống")
	}
}
