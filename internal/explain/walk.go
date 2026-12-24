//go:build linux && (amd64 || arm64)

package explain

import (
	"path"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// place is the result of following a path the way the kernel does.
type place struct {
	path   string // the path from the root, without resolving links
	real   string // as far as it could be followed, with links resolved
	exists bool
	stat   unix.Stat_t // of real, if exists
	dir    unix.Stat_t // of the directory real is in
	parent string      // that directory

	// At most one of these says why it could not be followed to the end.
	missing string // first part that does not exist
	notDir  string // a file used as a directory
	denied  string // directory that may not be passed through
	loop    bool

	last bool   // the missing part is the last one, so it could be created
	link string // last symbolic link followed
	to   string // what that link says
}

const maxLinks = 40 // as in the kernel

// walk follows a path one component at a time. The kernel could do it for
// us, but would only tell us the same error the program got.
func (v *view) walk(dir, name string, follow bool) place {
	full := name
	if !strings.HasPrefix(name, "/") {
		full = strings.TrimSuffix(dir, "/") + "/" + name
	}
	p := place{path: tidy(full), real: "/", parent: "/"}
	if unix.Lstat(v.root+"/", &p.stat) != nil {
		return p
	}
	p.dir = p.stat
	todo := strings.Split(full, "/")
	for links := 0; len(todo) > 0; {
		part := todo[0]
		todo = todo[1:]
		last := strings.Trim(strings.Join(todo, ""), "/") == ""
		if part == "" || part == "." {
			continue
		}
		if p.stat.Mode&unix.S_IFMT != unix.S_IFDIR {
			p.notDir = p.real
			return p
		}
		if !v.may(&p.stat, mayExec) {
			p.denied = p.real
			return p
		}
		if part == ".." {
			p.real = path.Dir(p.real)
			_ = unix.Lstat(v.root+p.real, &p.stat)
			continue
		}
		if p.real == "/proc" && (part == "self" || part == "thread-self") {
			part = strconv.Itoa(v.pid)
		}
		next := path.Join(p.real, part)
		var st unix.Stat_t
		switch err := unix.Lstat(v.root+next, &st); err {
		case nil:
		case unix.EACCES:
			p.denied = p.real
			return p
		default:
			p.dir, p.parent = p.stat, p.real
			p.missing, p.last, p.real = next, last, next
			return p
		}
		if st.Mode&unix.S_IFMT == unix.S_IFLNK && (!last || follow || len(todo) > 0) {
			target := readlink(v.root + next)
			if strings.HasPrefix(next, "/proc/") && !strings.HasPrefix(target, "/") {
				// A pipe or a socket, which has no name to follow.
				_ = unix.Stat(v.root+next, &st)
			} else {
				if links++; links > maxLinks {
					p.loop, p.link, p.to = true, next, target
					return p
				}
				p.link, p.to = next, target
				if strings.HasPrefix(target, "/") {
					p.real = "/"
					_ = unix.Lstat(v.root+"/", &p.stat)
				}
				todo = append(strings.Split(target, "/"), todo...)
				continue
			}
		}
		p.dir, p.parent = p.stat, p.real
		p.stat, p.real = st, next
	}
	p.exists = true
	return p
}

// tidy shortens a path for display. Unlike path.Clean it keeps "..", which
// means something else after a symbolic link.
func tidy(p string) string {
	parts := strings.Split(p, "/")
	keep := parts[:0]
	for _, part := range parts {
		if part != "" && part != "." {
			keep = append(keep, part)
		}
	}
	return "/" + strings.Join(keep, "/")
}

func readlink(name string) string {
	var buf [unix.PathMax]byte
	n, err := unix.Readlink(name, buf[:])
	if err != nil {
		return ""
	}
	return string(buf[:n])
}

// mount describes the file system a path is on.
type mount struct {
	point, kind string
	readOnly    bool
	noExec      bool
	noDev       bool
}

func (v *view) mountOf(real string) (mount, bool) {
	var best mount
	found := false
	for line := range eachLine(v.proc + "/mountinfo") {
		// ID parent major:minor root point options [tags] - type source super-options
		left, right, ok := strings.Cut(line, " - ")
		l, r := strings.Fields(left), strings.Fields(right)
		if !ok || len(l) < 6 || len(r) < 1 {
			continue
		}
		point := unescape(l[4])
		if !within(real, point) || len(point) < len(best.point) {
			continue
		}
		options := "," + l[5] + ","
		if len(r) > 2 {
			if strings.Contains(","+r[2]+",", ",ro,") {
				options += "ro,"
			}
		}
		best = mount{
			point: point, kind: r[0],
			readOnly: strings.Contains(options, ",ro,"),
			noExec:   strings.Contains(options, ",noexec,"),
			noDev:    strings.Contains(options, ",nodev,"),
		}
		found = true
	}
	return best, found
}

// within reports whether a path is dir or below it.
func within(p, dir string) bool {
	return p == dir || dir == "/" || strings.HasPrefix(p, dir+"/")
}

// unescape undoes the octal escapes the kernel uses in /proc files.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
