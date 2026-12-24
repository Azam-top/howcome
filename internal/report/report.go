//go:build linux && (amd64 || arm64)

// Package report writes a diagnosis as text or JSON. Everything in it may
// come from an untrusted program, so all text is cleaned here.
package report

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/diagnose"
)

// maxText is the longest line of program output or fact that is shown.
const maxText = 400

func clean(s string) string {
	s = diagnose.Clean(s)
	if len(s) <= maxText {
		return s
	}
	cut := maxText
	for !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

func cleanAll(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = clean(s)
	}
	return out
}

// Wanted reports whether a report is to be printed at all.
func Wanted(r diagnose.Result, always bool) bool {
	switch {
	case always:
		return true
	case !r.Status.Failed():
		return false
	case interrupted(r):
		return r.Finding != nil && r.Finding.Certainty != diagnose.Likely && r.Finding.Code != "killed-by-signal"
	}
	return true
}

// interrupted reports whether the command was stopped on purpose, or says so
// by its exit status.
func interrupted(r diagnose.Result) bool {
	switch r.Status.Signal {
	case unix.SIGINT, unix.SIGTERM, unix.SIGHUP, unix.SIGQUIT:
		return true
	}
	return r.Status.Code == 128+int(unix.SIGINT) || r.Status.Code == 128+int(unix.SIGTERM)
}

// Text returns the report for people. With colour it uses terminal codes.
func Text(r diagnose.Result, colour bool) string {
	bold, dim, reset := "", "", ""
	if colour {
		bold, dim, reset = "\x1b[1m", "\x1b[2m", "\x1b[0m"
	}
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	f := r.Finding
	switch {
	case f != nil:
		who := clean(f.Process) + " "
		if !r.Started {
			who = "" // it was howcome that tried to start the command
		}
		line("%showcome: %s%s%s", bold, who, clean(f.Summary), reset)
		for _, fact := range f.Facts {
			line("  - %s", clean(fact))
		}
		for _, try := range f.Try {
			line("  try: %s", clean(try))
		}
		line("%s  %s%s", dim, evidence(f), reset)
	case r.Status.Failed():
		line("%showcome: %s %s, and no failed system call explains it%s", bold, clean(r.Program), ending(r), reset)
		line("  The reason is probably in what the program printed.")
	default:
		line("howcome: %s succeeded", clean(r.Program))
	}
	if len(r.Others) > 0 {
		line("  other failures seen, most of them probably harmless:")
		for _, o := range r.Others {
			line("  - %s", clean(o))
		}
	}
	if r.Problem != "" {
		line("  The analysis had an internal error, so this may be incomplete: %s", clean(r.Problem))
	}
	return b.String()
}

func ending(r diagnose.Result) string {
	if s := r.Status.Signal; s != 0 {
		return "was ended by " + unix.SignalName(s)
	}
	return fmt.Sprintf("exited with status %d", r.Status.Code)
}

// evidence says how the finding was made.
func evidence(f *diagnose.Finding) string {
	who := fmt.Sprintf("the kernel reported this for process %d", f.PID)
	if f.Call != nil {
		who = fmt.Sprintf("%s in process %d failed with %s", f.Call.Name, f.PID, unix.ErrnoName(f.Call.Errno))
	}
	switch f.Certainty {
	case diagnose.Matched:
		if f.Call == nil {
			return fmt.Sprintf("matched: process %d printed: %s", f.PID, clean(f.Line))
		}
		return fmt.Sprintf("matched: %s, and it printed: %s", who, clean(f.Line))
	case diagnose.Likely:
		if f.Line != "" {
			return fmt.Sprintf("likely: %s. It printed this, which may be about something else: %s", who, clean(f.Line))
		}
		return fmt.Sprintf("likely: %s shortly before the end, but nothing it printed confirms the connection", who)
	}
	return "direct: " + who
}

type document struct {
	Schema     int      `json:"schema"`
	Program    string   `json:"program"`
	Started    bool     `json:"started"`
	ExitStatus *int     `json:"exit_status"`
	Signal     string   `json:"signal,omitempty"`
	Finding    *finding `json:"finding"`
	Others     []string `json:"other_failures,omitempty"`
	Problem    string   `json:"internal_error,omitempty"`
}

type finding struct {
	Code        string   `json:"code"`
	Certainty   string   `json:"certainty"`
	Summary     string   `json:"summary"`
	Process     string   `json:"process"`
	PID         int      `json:"pid"`
	Call        string   `json:"call,omitempty"`
	Error       string   `json:"error,omitempty"`
	Path        string   `json:"path,omitempty"`
	Address     string   `json:"address,omitempty"`
	Printed     string   `json:"printed,omitempty"`
	Facts       []string `json:"facts"`
	Suggestions []string `json:"suggestions"`
}

// JSON returns the report for programs. Its fields are a public interface;
// see docs/json.md.
func JSON(r diagnose.Result) string {
	doc := document{Schema: 1, Program: clean(r.Program), Started: r.Started, Others: cleanAll(r.Others), Problem: clean(r.Problem)}
	if r.Status.Signal != 0 {
		doc.Signal = unix.SignalName(r.Status.Signal)
	} else {
		doc.ExitStatus = &r.Status.Code
	}
	if f := r.Finding; f != nil {
		out := &finding{
			Code: f.Code, Certainty: string(f.Certainty), Summary: clean(f.Summary),
			Process: clean(f.Process), PID: f.PID, Printed: clean(f.Line),
			Facts: cleanAll(f.Facts), Suggestions: cleanAll(f.Try),
		}
		if c := f.Call; c != nil {
			out.Call, out.Error = c.Name, unix.ErrnoName(c.Errno)
			if c.Path != "" {
				full := c.Path
				if !strings.HasPrefix(full, "/") {
					full = path.Join(c.Dir, full)
				}
				out.Path = clean(full)
			}
			if a := c.Addr; a != nil {
				out.Address = clean(a.Path)
				if a.IP.IsValid() {
					out.Address = a.IP.String()
				}
			}
		}
		doc.Finding = out
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "{}\n"
	}
	return string(data) + "\n"
}
