//go:build linux && (amd64 || arm64)

package tracer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// Config says what to run and whom to tell about its life.
type Config struct {
	Command  []string // the command and its arguments
	Group    int      // process group the command belongs in
	Terminal bool     // the command writes to a terminal

	Running   func(pid int) // the command was created and will start
	Stopped   func()        // the command was stopped by job control
	Continued func()        // the command was continued
	Ended     func(Status)  // the command ended; other processes may remain
}

// ErrNotAllowed means that the system does not let us trace processes.
var ErrNotAllowed = errors.New("tracing is not allowed here")

// Trace runs the command and reports to obs until every process it started
// has ended. The calling goroutine must be locked to its thread.
func Trace(cfg Config, obs Observer) error {
	pid, release, err := startLauncher(cfg)
	if err != nil {
		return err
	}
	if err := seize(pid); err != nil {
		release.Close()
		_, _ = syscall.Wait4(pid, nil, 0, nil)
		if err == unix.EPERM || err == unix.ENOSYS {
			return fmt.Errorf("%w (ptrace: %v)", ErrNotAllowed, err)
		}
		return fmt.Errorf("cannot trace the command: %w", err)
	}
	if err := detachFromTerminal(); err != nil {
		return err
	}

	t := &tracer{
		Config:    cfg,
		obs:       obs,
		threads:   make(map[int]*thread),
		processes: make(map[int]*Process),
	}
	t.root = t.add(pid, pid, nil).proc
	cfg.Running(pid)
	_, err = release.Write([]byte{1})
	release.Close()
	if err != nil {
		return fmt.Errorf("cannot start the command: %w", err)
	}
	t.loop()
	return nil
}

// detachFromTerminal lets go of the standard streams, which now belong to the
// command alone: a reader of its output must see the end when the command
// closes it. Signals meant for the command are ignored, as it receives them
// itself.
func detachFromTerminal() error {
	signal.Ignore(unix.SIGINT, unix.SIGQUIT, unix.SIGTERM, unix.SIGHUP, unix.SIGTTOU, unix.SIGTTIN, unix.SIGTSTP, unix.SIGPIPE)
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		// An empty container image has no /dev/null. Any descriptor will do, as
		// the tracer neither reads nor prints.
		var w *os.File
		if null, w, err = os.Pipe(); err != nil {
			return err
		}
		w.Close()
	}
	defer null.Close()
	for fd := range 3 {
		if err := unix.Dup3(int(null.Fd()), fd, 0); err != nil {
			return err
		}
	}
	return nil
}

// LauncherName is the program name under which this executable acts as the
// launcher: the process that waits until it is traced, installs the filter
// and becomes the command.
const LauncherName = "howcome-launcher"

type launch struct {
	Ready    int // descriptor that becomes readable when tracing has begun
	Group    int
	Terminal bool
}

// startLauncher creates the process that will become the command. It waits
// until a byte is written to release, and exits if release is closed instead.
func startLauncher(cfg Config) (pid int, release *os.File, err error) {
	ready, release, err := os.Pipe()
	if err != nil {
		return 0, nil, err
	}
	defer ready.Close()
	spec, err := json.Marshal(launch{Ready: int(ready.Fd()), Group: cfg.Group, Terminal: cfg.Terminal})
	if err != nil {
		return 0, nil, err
	}
	pid, err = StartSelf(LauncherName, append([]string{string(spec)}, cfg.Command...), nil, ready)
	if err != nil {
		release.Close()
		return 0, nil, err
	}
	return pid, release, nil
}

// StartSelf runs this executable again under another name. The new process
// inherits the standard streams and the given files, which keep their
// descriptor numbers: numbers chosen by us could collide with descriptors the
// caller wants the command to inherit.
func StartSelf(name string, args []string, attr *syscall.SysProcAttr, inherit ...*os.File) (int, error) {
	for _, f := range inherit {
		if _, err := unix.FcntlInt(f.Fd(), unix.F_SETFD, 0); err != nil {
			return 0, err
		}
		defer unix.CloseOnExec(int(f.Fd()))
	}
	pid, err := syscall.ForkExec("/proc/self/exe", append([]string{name}, args...), &syscall.ProcAttr{
		Env:   os.Environ(),
		Files: []uintptr{0, 1, 2},
		Sys:   attr,
	})
	if err != nil {
		return 0, fmt.Errorf("cannot start a second copy of howcome: %w", err)
	}
	return pid, nil
}

// Launch is the main function of the launcher. It does not return.
func Launch(args []string) {
	var l launch
	if len(args) < 2 || json.Unmarshal([]byte(args[0]), &l) != nil {
		fmt.Fprintln(os.Stderr, "howcome: internal error: launcher started without instructions")
		os.Exit(125)
	}
	command := args[1:]
	unix.CloseOnExec(l.Ready)
	// Being in the caller's process group is what makes Ctrl-C and job control
	// work. It fails only if that group no longer exists.
	_ = unix.Setpgid(0, l.Group)

	var b [1]byte
	if n, _ := unix.Read(l.Ready, b[:]); n != 1 {
		os.Exit(125) // the tracer gave up and has said why
	}
	if err := installFilter(buildFilter(l.Terminal)); err != nil {
		fmt.Fprintln(os.Stderr, "howcome: cannot install the seccomp filter:", err)
		os.Exit(125)
	}
	err := execute(command)
	fmt.Fprintf(os.Stderr, "howcome: %s: %v\n", command[0], err)
	if err == unix.ENOENT {
		os.Exit(127)
	}
	os.Exit(126)
}

// execute replaces this process with the command, following the rules of
// execvp so that the result is the same as without howcome.
func execute(command []string) error {
	name, env := command[0], os.Environ()
	if strings.Contains(name, "/") {
		return execFile(name, command, env)
	}
	if name == "" {
		return unix.ENOENT
	}
	search, ok := os.LookupEnv("PATH")
	if !ok {
		search = "/bin:/usr/bin"
	}
	result := error(unix.ENOENT)
	for dir := range strings.SplitSeq(search, ":") {
		if dir == "" {
			dir = "."
		}
		switch err := execFile(dir+"/"+name, command, env); err {
		case unix.ENOENT, unix.ENOTDIR, unix.ENODEV, unix.ETIMEDOUT, unix.ESTALE:
		case unix.EACCES:
			result = err
		default:
			return err
		}
	}
	return result
}

// isBinary reports whether a file is not a script, judging like bash by
// whether there is a zero byte near the beginning.
func isBinary(file string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 80)
	n, _ := f.Read(head)
	return bytes.IndexByte(head[:n], 0) >= 0
}

func execFile(file string, argv, env []string) error {
	err := syscall.Exec(file, argv, env)
	if err == unix.ENOEXEC && !isBinary(file) {
		// A script without a #! line. Shells and execvp run it with sh.
		return syscall.Exec("/bin/sh", append([]string{"/bin/sh", file}, argv[1:]...), env)
	}
	return err
}
