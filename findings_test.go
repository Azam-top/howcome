//go:build linux && (amd64 || arm64)

package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// Every kind of failure the documentation lists is caused here for real.

func TestPaths(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	create(t, filepath.Join(dir, "Config.json"), "{}", 0o644)
	create(t, filepath.Join(dir, "secret"), "x", 0)
	create(t, filepath.Join(dir, "file"), "x", 0o644)
	_ = os.Symlink("gone", filepath.Join(dir, "link"))
	_ = os.Symlink("loop", filepath.Join(dir, "loop"))
	_ = os.Mkdir(filepath.Join(dir, "closed"), 0o700)
	create(t, filepath.Join(dir, "closed", "inside"), "x", 0o644)
	_ = os.Chmod(filepath.Join(dir, "closed"), 0)
	_ = os.Mkdir(filepath.Join(dir, "fixed"), 0o555)
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "closed"), 0o700) })

	for _, c := range []struct {
		script, code string
		root         bool // fails for root as well
		words        []string
	}{
		{"cat config.json", "not-found", true, []string{"Config.json", "relative to " + dir}},
		{"cat a/b/c", "not-found", true, []string{"The directory " + dir + "/a does not exist"}},
		{"cat link", "dangling-link", true, []string{"symbolic link to gone"}},
		{"cat loop", "link-loop", true, []string{"in a circle"}},
		{"cat file/x", "not-a-directory", true, []string{dir + "/file is a regular file"}},
		{"cat '~/x'", "not-found", true, []string{"taken literally"}},
		{"cat 'file '", "not-found", true, []string{"white space"}},
		{"cat secret", "permission-denied", false, []string{"mode 0000", "may not read it"}},
		{"cat closed/inside", "permission-denied", false, []string{dir + "/closed", "may not pass through"}},
		{"touch fixed/new", "permission-denied", false, []string{"write access to the directory " + dir + "/fixed"}},
		{"mkdir fixed/new", "permission-denied", false, []string{"write access to the directory"}},
		{"tar cf fixed/x.tar file", "permission-denied", false, []string{"write access to the directory"}},
		{"mkdir -p full/child && rmdir full", "directory-not-empty", true, []string{"child"}},
		{"cat " + strings.Repeat("x", 256), "name-too-long", true, []string{"longest part 256"}},
		{"rmdir .", "", true, nil},
		{"rmdir closed/..", "", false, nil},
		{"rm /etc/passwd </dev/null", "permission-denied", false, []string{"/etc"}},
		{"mkdir gone1; cd gone1; rmdir ../gone1; cat x", "working-directory-deleted", true, []string{"has been deleted"}},
		{"ln file /dev/shm/howcome-test", "different-filesystems", true, []string{"/dev/shm"}},
	} {
		t.Run(c.script, func(t *testing.T) {
			t.Parallel()
			if !c.root {
				skipAsRoot(t)
			}
			cmd := sh(c.script)
			cmd.Dir = dir
			rep := diagnosis(t, cmd)
			if c.code == "" {
				return // only has to be survived
			}
			expect(t, rep, c.code, "matched", c.words...)
		})
	}
}

func TestAlreadyExists(t *testing.T) {
	t.Parallel()
	file := create(t, filepath.Join(t.TempDir(), "file"), "", 0o644)
	expect(t, diagnosis(t, role("mkdir", file)), "already-exists", "matched", "already a regular file")
}

func TestStarting(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := func(name, text string, mode os.FileMode) string {
		return create(t, filepath.Join(dir, name), text, mode)
	}
	loader := elfWithLoader(t, "/lib/ld-none.so.1")
	foreign := elfWithLoader(t, "")
	foreign[18] = 50 // no emulator for this one exists

	crlf := file("crlf", "#!/bin/sh\r\necho hi\r\n", 0o755)
	interpreter := file("interpreter", "#!/opt/none/python\n", 0o755)
	plain := file("plain", "echo hi\n", 0o644)
	linked := file("linked", string(loader), 0o755)
	other := file("other", string(foreign), 0o755)

	for _, c := range []struct{ path, code, word string }{
		{crlf, "windows-line-endings", `\r`},
		{interpreter, "missing-interpreter", "/opt/none/python"},
		{plain, "not-executable", "chmod +x"},
		{linked, "missing-interpreter", "/lib/ld-none.so.1"},
		{other, "wrong-architecture", "IA_64"},
		{dir, "is-a-directory", "not a program"},
		{dir + "/none", "not-found", "contains no none"},
		{"no-such-command-anywhere", "command-not-found", "none of the"},
	} {
		t.Run(filepath.Base(c.path), func(t *testing.T) {
			rep := diagnosis(t, howcome(c.path))
			expect(t, rep, c.code, "direct", c.word)
			if rep.Started {
				t.Error("reported as started")
			}
		})
	}
	t.Run("from bash", func(t *testing.T) {
		need(t, "bash")
		for path, code := range map[string]string{crlf: "windows-line-endings", interpreter: "missing-interpreter", plain: "not-executable", "nosuchcmd": "command-not-found"} {
			expect(t, diagnosis(t, howcome("bash", "-c", path+"; exit $?")), code, "matched")
		}
	})
	t.Run("from python", func(t *testing.T) {
		need(t, "python3")
		cmd := howcome("python3", "-c", "import subprocess; subprocess.run(['nosuchcmd'])")
		expect(t, diagnosis(t, cmd), "command-not-found", "matched")
	})
	t.Run("not in PATH", func(t *testing.T) {
		cmd := howcome("/bin/sh", "-c", "sort")
		cmd.Env = []string{"PATH=" + dir}
		expect(t, diagnosis(t, cmd), "not-in-path", "matched", "export PATH")
	})
}

// elfWithLoader takes an existing program and changes the loader it names.
func elfWithLoader(t *testing.T, loader string) []byte {
	t.Helper()
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip(err)
	}
	data, err := os.ReadFile(sleep)
	if err != nil {
		t.Fatal(err)
	}
	if loader == "" {
		return data
	}
	i := strings.Index(string(data), "/lib")
	if i < 0 {
		t.Skip("sleep is a static program here")
	}
	end := i + strings.IndexByte(string(data[i:]), 0)
	copy(data[i:end], loader+strings.Repeat("\x00", 64))
	return data
}

func TestPorts(t *testing.T) {
	t.Parallel()
	need(t, "python3")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	u, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	pid := fmt.Sprintf("PID %d", os.Getpid())
	py := func(kind, call string) *exec.Cmd {
		return howcome("python3", "-c", "import socket; s = socket.socket(socket."+kind+"); s."+call)
	}
	tcp, udp := l.Addr().(*net.TCPAddr).Port, u.LocalAddr().(*net.UDPAddr).Port

	t.Run("in use", func(t *testing.T) {
		expect(t, diagnosis(t, py("AF_INET", fmt.Sprintf("bind(('', %d))", tcp))), "port-in-use", "matched", pid)
	})
	t.Run("in use, UDP", func(t *testing.T) {
		expect(t, diagnosis(t, py("AF_INET, socket.SOCK_DGRAM", fmt.Sprintf("bind(('127.0.0.1', %d))", udp))), "port-in-use", "matched", pid)
	})
	t.Run("time wait", func(t *testing.T) {
		const script = `import socket
l = socket.create_server(("127.0.0.1", 0), reuse_port=False); a = l.getsockname()
c = socket.create_connection(a); s, _ = l.accept(); s.close(); c.close(); l.close()
socket.socket().bind(a)`
		expect(t, diagnosis(t, howcome("python3", "-c", script)), "port-in-time-wait", "matched", "SO_REUSEADDR")
	})
	t.Run("privileged", func(t *testing.T) {
		skipAsRoot(t)
		if data, _ := os.ReadFile("/proc/sys/net/ipv4/ip_unprivileged_port_start"); strings.TrimSpace(string(data)) != "1024" {
			t.Skip("ports below 1024 are not reserved here")
		}
		expect(t, diagnosis(t, py("AF_INET", "bind(('127.0.0.1', 81))")), "privileged-port", "matched", "below 1024")
	})
	t.Run("foreign address", func(t *testing.T) {
		expect(t, diagnosis(t, py("AF_INET", "bind(('192.0.2.1', 0))")), "address-not-local", "matched", "192.0.2.1")
	})
	t.Run("nothing listens", func(t *testing.T) {
		expect(t, diagnosis(t, py("AF_INET", "connect(('127.0.0.1', 1))")), "nothing-listening", "matched", "port 1")
	})
	t.Run("other address", func(t *testing.T) {
		expect(t, diagnosis(t, py("AF_INET", fmt.Sprintf("connect(('127.0.0.2', %d))", tcp))), "nothing-listening", "matched", l.Addr().String())
	})
	t.Run("not blocking", func(t *testing.T) {
		expect(t, diagnosis(t, role("dial", "127.0.0.1:1")), "nothing-listening", "matched")
	})
	t.Run("socket files", func(t *testing.T) {
		dir := t.TempDir()
		name := filepath.Join(dir, "s")
		old, err := net.Listen("unix", name)
		if err != nil {
			t.Fatal(err)
		}
		expect(t, diagnosis(t, py("AF_UNIX", "bind('"+name+"')")), "socket-exists", "matched", pid)
		old.(*net.UnixListener).SetUnlinkOnClose(false)
		old.Close()
		expect(t, diagnosis(t, py("AF_UNIX", "bind('"+name+"')")), "socket-exists", "matched", "left over")
		expect(t, diagnosis(t, py("AF_UNIX", "connect('"+name+"')")), "nothing-listening", "matched")
		expect(t, diagnosis(t, py("AF_UNIX", "connect('"+name+"2')")), "nothing-listening", "matched", "not running")
	})
}

func TestLimits(t *testing.T) {
	t.Parallel()
	need(t, "python3")
	t.Run("open files", func(t *testing.T) {
		cmd := sh(`ulimit -Sn 30; python3 -c '[open("/dev/null") for _ in range(99)]'`)
		expect(t, diagnosis(t, cmd), "too-many-open-files", "matched", "30 open at once", "most of them files in /dev")
	})
	t.Run("inotify", func(t *testing.T) {
		const script = `import ctypes, os
c = ctypes.CDLL(None, use_errno=True)
def check(r):
    if r < 0: raise OSError(ctypes.get_errno(), "inotify: " + os.strerror(ctypes.get_errno()))
    return r
fd = [check(c.inotify_init()) for _ in range(INSTANCES)][0]
for i in range(9):
    os.mkdir("d%d" % i)
    check(c.inotify_add_watch(fd, b"d%d" % i, 2))`
		for code, s := range map[string]string{
			"too-many-watchers": strings.Replace(script, "INSTANCES", "9", 1),
			"too-many-watches":  strings.Replace(script, "INSTANCES", "1", 1),
		} {
			cmd := exec.Command("unshare", "-r", "sh", "-c", `echo 3 >/proc/sys/user/max_inotify_instances && echo 5 >/proc/sys/user/max_inotify_watches && exec "$@"`,
				"sh", binary, "--json", "python3", "-c", s)
			cmd.Dir = t.TempDir()
			r := run(t, cmd)
			if strings.Contains(r.stderr, "unshare:") || strings.Contains(r.stderr, "/proc/sys/user") {
				t.Skip("user namespaces are not available here")
			}
			if !strings.Contains(r.stderr, `"`+code+`"`) || !strings.Contains(r.stderr, "user.max_inotify") {
				t.Errorf("want %s: %s", code, r.stderr)
			}
		}
	})
	t.Run("processes", func(t *testing.T) {
		scope := controlGroup(t, "pids.max", "60", "-p", "TasksMax=60")
		cmd := exec.Command("systemd-run", append(scope, binary, "--json", "python3", "-c",
			"import subprocess; p = [subprocess.Popen(['sleep', '3']) for _ in range(70)]")...)
		if r := run(t, cmd); !strings.Contains(r.stderr, `"too-many-processes"`) || !strings.Contains(r.stderr, "may have 60 processes") {
			t.Errorf("%+v", r)
		}
	})
	t.Run("lock", func(t *testing.T) {
		file := create(t, filepath.Join(t.TempDir(), "f"), "", 0o644)
		holder := exec.Command(self, file)
		holder.Env = append(os.Environ(), "HOWCOME_TEST_ROLE=lock")
		out, _ := holder.StdoutPipe()
		if err := holder.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = holder.Process.Kill(); _ = holder.Wait() }()
		_, _ = out.Read(make([]byte, 10))
		expect(t, diagnosis(t, role("lock", file)), "locked", "matched", fmt.Sprintf("PID %d", holder.Process.Pid))
	})
	t.Run("file size", func(t *testing.T) {
		expect(t, diagnosis(t, sh(`ulimit -f 1; exec head -c 100000 /dev/zero >"$1"`, filepath.Join(t.TempDir(), "f"))), "file-size-limit", "direct")
	})
}

// controlGroup returns arguments for systemd-run that run a command with a
// limit. It makes sure that the limit is in force: systemd accepts it even if
// it may not set it, and then a test would use up the machine.
func controlGroup(t *testing.T, file, want string, properties ...string) []string {
	t.Helper()
	args := append([]string{"--user", "--scope", "--quiet"}, properties...)
	out, err := exec.Command("systemd-run", append(args, "sh", "-c", `cat "/sys/fs/cgroup$(cut -d: -f3 /proc/self/cgroup)/$0"`, file)...).Output()
	if err != nil || strings.TrimSpace(string(out)) != want {
		t.Skip("cannot limit a control group here")
	}
	return args
}

// inNamespace runs howcome with a small file system at the directory $D.
func inNamespace(t *testing.T, options, script string) *exec.Cmd {
	t.Helper()
	dir := t.TempDir()
	if err := exec.Command("unshare", "-rm", "mount", "-t", "tmpfs", "none", dir).Run(); err != nil {
		t.Skip("user namespaces are not available here")
	}
	cmd := exec.Command("unshare", "-rm", "sh", "-c", `mount -t tmpfs -o "$1" none "$D" && shift && exec "$@"`, "sh", options)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "D="+dir)
	cmd.Args = append(cmd.Args, binary, "--json", "--output", "/dev/stdout", "sh", "-c", script+" >/dev/null")
	return cmd
}

func TestFileSystems(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ options, script, code, word string }{
		"space":     {"size=64k", `cp /bin/sh $D/x`, "disk-full", "64.0 KiB in total"},
		"inodes":    {"nr_inodes=3", `touch $D/a $D/b $D/c $D/d`, "no-inodes", "no room for more files"},
		"read-only": {"ro", `touch $D/a`, "read-only-filesystem", "is read-only"},
		"noexec":    {"noexec", `cp /bin/true $D/x; $D/x`, "noexec-mount", "option noexec"},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := inNamespace(t, c.options, c.script)
			r := run(t, cmd)
			if !strings.Contains(r.stdout, `"code": "`+c.code+`"`) || !strings.Contains(r.stdout, c.word) {
				t.Errorf("want %s with %q, got %s%s", c.code, c.word, r.stdout, r.stderr)
			}
		})
	}
}

// Root in a user namespace has no power over files from outside it.
func TestRootInNamespace(t *testing.T) {
	t.Parallel()
	skipAsRoot(t)
	if exec.Command("unshare", "-r", "true").Run() != nil {
		t.Skip("user namespaces are not available here")
	}
	r := run(t, exec.Command("unshare", "-r", binary, "cat", "/etc/shadow"))
	if !strings.Contains(r.stderr, "may not read it") {
		t.Errorf("%s", r.stderr)
	}
}

func TestSignals(t *testing.T) {
	t.Parallel()
	t.Run("truncated map", func(t *testing.T) {
		expect(t, diagnosis(t, role("map-truncated")), "file-truncated", "direct", "0 bytes long")
	})
	t.Run("forbidden call", func(t *testing.T) {
		expect(t, diagnosis(t, role("forbidden-call")), "blocked-by-seccomp", "direct", "seccomp filter")
	})
	t.Run("killed inside", func(t *testing.T) {
		expect(t, diagnosis(t, sh("sh -c 'kill -9 $PPID'; :")), "killed", "direct", "part of the same command")
	})
	t.Run("killed from outside", func(t *testing.T) {
		cmd := sh("echo $$ >&2; exec sleep 60")
		file := filepath.Join(t.TempDir(), "report")
		cmd.Args = append([]string{binary, "-o", file}, cmd.Args[1:]...)
		pipe, _ := cmd.StderrPipe()
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		var pid int
		if _, err := fmt.Fscan(pipe, &pid); err != nil || pid <= 1 { // 0 would mean our own process group
			_ = cmd.Process.Kill()
			t.Fatal(pid, err)
		}
		_ = unix.Kill(pid, unix.SIGKILL)
		_ = cmd.Wait()
		if data, _ := os.ReadFile(file); !strings.Contains(string(data), "came from outside") {
			t.Errorf("%s", data)
		}
	})
	t.Run("null pointer and stack", func(t *testing.T) {
		need(t, "cc")
		dir := t.TempDir()
		for name, c := range map[string][2]string{
			"null":  {"int main(int c, char **v) { return *(volatile int *)(long)(c - 1); }", "invalid-memory-access"},
			"stack": {"int f(volatile int *p) { volatile int a[999]; a[0] = *p; return f(a) + a[1]; } int main() { volatile int x = 0; return f(&x); }", "stack-overflow"},
		} {
			src := create(t, filepath.Join(dir, name+".c"), c[0], 0o644)
			bin := filepath.Join(dir, name)
			if out, err := exec.Command("cc", "-O0", "-w", "-o", bin, src).CombinedOutput(); err != nil {
				t.Fatalf("%s", out)
			}
			expect(t, diagnosis(t, howcome(bin)), c[1], "direct")
		}
	})
	t.Run("memory limit", func(t *testing.T) {
		if os.Getenv("GITHUB_ACTIONS") != "" {
			t.Skip("the runner of GitHub shuts down when anything on it runs out of memory")
		}
		scope := controlGroup(t, "memory.max", "31457280", "-p", "MemoryMax=30M", "-p", "MemorySwapMax=0")
		// The second limit protects the machine if the first should not work.
		cmd := exec.Command("systemd-run", append(scope, "sh", "-c", `ulimit -v 2000000; exec "$@"`, "sh", binary, "--json", "tail", "/dev/zero")...)
		if r := run(t, cmd); !strings.Contains(r.stderr, `"out-of-memory"`) || !strings.Contains(r.stderr, "limited to 30.0 MiB") {
			t.Errorf("%+v", r)
		}
	})
}

// Finding nothing is right in these cases, and naming a cause would be wrong.
func TestNoFalseCause(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	create(t, filepath.Join(dir, "bad.c"), "int main() { return x; }", 0o644)
	create(t, filepath.Join(dir, "Makefile"), "all:\n\t-cat missing\n\t@echo 'assertion failed'; exit 1\n", 0o644)
	for name, script := range map[string]string{
		"plain":            "exit 1",
		"false":            "false",
		"grep":             "grep nothing /etc/passwd",
		"diff":             "echo a | diff - /etc/passwd >/dev/null",
		"compile error":    "cc -c bad.c",
		"python assertion": "python3 -c 'assert False'",
		"python exit":      "python3 -c 'import json, socket; raise SystemExit(1)'",
		"node throw":       `node -e 'throw new Error("no")'`,
		"recovered":        "cat missing || true; grep nothing /etc/passwd",
		"ignored by make":  "make -s",
		"checked first":    "cat missing; env false",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, program := range []string{"python3", "node", "make", "cc"} {
				if strings.HasPrefix(script, program+" ") {
					need(t, program)
				}
			}
			cmd := sh(script)
			cmd.Dir = dir
			if f := diagnosis(t, cmd).Finding; f != nil {
				t.Errorf("%+v", *f)
			}
		})
	}
}

func TestChainThroughOtherPrograms(t *testing.T) {
	t.Parallel()
	need(t, "make")
	dir := t.TempDir()
	create(t, filepath.Join(dir, "Makefile"), "all:\n\t@sh -c 'cat missing.txt'\n", 0o644)
	cmd := howcome("make", "-C", dir)
	rep := diagnosis(t, cmd)
	expect(t, rep, "not-found", "matched", "missing.txt")
	if rep.Finding.Process != "cat" {
		t.Errorf("blamed %s", rep.Finding.Process)
	}
}

func TestSilentProgram(t *testing.T) {
	t.Parallel()
	expect(t, diagnosis(t, role("quiet", "/nonexistent/config")), "not-found", "likely", "/nonexistent")
}

func TestManyFailures(t *testing.T) {
	t.Parallel()
	if f := diagnosis(t, role("many-failures")).Finding; f != nil {
		t.Errorf("%+v", *f)
	}
}

// Text of the program must not reach the terminal as control sequences, and
// arguments and environment must not be in the report at all.
func TestReportIsSafe(t *testing.T) {
	t.Parallel()
	name := "\x1b]0;owned\x07\x1b[31mred\u202e"
	cmd := howcome("cat", "/nonexistent/"+name)
	cmd.Env = append(cmd.Env, "SECRET=hunter2")
	r := run(t, cmd)
	report := r.stderr[strings.Index(r.stderr, "howcome: "):]
	if strings.ContainsAny(report, "\x1b\x07\u202e") {
		t.Errorf("%q", report)
	}
	r = run(t, sh("ls /nonexistent; : --password=hunter2"))
	if strings.Contains(r.stderr, "hunter2") {
		t.Errorf("%q", r.stderr)
	}
}

// Every code is part of the public interface and must be documented.
func TestCodesAreDocumented(t *testing.T) {
	doc, err := os.ReadFile("docs/findings.md")
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob("internal/explain/*.go")
	pattern := regexp.MustCompile(`Code(?::| =) "([a-z-]+)"`)
	for _, file := range files {
		source, _ := os.ReadFile(file)
		for _, m := range pattern.FindAllStringSubmatch(string(source), -1) {
			if !strings.Contains(string(doc), "| `"+m[1]+"` |") {
				t.Errorf("%s is not in docs/findings.md", m[1])
			}
		}
	}
}
