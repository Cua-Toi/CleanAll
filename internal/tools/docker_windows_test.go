package tools

import (
	"context"
	"net"
	"net/http"
	"os"
	"strconv"
	"testing"

	"github.com/Microsoft/go-winio"
)

// Docker thật trên Windows nghe ở named pipe chứ không phải TCP.
func TestNamedPipe(t *testing.T) {
	at := `\\.\pipe\cleanall-test-` + strconv.Itoa(os.Getpid())
	l, err := winio.ListenPipe(at, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	d := sample()
	go http.Serve(l, d)
	e := engine{at, &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return dialLocal(ctx, at) }}}}
	ctx, stop := context.WithTimeout(context.Background(), 20e9)
	defer stop()
	ts, err := e.find(ctx, now)
	if err != nil || len(ts) != 10 {
		t.Fatal(len(ts), err)
	}
	x := byName(ts, "mo-coi")
	_, err = e.remove(ctx, x.Rule, x.Name, x.Newest)
	left := 0
	d.Edit(func() { left = len(d.Volumes) })
	if err != nil || left != 5 {
		t.Fatal(left, err)
	}
}
