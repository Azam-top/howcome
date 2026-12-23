//go:build linux && (amd64 || arm64)

package main

import (
	"os"
	"runtime"

	"github.com/Azam-top/howcome/internal/tracer"
)

// Everything ptrace does is tied to one thread, and exec has to happen on the
// main thread of the process.
func init() { runtime.LockOSThread() }

func main() {
	// One executable plays three parts; see ARCHITECTURE.md.
	switch os.Args[0] {
	case tracerName:
		os.Exit(traceMain(os.Args[1:]))
	case tracer.LauncherName:
		tracer.Launch(os.Args[1:])
	}
	os.Exit(front(os.Args[1:]))
}
