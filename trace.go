//go:build linux && (amd64 || arm64)

package main

import (
	"encoding/json"
	"io"
	"os"
	"sync/atomic"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/diagnose"
	"github.com/Azam-top/howcome/internal/report"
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
	All      bool
	JSON     bool
	Colour   bool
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
	diagnosis := diagnose.New(args[1], spec.All)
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
			send(message{Ended: &s, Report: write(diagnosis.Result(), spec)})
			front.Close()
		},
	}, diagnosis)
	if err != nil {
		send(message{Error: err.Error()})
	}
	return 0
}

func write(r diagnose.Result, spec traceSpec) []byte {
	switch {
	case !report.Wanted(r, spec.All || spec.JSON):
		return nil
	case spec.JSON:
		return []byte(report.JSON(r))
	}
	return []byte(report.Text(r, spec.Colour))
}

// killWithFront ends the command if the front process is killed. Whoever
// killed it meant the command.
func killWithFront(alive int, command *atomic.Int64) {
	_, _ = io.Copy(io.Discard, os.NewFile(uintptr(alive), "alive"))
	if pid := command.Load(); pid != 0 {
		_ = unix.Kill(int(pid), unix.SIGKILL)
	}
}
