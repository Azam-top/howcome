//go:build linux && (amd64 || arm64)

package explain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

func TestParseHexAddr(t *testing.T) {
	for in, want := range map[string]string{
		"0100007F:0BB8":                         "127.0.0.1:3000",
		"00000000000000000000000001000000:0050": "[::1]:80",
		"0000000000000000FFFF00000100007F:0050": "127.0.0.1:80",
	} {
		if got, ok := parseHexAddr(in); !ok || got.String() != want {
			t.Errorf("%s: %v %v", in, got, ok)
		}
	}
	for _, in := range []string{"", ":", "01:02", "zz:1", "0100007F", "0100007F:10000"} {
		if got, ok := parseHexAddr(in); ok {
			t.Errorf("%q: %v", in, got)
		}
	}
}

func TestDistance(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"config", "config", 0}, {"config", "confg", 1}, {"config", "cofnig", 1}, {"config", "conf", 2}, {"abc", "xyz", 3}, {"a", "abcdef", 3}} {
		if got := distance(c.a, c.b, 3); got != c.want {
			t.Errorf("%s %s: %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestMay(t *testing.T) {
	v := &view{uid: 1000, gid: 1000, groups: []int{10}}
	root := &view{caps: 1 << capDACOverride}
	for _, c := range []struct {
		v        *view
		uid, gid uint32
		mode     uint32
		want     uint32
		ok       bool
	}{
		{v, 1000, 0, 0o400, mayRead, true},
		{v, 1000, 0, 0o077, mayRead, false}, // the owner's bits decide even if others may
		{v, 0, 10, 0o040, mayRead, true},
		{v, 0, 0, 0o004, mayRead, true},
		{v, 0, 0, 0o640, mayRead, false},
		{root, 5, 5, 0, mayWrite, true},
		{root, 5, 5, unix.S_IFREG | 0o600, mayExec, false},
		{root, 5, 5, unix.S_IFREG | 0o100, mayExec, true},
	} {
		st := unix.Stat_t{Uid: c.uid, Gid: c.gid, Mode: c.mode}
		if got := c.v.may(&st, c.want); got != c.ok {
			t.Errorf("%+v", c)
		}
	}
}

func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{"/a/b.txt": "/a/b.txt", "a b": "'a b'", "it's": `'it'\''s'`, "$(rm x)": "'$(rm x)'", "": "''", "-rf": "'-rf'"} {
		if got := shellQuote(in); got != want {
			t.Errorf("%q: %s", in, got)
		}
	}
}

// Looking at a pipe or a device must neither block nor open it.
func TestSpecialFilesAreNotOpened(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := unix.Mkfifo(pipe, 0o700); err != nil {
		t.Skip(err)
	}
	if harmless(pipe) || harmless("/dev/null") {
		t.Error("would be opened")
	}
	for _, e := range []unix.Errno{unix.EACCES, unix.EPERM, unix.ENOEXEC, unix.ENOENT} {
		Call(Subject{PID: os.Getpid(), Call: &tracer.Call{Name: "execve", Op: tracer.OpExec, Path: pipe, Errno: e}})
	}
}

// Whatever a program does, an explanation must come out and nothing crash.
func FuzzCall(f *testing.F) {
	f.Add("/etc/passwd", "", uint8(tracer.OpOpen), uint8(unix.EACCES), uint64(0))
	f.Add("../x//./y", "/tmp", uint8(tracer.OpRename), uint8(unix.EPERM), uint64(unix.O_CREAT))
	f.Fuzz(func(t *testing.T, name, dir string, op, errno uint8, flags uint64) {
		if strings.Contains(name, "\x00") {
			return
		}
		c := &tracer.Call{Name: "x", Op: tracer.Op(op) % (tracer.OpWrite + 1), Errno: unix.Errno(errno), Path: name, Dir: dir, Path2: dir, Flags: flags, FD: -1}
		if got := Call(Subject{PID: os.Getpid(), Call: c}); got.Code == "" || got.Summary == "" {
			t.Errorf("%+v: %+v", c, got)
		}
	})
}
