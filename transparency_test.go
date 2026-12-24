//go:build linux && (amd64 || arm64)

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The traced command must not notice that it is traced, and neither must the
// caller.

func TestSuccessIsSilent(t *testing.T) {
	t.Parallel()
	r := run(t, howcome("true"))
	if r.code != 0 || r.stdout != "" || r.stderr != "" {
		t.Errorf("%+v", r)
	}
}

func TestSameAsWithout(t *testing.T) {
	t.Parallel()
	scripts := map[string]string{
		"output":      "echo out; echo err >&2",
		"arguments":   `printf '[%s]' "$@"`,
		"environment": "env | grep -v ^_= | sort",
		"limits":      "ulimit -a | grep -v pending",
		"directory":   "pwd",
		"stdin":       "cat",
		"umask":       "umask",
		"group":       "ps -o pgid= -p $$ 2>/dev/null || true",
		"descriptors": "ls /proc/self/fd | wc -l",
		"ignored":     "grep SigIgn /proc/self/status",
		"blocked":     "grep SigBlk /proc/self/status",
		"pipeline":    "seq 1 20000 | sort -rn | head -3",
	}
	for name, script := range scripts {
		t.Run(name, func(t *testing.T) {
			args := []string{"-c", script, "sh", "a b", "", "*", "--help"}
			plain := exec.Command("sh", args...)
			traced := howcome(append([]string{"sh"}, args...)...)
			plain.Env = traced.Env
			plain.Stdin, traced.Stdin = strings.NewReader("text\n"), strings.NewReader("text\n")
			a, b := run(t, plain), run(t, traced)
			if a != b {
				t.Errorf("without:\n%+v\nwith:\n%+v", a, b)
			}
		})
	}
}

func TestExitStatus(t *testing.T) {
	t.Parallel()
	for _, want := range []int{1, 2, 42, 126, 127, 255} {
		if r := run(t, sh("exit "+strconv.Itoa(want))); r.code != want {
			t.Errorf("got %d, want %d", r.code, want)
		}
	}
	dir := t.TempDir()
	if r := run(t, howcome("no-such-command-anywhere")); r.code != 127 {
		t.Errorf("not found: %d", r.code)
	}
	if r := run(t, howcome(create(t, filepath.Join(dir, "x"), "", 0o644))); r.code != 126 {
		t.Errorf("not executable: %d", r.code)
	}
	for _, args := range [][]string{nil, {"--nonsense", "true"}, {"-o"}, {"-o", "/nonexistent/x", "true"}} {
		if r := run(t, howcome(args...)); r.code != 125 || r.stderr == "" {
			t.Errorf("%q: %+v", args, r)
		}
	}
}

func TestDeathBySignal(t *testing.T) {
	t.Parallel()
	for _, sig := range []syscall.Signal{unix.SIGTERM, unix.SIGKILL, unix.SIGSEGV, unix.SIGINT} {
		r := run(t, sh("kill -"+strconv.Itoa(int(sig))+" $$"))
		if r.signal != sig {
			t.Errorf("%v: %+v", sig, r)
		}
	}
}

func TestSignalIsPassedOn(t *testing.T) {
	t.Parallel()
	cmd := sh(`trap 'echo caught; exit 9' TERM; echo ready; while :; do sleep 0.05; done`)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 100)
	n, _ := pipe.Read(buf)
	if string(buf[:n]) != "ready\n" {
		t.Fatalf("%q", buf[:n])
	}
	_ = cmd.Process.Signal(unix.SIGTERM)
	n, _ = pipe.Read(buf)
	_ = cmd.Wait()
	if string(buf[:n]) != "caught\n" || cmd.ProcessState.ExitCode() != 9 {
		t.Errorf("%q, %v", buf[:n], cmd.ProcessState)
	}
}

func TestKillingItKillsTheCommand(t *testing.T) {
	t.Parallel()
	cmd := sh(`echo $$; exec sleep 60`)
	pipe, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 100)
	n, _ := pipe.Read(buf)
	pid, err := strconv.Atoi(strings.TrimSpace(string(buf[:n])))
	if err != nil {
		t.Fatal(err)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	for range 100 {
		if unix.Kill(pid, 0) == unix.ESRCH {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the command still runs")
}

// A background process must neither hold up the caller nor break when the
// command has ended.
func TestBackgroundProcess(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "result")
	begin := time.Now()
	r := run(t, sh(`(sleep 1; cat /dev/null; mkdir "$1.d"; echo works >"$1") >/dev/null 2>&1 & echo started`, file))
	if r.code != 0 || r.stdout != "started\n" {
		t.Errorf("%+v", r)
	}
	if d := time.Since(begin); d > 900*time.Millisecond {
		t.Errorf("waited %v for the background process", d)
	}
	for range 100 {
		if data, _ := os.ReadFile(file); string(data) == "works\n" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("the background process did not finish its work")
}

func TestUntracedChild(t *testing.T) {
	t.Parallel()
	if r := run(t, role("untraced-child")); r.stdout != "fine\n" {
		t.Errorf("%+v", r)
	}
}

func TestStopAndContinue(t *testing.T) {
	t.Parallel()
	cmd := sh(`echo ready; sleep 0.3; echo done`)
	stdout, _ := start(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	_ = cmd.Process.Signal(unix.SIGTSTP)
	time.Sleep(200 * time.Millisecond)
	_ = cmd.Process.Signal(unix.SIGCONT)
	timer := time.AfterFunc(10*time.Second, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	if err := cmd.Wait(); err != nil || stdout.String() != "ready\ndone\n" {
		t.Errorf("%v, %q", err, stdout)
	}
}

func TestManyThreadsAndProcesses(t *testing.T) {
	t.Parallel()
	r := run(t, sh(`for i in $(seq 1 200); do (cat /dev/null; :) & done; wait; echo ok`))
	if r.stdout != "ok\n" || r.code != 0 {
		t.Errorf("%+v", r)
	}
}
