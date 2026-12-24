//go:build linux && (amd64 || arm64)

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

// exitInternal is the exit status when howcome itself fails, as with env,
// nohup and timeout.
const exitInternal = 125

// message is what the tracer process tells the front process.
type message struct {
	Running int            `json:",omitempty"` // process ID of the command
	Stopped bool           `json:",omitempty"` // the command was stopped by job control
	Error   string         `json:",omitempty"`
	Ended   *tracer.Status `json:",omitempty"`
	Report  []byte         `json:",omitempty"` // comes with Ended
}

func front(o options) int {
	out := os.Stderr
	if o.output != "" {
		f, err := os.Create(o.output)
		if err != nil {
			return fail(err)
		}
		defer f.Close()
		out = f
	}
	fromTracer, toFront, err := os.Pipe()
	if err != nil {
		return fail(err)
	}
	// The tracer notices by this pipe if we are killed.
	alive, aliveEnd, err := os.Pipe()
	if err != nil {
		return fail(err)
	}
	defer aliveEnd.Close()

	signals := make(chan os.Signal, 16)
	catchSignals(signals)

	spec, err := json.Marshal(traceSpec{
		Report:   int(toFront.Fd()),
		Alive:    int(alive.Fd()),
		Front:    os.Getpid(),
		Group:    unix.Getpgrp(),
		Terminal: isTerminal(1) || isTerminal(2),
		All:      o.all,
		JSON:     o.json,
		Colour:   isTerminal(int(out.Fd())) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb",
	})
	if err != nil {
		return fail(err)
	}
	// The tracer gets a process group of its own, so that Ctrl-C and Ctrl-Z
	// reach the command and not the tracer.
	attr := &syscall.SysProcAttr{Setpgid: true}
	_, err = tracer.StartSelf(tracerName, append([]string{string(spec)}, o.command...), attr, toFront, alive)
	if err != nil {
		return fail(err)
	}
	toFront.Close()
	alive.Close()

	messages := make(chan message)
	go func() {
		defer close(messages)
		for d := json.NewDecoder(fromTracer); ; {
			var m message
			if err := d.Decode(&m); err != nil {
				if err != io.EOF {
					fmt.Fprintln(os.Stderr, "howcome: internal error:", err)
				}
				return
			}
			messages <- m
		}
	}()

	var running *os.Process
	for {
		select {
		case s := <-signals:
			if s == unix.SIGCONT {
				// Continued by name, and not together with the whole group.
				if running != nil && isStopped(running.Pid) {
					_ = running.Signal(s)
				}
				continue
			}
			if running != nil && meantForCommand(s) {
				_ = running.Signal(s)
			}
		case m, ok := <-messages:
			switch {
			case !ok:
				return fail("the tracer stopped unexpectedly")
			case m.Error != "":
				return fail(m.Error)
			case m.Running != 0:
				running, _ = os.FindProcess(m.Running)
			case m.Stopped:
				_ = unix.Kill(os.Getpid(), unix.SIGSTOP)
			case m.Ended != nil:
				if _, err := out.Write(m.Report); err != nil && o.output != "" {
					fmt.Fprintln(os.Stderr, "howcome: cannot write the report:", err)
				}
				return endLike(*m.Ended)
			}
		}
	}
}

func fail(reason any) int {
	fmt.Fprintln(os.Stderr, "howcome:", reason)
	return exitInternal
}

// catchSignals keeps signals from ending this process, so that the command
// decides what they do. A signal that was ignored from the start stays
// ignored, which the command inherits: this is how nohup works.
func catchSignals(c chan<- os.Signal) {
	for _, s := range []os.Signal{
		unix.SIGHUP, unix.SIGINT, unix.SIGQUIT, unix.SIGTERM, unix.SIGUSR1, unix.SIGUSR2,
		unix.SIGALRM, unix.SIGWINCH, unix.SIGTSTP, unix.SIGTTIN, unix.SIGTTOU, unix.SIGPIPE, unix.SIGCONT,
	} {
		if !signal.Ignored(s) {
			signal.Notify(c, s)
		}
	}
}

// meantForCommand reports whether a signal has to be passed on. What the
// terminal sends goes to the whole foreground process group, so the command
// has received it already.
func meantForCommand(s os.Signal) bool {
	switch s {
	case unix.SIGTTIN, unix.SIGTTOU, unix.SIGPIPE:
		return false
	case unix.SIGINT, unix.SIGQUIT, unix.SIGTSTP, unix.SIGWINCH:
		return !inForeground()
	}
	return true
}

func inForeground() bool {
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return false
	}
	defer tty.Close()
	group, err := unix.IoctlGetInt(int(tty.Fd()), unix.TIOCGPGRP)
	return err == nil && group == unix.Getpgrp()
}

// isStopped reports whether a process is stopped. The state follows the name,
// which is in parentheses and may itself contain any character.
func isStopped(pid int) bool {
	stat, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	i := bytes.LastIndexByte(stat, ')')
	return i >= 0 && i+2 < len(stat) && (stat[i+2] == 'T' || stat[i+2] == 't')
}

func isTerminal(fd int) bool {
	_, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	return err == nil
}

// endLike ends this process the way the command ended. Being killed by the
// same signal matters to callers: a shell script, for example, stops at
// Ctrl-C only if the command died of it.
func endLike(s tracer.Status) int {
	if s.Signal == 0 {
		return s.Code
	}
	_ = unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{}) // the command has left its own core file
	var defaultAction [4]uint64                          // struct sigaction
	_, _, _ = unix.RawSyscall6(unix.SYS_RT_SIGACTION, uintptr(s.Signal), uintptr(unsafe.Pointer(&defaultAction)), 0, 8, 0, 0)
	_ = unix.Kill(os.Getpid(), s.Signal)
	return 128 + int(s.Signal) // as process 1 of a container, the signal is ignored
}
