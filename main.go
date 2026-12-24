//go:build linux && (amd64 || arm64)

package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"sync"

	"github.com/Azam-top/howcome/internal/tracer"
)

// Everything ptrace does is tied to one thread, and exec has to happen on the
// main thread of the process.
func init() { runtime.LockOSThread() }

func main() {
	// One executable plays three parts; see ARCHITECTURE.md.
	switch os.Args[0] {
	case tracerName:
		reserveThreads()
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
	reserveThreads()
	os.Exit(front(o))
}

// reserveThreads makes the Go runtime create the threads it may need. If it
// needed one after the command has used up the limit of processes, which is
// one of the failures to be explained, the runtime would give up and the
// command would be killed.
func reserveThreads() {
	const n = 8
	runtime.GOMAXPROCS(2) // the work is sequential, and this bounds the garbage collector's threads
	var all, done sync.WaitGroup
	all.Add(n)
	done.Add(n)
	for range n {
		go func() {
			runtime.LockOSThread() // each needs a thread of its own until all have one
			all.Done()
			all.Wait()
			runtime.UnlockOSThread()
			done.Done()
		}()
	}
	done.Wait()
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
