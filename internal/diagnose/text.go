//go:build linux && (amd64 || arm64)

package diagnose

import (
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

// escapes matches terminal control sequences: colours, titles, links.
var escapes = regexp.MustCompile("\x1b(?:\\[[0-?]*[ -/]*[@-~]|\\][^\x07\x1b]*(?:\x07|\x1b\\\\)?|[@-Z\\\\^_])")

// Clean makes text of a traced program safe to print on a terminal: no
// control sequences, no control characters, nothing that reverses the
// direction of writing.
func Clean(s string) string {
	s = escapes.ReplaceAllString(s, "")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case r == utf8.RuneError, unicode.IsControl(r), unicode.Is(unicode.Cf, r), r == '\u2028', r == '\u2029':
			return -1
		}
		return r
	}, s)
}

// hint is what a printed line says about the error behind it.
type hint struct {
	errno unix.Errno
	ops   []tracer.Op // calls it can be about; empty for any
	weak  bool        // ordinary words, which count only next to the name of the file
}

// phrase ties words to an error. Several systems and C libraries word the
// same error differently.
type phrase struct {
	words string
	hint
}

var (
	netOps  = []tracer.Op{tracer.OpConnect}
	bindOps = []tracer.Op{tracer.OpBind}
	lockOps = []tracer.Op{tracer.OpLock}
	watch   = []tracer.Op{tracer.OpWatch, tracer.OpWatchInit}
)

var phrases = []phrase{
	{"address in use", hint{errno: unix.EADDRINUSE}}, // musl
	{"no file descriptors available", hint{errno: unix.EMFILE}},
	{"symbolic link loop", hint{errno: unix.ELOOP}},
	{"out of memory", hint{errno: unix.ENOMEM}},
	{"address not available", hint{errno: unix.EADDRNOTAVAIL}},
	{"access is denied", hint{errno: unix.EACCES}},

	{"not found", hint{errno: unix.ENOENT, weak: true}},
	{"cannot find", hint{errno: unix.ENOENT, weak: true}},
	{"can't find", hint{errno: unix.ENOENT, weak: true}},
	{"could not find", hint{errno: unix.ENOENT, weak: true}},
	{"does not exist", hint{errno: unix.ENOENT, weak: true}},
	{"doesn't exist", hint{errno: unix.ENOENT, weak: true}},
	{"no such file", hint{errno: unix.ENOENT, weak: true}},
	{"bad interpreter", hint{errno: unix.ENOENT, weak: true}},
	{"access denied", hint{errno: unix.EACCES, weak: true}},
	{"accessdenied", hint{errno: unix.EACCES, weak: true}},
	{"not permitted", hint{errno: unix.EPERM, weak: true}},
	{"cannot execute", hint{errno: unix.ENOEXEC, weak: true}},
	{"already exists", hint{errno: unix.EEXIST, weak: true}},
	{"in use", hint{errno: unix.EADDRINUSE, ops: bindOps, weak: true}},
	{"already allocated", hint{errno: unix.EADDRINUSE, ops: bindOps, weak: true}},
	{"connect", hint{errno: unix.ECONNREFUSED, ops: netOps, weak: true}},
	{"connect", hint{errno: unix.ETIMEDOUT, ops: netOps, weak: true}},
	{"connect", hint{errno: unix.ENETUNREACH, ops: netOps, weak: true}},
	{"connect", hint{errno: unix.EHOSTUNREACH, ops: netOps, weak: true}},
	{"connect", hint{errno: unix.ENOENT, ops: netOps, weak: true}},
	{"file watchers", hint{errno: unix.ENOSPC, ops: watch}},
	{"inotify", hint{errno: unix.ENOSPC, ops: watch}},
	{"inotify", hint{errno: unix.EMFILE, ops: watch}},
	{"lock", hint{errno: unix.EAGAIN, ops: lockOps}},
	{"lock", hint{errno: unix.EACCES, ops: lockOps}},
	{"another process", hint{errno: unix.EAGAIN, ops: lockOps}},
	{"another instance", hint{errno: unix.EAGAIN, ops: lockOps}},
	{"already running", hint{errno: unix.EAGAIN, ops: lockOps}},
}

// known are the errors looked for by their standard text and symbol.
var known = []unix.Errno{
	unix.EPERM, unix.ENOENT, unix.ENXIO, unix.E2BIG, unix.ENOEXEC, unix.EAGAIN, unix.ENOMEM, unix.EACCES,
	unix.EBUSY, unix.EEXIST, unix.EXDEV, unix.ENODEV, unix.ENOTDIR, unix.EISDIR, unix.EINVAL, unix.ENFILE,
	unix.EMFILE, unix.ENOTTY, unix.ETXTBSY, unix.EFBIG, unix.ENOSPC, unix.EROFS, unix.EMLINK, unix.ENAMETOOLONG,
	unix.ENOLCK, unix.ENOTEMPTY, unix.ELOOP, unix.EDQUOT, unix.EIO, unix.EADDRINUSE, unix.EADDRNOTAVAIL,
	unix.ENETUNREACH, unix.EHOSTUNREACH, unix.ECONNREFUSED, unix.ETIMEDOUT, unix.EAFNOSUPPORT, unix.EOPNOTSUPP,
	unix.EPIPE, unix.ESTALE, unix.EOVERFLOW,
}

var (
	symbols  = map[string]unix.Errno{}
	standard []phrase
)

func init() {
	for _, e := range known {
		symbols[unix.ErrnoName(e)] = e
		standard = append(standard, phrase{strings.ToLower(e.Error()), hint{errno: e}})
	}
}

var (
	symbolPattern = regexp.MustCompile(`\bE[A-Z0-9]{3,14}\b`)
	numberPattern = regexp.MustCompile(`(?i)\b(?:os error|errno)\b[\s:=]*-?(\d{1,3})\b`)
	pathPattern   = regexp.MustCompile("(?:^|[\\s'\"`(\\[=:])(/[^\\s'\"`)\\]:,;]+)")
	failureWords  = regexp.MustCompile(`(?i)\b(?:failed to|cannot|can't|could not|couldn't|unable to|missing|refused|denied)\b`)
	warningWords  = regexp.MustCompile(`(?i)\b(?:warn|warning|notice|info|debug)\b`)
	newError      = regexp.MustCompile(`(?i)^\s*(?:[\w.]*(?:error|exception)\b|panic:|fatal|assert|traceback)`)
)

// hints returns what a line says about its error. Certain ones come first.
func hints(line string) []hint {
	var list []hint
	for _, s := range symbolPattern.FindAllString(line, 8) {
		if e, ok := symbols[s]; ok {
			list = append(list, hint{errno: e})
		}
	}
	for _, m := range numberPattern.FindAllStringSubmatch(line, 4) {
		if n, _ := strconv.Atoi(m[1]); n > 0 {
			list = append(list, hint{errno: unix.Errno(n)})
		}
	}
	lower := strings.ToLower(line)
	for _, set := range [][]phrase{standard, phrases} {
		for _, p := range set {
			if strings.Contains(lower, p.words) {
				list = append(list, p.hint)
			}
		}
	}
	return list
}

// How a line can name what a call was about.
const (
	unnamed   = iota
	namedBase // by file name or port
	namedFull // by its whole path, as the program gave it, or by address and port
)

// names reports how a line names the object of a call.
func names(line string, c *tracer.Call) int {
	best := unnamed
	for _, p := range []string{c.Path, c.Path2} {
		if p == "" || p == "." || p == "/" {
			continue
		}
		if len(p) > 1 && hasWord(line, p) {
			return namedFull
		}
		if base := path.Base(p); len(base) > 1 && hasWord(line, base) {
			best = namedBase
		}
	}
	if a := c.Addr; a != nil {
		if a.Path != "" && hasWord(line, a.Path) {
			return namedFull
		}
		if a.IP.IsValid() {
			if strings.Contains(line, a.IP.String()) {
				return namedFull
			}
			if a.IP.Port() != 0 && hasWord(line, strconv.Itoa(int(a.IP.Port()))) {
				best = namedBase
			}
		}
	}
	return best
}

// hasWord reports whether line contains word with no letter, digit or other
// character of a file name directly around it.
func hasWord(line, word string) bool {
	for from := 0; ; {
		i := strings.Index(line[from:], word)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(word)
		before, _ := utf8.DecodeLastRuneInString(line[:start])
		after, _ := utf8.DecodeRuneInString(line[end:])
		if after == '.' { // the end of a sentence, or an extension?
			next, _ := utf8.DecodeRuneInString(line[end+1:])
			if !inName(next) {
				after = ' '
			}
		}
		if (start == 0 || !inName(before) || before == '/' && !strings.HasPrefix(word, "/")) && (end == len(line) || !inName(after)) {
			return true
		}
		from = start + 1
	}
}

func inName(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.' || r == '/'
}

// namesOther reports whether a line names an absolute path that has nothing
// to do with the call.
func namesOther(line string, c *tracer.Call) bool {
	if c.Path == "" {
		return false
	}
	full := c.Path
	if !strings.HasPrefix(full, "/") {
		full = path.Join(c.Dir, c.Path)
	}
	other := false
	for _, m := range pathPattern.FindAllStringSubmatch(line, 8) {
		p := strings.TrimRight(m[1], ".")
		if len(p) < 2 {
			continue
		}
		if strings.HasPrefix(full, p) || strings.HasPrefix(p, full) {
			return false
		}
		other = true
	}
	return other
}

// noise recognises failures that happen in healthy programs all the time:
// optional files of the C library and the runtime.
func noise(c *tracer.Call) bool {
	if a := c.Addr; a != nil && a.Path != "" {
		return strings.Contains(a.Path, "nscd") || a.Path == "/dev/log" || strings.HasPrefix(a.Path, "/run/systemd/")
	}
	if c.Errno != unix.ENOENT && c.Errno != unix.ENOTDIR {
		return false
	}
	switch p := c.Path; {
	case strings.HasPrefix(p, "/etc/ld.so."), strings.HasSuffix(p, ".mo"), strings.Contains(p, "/locale/"), strings.Contains(p, "/locales/"),
		strings.Contains(p, "gconv"), strings.Contains(p, "glibc-hwcaps"), strings.HasSuffix(p, "/locale-archive"),
		strings.HasPrefix(p, "/sys/"), strings.HasPrefix(p, "/proc/"), strings.Contains(p, "__pycache__"),
		strings.HasSuffix(p, "pyvenv.cfg"), strings.HasPrefix(p, "/etc/localtime"), strings.HasPrefix(p, "/usr/share/zoneinfo"):
		return true
	}
	return false
}
