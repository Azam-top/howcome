//go:build linux && (amd64 || arm64)

// Package explain looks up the facts around one failure: a system call that
// was refused or a signal that ends a process. It only reads, and it states
// only what it has looked up. It does not judge whether the failure matters.
package explain

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

// Finding explains a failure. Codes are part of the public interface; see
// docs/findings.md.
type Finding struct {
	Code    string   // stable identifier, such as "port-in-use"
	Summary string   // one sentence without the program's name
	Facts   []string // what was looked up
	Try     []string // what the user can do; never run by us
}

func (f *Finding) fact(format string, args ...any) {
	f.Facts = append(f.Facts, fmt.Sprintf(format, args...))
}

func (f *Finding) try(format string, args ...any) {
	f.Try = append(f.Try, fmt.Sprintf(format, args...))
}

// Subject is a failed call and the process that made it.
type Subject struct {
	PID   int
	Call  *tracer.Call
	Tried []string // other places where the same name was looked for, in order
	// NotFound says that the program reported a command it could not find.
	NotFound bool
}

// Call explains a failed call. The process should still be stopped; if it is
// gone, less can be found out.
func Call(s Subject) Finding {
	v := newView(s.PID)
	c := s.Call
	switch c.Op {
	case tracer.OpExec:
		return v.exec(s)
	case tracer.OpBind:
		return v.bind(c)
	case tracer.OpConnect:
		return v.connect(c)
	case tracer.OpLock:
		return v.lock(c)
	case tracer.OpFork:
		return v.fork(c)
	case tracer.OpWatchInit, tracer.OpWatch:
		if c.Errno == unix.ENOSPC || c.Errno == unix.EMFILE {
			return v.watches(c)
		}
	case tracer.OpMemlock:
		return v.memlock(c)
	case tracer.OpIdentity, tracer.OpNamespace, tracer.OpMount, tracer.OpPtrace, tracer.OpOther, tracer.OpKill:
		if c.Errno == unix.EPERM || c.Errno == unix.EACCES {
			return v.privilege(c)
		}
	}
	switch c.Errno {
	case unix.EMFILE, unix.ENFILE:
		return v.descriptors(c)
	case unix.ENOSPC, unix.EDQUOT:
		return v.space(c)
	case unix.ENOMEM:
		return v.memory(c)
	}
	if c.Path != "" {
		return v.path(s)
	}
	return v.plain(c)
}

// plain is used when there is nothing to look up. It still names the call,
// the file and the error, which the program may not have done.
func (v *view) plain(c *tracer.Call) Finding {
	f := Finding{Code: "call-failed"}
	object := ""
	if c.File != "" {
		object = " " + show(c.File)
	}
	f.Summary = fmt.Sprintf("could not %s%s: %s", verb(c), object, c.Errno.Error())
	return f
}

func verb(c *tracer.Call) string {
	switch c.Op {
	case tracer.OpOpen:
		switch {
		case c.Flags&unix.O_CREAT != 0:
			return "create or open"
		case c.Flags&unix.O_ACCMODE == unix.O_RDONLY:
			return "open"
		}
		return "open for writing"
	case tracer.OpStat, tracer.OpAccess:
		return "access"
	case tracer.OpReadlink:
		return "read the link"
	case tracer.OpExec:
		return "start"
	case tracer.OpMkdir:
		return "create the directory"
	case tracer.OpRmdir:
		return "remove the directory"
	case tracer.OpUnlink:
		return "remove"
	case tracer.OpRename:
		return "rename"
	case tracer.OpLink:
		return "make a hard link to"
	case tracer.OpSymlink:
		return "create the symbolic link"
	case tracer.OpMknod:
		return "create the special file"
	case tracer.OpChmod:
		return "change the mode of"
	case tracer.OpChown:
		return "change the owner of"
	case tracer.OpTouch:
		return "change the timestamps or attributes of"
	case tracer.OpTruncate:
		return "set the size of"
	case tracer.OpAllocate:
		return "reserve space in"
	case tracer.OpChdir:
		return "enter the directory"
	case tracer.OpMount:
		return "mount or unmount"
	case tracer.OpWatchInit:
		return "start watching files"
	case tracer.OpWatch:
		return "watch"
	case tracer.OpSocket:
		return "create a socket"
	case tracer.OpNewFD:
		return "open a new descriptor"
	case tracer.OpMap:
		return "load code from"
	case tracer.OpWrite:
		return "write to"
	}
	return "use the system call " + c.Name
}

// show prepares a name for display. Names that contain anything but ordinary
// characters are quoted, so that a trailing space or a control character is
// visible.
func show(s string) string {
	odd := func(r rune) bool { return r == ' ' || r == '"' || r == unicode.ReplacementChar || !unicode.IsPrint(r) }
	if s == "" || strings.ContainsFunc(s, odd) {
		return strconv.Quote(s)
	}
	return s
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func size(n uint64) string {
	const units = "KMGTPE"
	if n < 1024 {
		return strconv.FormatUint(n, 10) + " bytes"
	}
	x, i := float64(n)/1024, 0
	for x >= 1024 && i < len(units)-1 {
		x /= 1024
		i++
	}
	return strconv.FormatFloat(x, 'f', 1, 64) + " " + units[i:i+1] + "iB"
}
