//go:build linux && (amd64 || arm64)

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync/atomic"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

// tracerName is the program name under which this executable acts as the
// tracer.
const tracerName = "howcome-tracer"

// traceSpec tells the tracer process what it needs to know.
type traceSpec struct {
	Report   int // descriptor for messages to the front process
	Alive    int // descriptor that reaches its end when the front process is gone
	Front    int
	Group    int
	Terminal bool
}

func traceMain(args []string) int {
	var spec traceSpec
	if len(args) < 2 || json.Unmarshal([]byte(args[0]), &spec) != nil {
		return fail("internal error: tracer started without instructions")
	}
	unix.CloseOnExec(spec.Report)
	unix.CloseOnExec(spec.Alive)
	front := os.NewFile(uintptr(spec.Report), "front")
	send := func(m message) { _ = json.NewEncoder(front).Encode(m) }

	var command atomic.Int64
	err := tracer.Trace(tracer.Config{
		Command:  args[1:],
		Group:    spec.Group,
		Terminal: spec.Terminal,
		Running: func(pid int) {
			command.Store(int64(pid))
			go killWithFront(spec.Alive, &command)
			send(message{Running: pid})
		},
		Stopped:   func() { send(message{Stopped: true}) },
		Continued: func() { _ = unix.Kill(spec.Front, unix.SIGCONT) },
		Ended: func(s tracer.Status) {
			command.Store(0)
			send(message{Ended: &s})
			front.Close()
		},
	}, debug{})
	if err != nil {
		send(message{Error: err.Error()})
	}
	return 0
}

// killWithFront ends the command if the front process is killed. Whoever
// killed it meant the command.
func killWithFront(alive int, command *atomic.Int64) {
	_, _ = io.Copy(io.Discard, os.NewFile(uintptr(alive), "alive"))
	if pid := command.Load(); pid != 0 {
		_ = unix.Kill(int(pid), unix.SIGKILL)
	}
}

type debug struct{}

var out = func() *os.File {
	if p := os.Getenv("HOWCOME_DEBUG"); p != "" {
		f, _ := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND|unix.O_CLOEXEC, 0o600)
		return f
	}
	return nil
}()

func (debug) Started(p *tracer.Process) { fmt.Fprintln(out, p.PID, "started, parent", p.Parent != nil) }
func (debug) Execed(p *tracer.Process)  { fmt.Fprintln(out, p.PID, "exec", p.Path, p.Name) }
func (debug) Failed(p *tracer.Process, c *tracer.Call) {
	if out == nil {
		return
	}
	fmt.Fprintf(out, "%d %s failed %s %v path=%q dir=%q p2=%q fd=%d %s addr=%+v\n", p.PID, p.Name, c.Name, c.Errno, c.Path, c.Dir, c.Path2, c.FD, c.File, c.Addr)
}
func (debug) Printed(p *tracer.Process, fd int, b []byte) {
	if out == nil {
		return
	}
	fmt.Fprintf(out, "%d %s printed %d %q\n", p.PID, p.Name, fd, b)
}
func (debug) Exiting(p *tracer.Process, s int) { fmt.Fprintln(out, p.PID, p.Name, "exiting", s) }
func (debug) Dying(p *tracer.Process, s *tracer.Signal) {
	fmt.Fprintf(out, "%d %s dying %+v\n", p.PID, p.Name, *s)
}
func (debug) Ended(p *tracer.Process, s tracer.Status) {
	fmt.Fprintf(out, "%d %s ended %+v\n", p.PID, p.Name, s)
}
