//go:build linux && (amd64 || arm64)

package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"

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
	o, err := parseOptions(os.Args[1:])
	switch {
	case err != nil:
		fmt.Fprintf(os.Stderr, "howcome: %v\nTry: howcome --help\n", err)
		os.Exit(exitInternal)
	case o.help:
		fmt.Print(usage)
		return
	case o.version:
		fmt.Println("howcome", versionText())
		return
	}
	os.Exit(front(o))
}

// version is set when a release is built.
var version string

func versionText() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(unknown)"
}
