//go:build linux && (amd64 || arm64)

package diagnose

import (
	"net/netip"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

func open(path string, e unix.Errno) *tracer.Call {
	return &tracer.Call{Name: "openat", Op: tracer.OpOpen, Errno: e, Path: path, Dir: "/work"}
}

func TestMatch(t *testing.T) {
	bind := &tracer.Call{Name: "bind", Op: tracer.OpBind, Errno: unix.EADDRINUSE, Addr: &tracer.Addr{IP: netip.MustParseAddrPort("0.0.0.0:3000")}}
	a, b, c := open("/x/a.txt", unix.ENOENT), open("/x/b.txt", unix.ENOENT), open("/x/c.txt", unix.EACCES)
	for _, tt := range []struct {
		line      string
		calls     []*tracer.Call
		want      *tracer.Call
		certainty Certainty
	}{
		{"cat: /x/a.txt: No such file or directory", []*tracer.Call{a, b}, a, Matched},
		{"open: No such file or directory", []*tracer.Call{a, b}, b, Matched},
		{"open: No such file or directory", []*tracer.Call{a, b, c}, b, Likely},
		{"open: Permission denied", []*tracer.Call{a, c, b}, c, Matched},
		{"PermissionError: [Errno 13] 'c.txt'", []*tracer.Call{a, c}, c, Matched},
		{"failed (os error 13)", []*tracer.Call{a, c}, c, Matched},
		{"code: 'EACCES'", []*tracer.Call{c, a}, c, Matched},
		{"/other/file: Permission denied", []*tracer.Call{c}, c, Likely},
		{"warning: /x/c.txt: Permission denied", []*tracer.Call{c}, c, Likely},
		{"Port 3000 is already in use", []*tracer.Call{bind, a}, bind, Matched},
		{"Port 30001 is already in use", []*tracer.Call{bind}, nil, ""},
		{"module a.txt.gz not found", []*tracer.Call{a}, nil, ""},
		{"could not load a.txt", []*tracer.Call{a, b}, a, Matched},
		{"loading a.txt", []*tracer.Call{a}, nil, ""},
		{"command not found", []*tracer.Call{a}, nil, ""},
		{"Disk quota exceeded", []*tracer.Call{a, c}, nil, ""},
	} {
		var failures []failure
		for _, call := range tt.calls {
			call.Time = time.Now()
			failures = append(failures, failure{Call: call})
		}
		m, _ := match(tt.line, failures, time.Now())
		if m.call.Call != tt.want || m.certainty != tt.certainty {
			t.Errorf("%q: got %+v (%s), want %+v (%s)", tt.line, m.call.Call, m.certainty, tt.want, tt.certainty)
		}
	}
}

func TestChoose(t *testing.T) {
	now := time.Now()
	found := func(rank, after int) *candidate { return &candidate{rank: rank, at: now.Add(time.Duration(after))} }
	early, late, crash := found(rankError, 1), found(rankError, 5), found(rankFatal, 1)
	for name, tt := range map[string]struct {
		program  string
		own      *candidate
		children []ended
		code     int
		want     *candidate
	}{
		"nothing":                      {"make", nil, nil, 1, nil},
		"last of two":                  {"make", nil, []ended{{1, now, early}, {1, now, late}}, 2, late},
		"status decides":               {"make", nil, []ended{{3, now, early}, {1, now, late}}, 3, early},
		"shell carried on":             {"sh", nil, []ended{{1, now, early}, {1, now.Add(9), nil}}, 1, nil},
		"shell carried on after own":   {"bash", early, []ended{{1, now.Add(9), nil}}, 1, nil},
		"shell's own":                  {"bash", late, []ended{{1, now, nil}}, 127, late},
		"recovered crash, later error": {"make", late, []ended{{139, now, crash}}, 1, late},
		"crash":                        {"sh", nil, []ended{{139, now, crash}}, 139, crash},
	} {
		st := &state{proc: &tracer.Process{Name: tt.program}, best: tt.own, children: tt.children}
		if got := choose(st, tt.code); got != tt.want {
			t.Errorf("%s: got %+v, want %+v", name, got, tt.want)
		}
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"plain ü 漢": "plain ü 漢", "\x1b[1;31mred\x1b[0m": "red", "\x1b]8;;http://x\x07link\x1b]8;;\x1b\\": "link",
		"a\x00b\rc\x7f": "abc", "x\u202ey": "xy", "\xff\xfe": "", "\x1b": "", "a\tb": "a b", "\u009b31m": "31m",
	} {
		if got := Clean(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestNoise(t *testing.T) {
	for path, want := range map[string]bool{
		"/usr/share/locale/de/LC_MESSAGES/libc.mo":     true,
		"/usr/share/coreutils/locales/false/en-US.ftl": true,
		"/etc/ld.so.preload":                           true,
		"/srv/app/config.yml":                          false,
	} {
		if noise(open(path, unix.ENOENT)) != want {
			t.Error(path)
		}
	}
}

func FuzzLine(f *testing.F) {
	f.Add("cat: /x/a: Permission denied", "/x/a")
	f.Add("a.", "a")
	f.Fuzz(func(t *testing.T, line, path string) {
		call := open(path, unix.EACCES)
		_, _ = match(Clean(line), []failure{{Call: call}}, time.Now())
	})
}
