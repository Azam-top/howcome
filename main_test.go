//go:build linux && (amd64 || arm64)

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// These tests run the real program on real failures.

var binary string // the program under test
var self string   // this test program, which can play the failing command

func TestMain(m *testing.M) {
	if role := os.Getenv("HOWCOME_TEST_ROLE"); role != "" {
		play(role, os.Args[1:])
		return
	}
	dir, err := os.MkdirTemp("", "howcome")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "howcome")
	self, _ = os.Executable()
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "cannot build the program under test:", err)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// play makes this process fail in a way that shell commands cannot.
func play(role string, args []string) {
	switch role {
	case "map-truncated":
		f, _ := os.CreateTemp("", "map")
		defer os.Remove(f.Name())
		_ = f.Truncate(8192)
		mem, err := unix.Mmap(int(f.Fd()), 0, 8192, unix.PROT_READ, unix.MAP_SHARED)
		if err != nil {
			panic(err)
		}
		_ = f.Truncate(0)
		// The Go runtime would turn the signal into a panic.
		var act [4]uint64
		_, _, _ = unix.RawSyscall6(unix.SYS_RT_SIGACTION, uintptr(unix.SIGBUS), uintptr(unsafe.Pointer(&act)), 0, 8, 0, 0)
		fmt.Println(mem[5000])
	case "lock":
		f, _ := os.Open(args[0])
		if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
			fmt.Fprintln(os.Stderr, "could not get the lock")
			os.Exit(1)
		}
		fmt.Println("locked")
		time.Sleep(time.Minute)
	case "untraced-child":
		// A child made with CLONE_UNTRACED must still work.
		attr := &syscall.ProcAttr{Files: []uintptr{0, 1, 2}, Sys: &syscall.SysProcAttr{Cloneflags: unix.CLONE_UNTRACED}}
		pid, err := syscall.ForkExec("/bin/sh", []string{"sh", "-c", "cat /dev/null && echo fine"}, attr)
		if err != nil {
			panic(err)
		}
		_, _ = syscall.Wait4(pid, nil, 0, nil)
	case "dial":
		_, err := net.Dial("tcp", args[0])
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	case "many-failures":
		for i := range 200000 {
			_, _ = os.Open("/nonexistent/" + strconv.Itoa(i))
		}
		fmt.Fprintln(os.Stderr, "assertion failed")
		os.Exit(1)
	case "forbidden-call":
		_ = unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
		filter := []unix.SockFilter{
			{Code: unix.BPF_LD | unix.BPF_W | unix.BPF_ABS},
			{Code: unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K, K: unix.SYS_UNAME, Jf: 1},
			{Code: unix.BPF_RET, K: unix.SECCOMP_RET_KILL_PROCESS},
			{Code: unix.BPF_RET, K: unix.SECCOMP_RET_ALLOW},
		}
		prog := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
		_, _, _ = unix.RawSyscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_TSYNC, uintptr(unsafe.Pointer(&prog)))
		_ = unix.Uname(new(unix.Utsname))
	case "mkdir": // some versions of the command look first and never make the call
		fmt.Fprintln(os.Stderr, os.Mkdir(args[0], 0o755))
		os.Exit(1)
	case "quiet":
		_, _ = os.Open(args[0])
		os.Exit(3)
	}
}

type result struct {
	stdout, stderr string
	code           int
	signal         syscall.Signal
}

func start(cmd *exec.Cmd) (*bytes.Buffer, *bytes.Buffer) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	return &stdout, &stderr
}

func run(t *testing.T, cmd *exec.Cmd) result {
	t.Helper()
	stdout, stderr := start(cmd)
	cmd.WaitDelay = 5 * time.Second // a process left behind may keep the pipes open
	timer := time.AfterFunc(30*time.Second, func() {
		t.Errorf("no end after 30 seconds: %q", cmd.Args)
		_ = cmd.Process.Kill()
	})
	defer timer.Stop()
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	r := result{stdout: stdout.String(), stderr: stderr.String(), code: cmd.ProcessState.ExitCode()}
	if ws := cmd.ProcessState.Sys().(syscall.WaitStatus); ws.Signaled() {
		r.signal = ws.Signal()
	}
	return r
}

func howcome(args ...string) *exec.Cmd {
	cmd := exec.Command(binary, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd
}

func sh(script string, args ...string) *exec.Cmd {
	return howcome(append([]string{"sh", "-c", script, "sh"}, args...)...)
}

func role(name string, args ...string) *exec.Cmd {
	cmd := howcome(append([]string{self}, args...)...)
	cmd.Env = append(cmd.Env, "HOWCOME_TEST_ROLE="+name)
	return cmd
}

type jsonReport struct {
	Schema     int
	Started    bool
	ExitStatus *int `json:"exit_status"`
	Signal     string
	Problem    string `json:"internal_error"`
	Finding    *struct {
		Code, Certainty, Summary, Process, Call, Error, Path, Address, Printed string
		Facts, Suggestions                                                     []string
	}
}

// diagnosis runs a command made by howcome, sh or role with --json.
func diagnosis(t *testing.T, cmd *exec.Cmd) jsonReport {
	t.Helper()
	file := filepath.Join(t.TempDir(), "report.json")
	cmd.Args = slices.Insert(cmd.Args, 1, "--json", "--output", file)
	r := run(t, cmd)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var rep jsonReport
	if err := json.Unmarshal(data, &rep); err != nil {
		t.Fatalf("%v in %q; stderr: %s", err, data, r.stderr)
	}
	if rep.Problem != "" {
		t.Errorf("internal error: %s", rep.Problem)
	}
	return rep
}

// expect checks the code and certainty of a finding and that its facts and
// summary mention all of the given words.
func expect(t *testing.T, rep jsonReport, code, certainty string, words ...string) {
	t.Helper()
	f := rep.Finding
	if f == nil {
		t.Fatalf("nothing found, want %s", code)
	}
	if f.Code != code || f.Certainty != certainty {
		t.Errorf("got %s (%s), want %s (%s)", f.Code, f.Certainty, code, certainty)
	}
	text := f.Summary + "\n" + strings.Join(f.Facts, "\n") + "\n" + strings.Join(f.Suggestions, "\n")
	for _, w := range words {
		if !strings.Contains(text, w) {
			t.Errorf("%q is not mentioned", w)
		}
	}
	if t.Failed() {
		t.Logf("%+v", *f)
	}
}

func skipAsRoot(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may do this")
	}
}

func need(t *testing.T, program string) {
	if _, err := exec.LookPath(program); err != nil {
		t.Skip(program, "is not installed")
	}
}

func create(t *testing.T, name, text string, mode os.FileMode) string {
	t.Helper()
	if err := os.WriteFile(name, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name, mode); err != nil {
		t.Fatal(err)
	}
	return name
}
