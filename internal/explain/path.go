//go:build linux && (amd64 || arm64)

package explain

import (
	"fmt"
	"os"
	"path"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

// maxEntries bounds how much of a directory is read to look for similar names.
const maxEntries = 5000

// path explains a failed call that names a file.
func (v *view) path(s Subject) Finding {
	c := s.Call
	p := v.walk(c.Dir, c.Path, follows(c))
	if c.Path2 != "" {
		// Two names: explain the one that is the problem.
		if second := v.walk(c.Dir2, c.Path2, false); p.exists && c.Errno != unix.EXDEV {
			other := *c
			other.Path, other.Dir = c.Path2, c.Dir2
			if c.Errno != unix.EACCES && c.Errno != unix.EPERM || v.changes(&p.dir) {
				p, c = second, &other
			}
		}
	}
	f := Finding{Summary: fmt.Sprintf("could not %s %s: %s", verb(c), show(p.path), c.Errno.Error())}

	switch c.Errno {
	case unix.ENOENT, unix.ENOTDIR, unix.ELOOP:
		v.notThere(&f, s, c, p)
	case unix.EACCES, unix.EPERM:
		v.refused(&f, c, p)
	case unix.EROFS:
		f.Code = "read-only-filesystem"
		if m, ok := v.mountOf(p.real); ok {
			f.fact("The file system mounted at %s (%s) is read-only", show(m.point), m.kind)
		}
	case unix.EEXIST:
		f.Code = "already-exists"
		if p.exists {
			f.fact("There is already a %s at %s", kind(&p.stat), show(p.path))
		}
	case unix.EISDIR:
		f.Code = "is-a-directory"
		f.fact("%s is a directory, and the program used it as a file", show(p.path))
	case unix.ENOTEMPTY:
		f.Code = "directory-not-empty"
		if names := v.entries(p.real, 4); len(names) > 0 {
			f.fact("It contains %s", someNames(names))
		}
	case unix.EXDEV:
		f.Code = "different-filesystems"
		to := v.walk(c.Dir2, c.Path2, false)
		a, _ := v.mountOf(p.real)
		b, _ := v.mountOf(to.real)
		f.fact("%s is on the file system mounted at %s, and %s on the one at %s", show(p.path), show(a.point), show(to.path), show(b.point))
		f.fact("A file can be renamed or linked only within one mounted file system; to move it further, it has to be copied")
	case unix.ENAMETOOLONG:
		f.Code = "name-too-long"
		f.fact("The path is %d bytes long and its longest part %d. The usual limits are 4095 and 255", len(p.path), longest(p.path))
	case unix.ETXTBSY:
		f.Code = "program-in-use"
		f.fact("%s is a program that is running at the moment", show(p.path))
		if p.exists {
			for _, h := range v.running(&p.stat) {
				f.fact("It is run by %s", h)
			}
		}
	case unix.EBUSY:
		f.Code = "busy"
		if m, ok := v.mountOf(p.real); ok && m.point == p.real {
			f.fact("%s is a mount point", show(p.real))
		}
	case unix.EINVAL:
		f.Code = "invalid-argument"
	default:
		f.Code = "call-failed"
	}
	return f
}

// follows reports whether a call follows a symbolic link in the last place.
func follows(c *tracer.Call) bool {
	switch c.Op {
	case tracer.OpReadlink, tracer.OpMkdir, tracer.OpRmdir, tracer.OpUnlink, tracer.OpRename, tracer.OpLink, tracer.OpSymlink, tracer.OpMknod:
		return false
	case tracer.OpStat:
		return c.Name != "lstat" && c.Flags&unix.AT_SYMLINK_NOFOLLOW == 0
	case tracer.OpOpen:
		return c.Flags&unix.O_NOFOLLOW == 0
	}
	return true
}

// changesParent reports whether a call adds or removes a directory entry.
func changesParent(c *tracer.Call, p place) bool {
	switch c.Op {
	case tracer.OpMkdir, tracer.OpRmdir, tracer.OpUnlink, tracer.OpRename, tracer.OpLink, tracer.OpSymlink, tracer.OpMknod, tracer.OpBind:
		return true
	case tracer.OpOpen:
		return c.Flags&unix.O_CREAT != 0 && !p.exists
	}
	return false
}

func (v *view) changes(dir *unix.Stat_t) bool { return v.may(dir, mayWrite|mayExec) }

// notThere explains ENOENT, ENOTDIR and ELOOP.
func (v *view) notThere(f *Finding, s Subject, c *tracer.Call, p place) {
	switch {
	case p.loop:
		f.Code = "link-loop"
		f.fact("The symbolic links lead in a circle: %s points to %s", show(p.link), show(p.to))
		return
	case p.notDir != "":
		f.Code = "not-a-directory"
		f.fact("%s is a %s, so nothing can be inside it", show(p.notDir), kind(&p.stat))
		return
	case p.missing == "":
		f.Code = "not-found"
		if p.exists {
			f.fact("It exists now, so it was created just after the program looked")
		}
		return
	}
	f.Code = "not-found"
	if strings.HasSuffix(c.Dir, " (deleted)") {
		f.Code = "working-directory-deleted"
		f.fact("The directory the program runs in has been deleted: %s", show(strings.TrimSuffix(c.Dir, " (deleted)")))
		f.try("Change to a directory that exists")
		return
	}
	switch {
	case p.link != "" && !within(p.path, p.missing):
		f.Code = "dangling-link"
		f.fact("%s is a symbolic link to %s, which does not exist", show(p.link), show(p.to))
	case !p.last:
		f.fact("The directory %s does not exist", show(p.missing))
		f.fact("%s exists", show(p.parent))
	default:
		f.fact("The directory %s exists, but contains no %s", show(p.parent), show(path.Base(p.missing)))
	}
	if !strings.HasPrefix(c.Path, "/") {
		f.fact("The program asked for %s, relative to %s", show(c.Path), show(c.Dir))
	}
	if first, _, _ := strings.Cut(c.Path, "/"); strings.HasPrefix(first, "~") || strings.HasPrefix(first, "$") {
		f.fact("%s was taken literally. Only a shell replaces it, and only outside quotes", show(first))
	}
	if name := path.Base(p.missing); strings.TrimSpace(name) != name {
		f.fact("The name begins or ends with white space: %q", name)
	}
	if len(s.Tried) > 1 {
		f.fact("It was looked for in %s: %s", plural(len(s.Tried), "place", "places"), someNames(s.Tried))
	}
	if similar := v.similar(p.parent, path.Base(p.missing)); similar != "" {
		f.fact("There is a similar name: %s", show(path.Join(p.parent, similar)))
	}
}

// refused explains EACCES and EPERM.
func (v *view) refused(f *Finding, c *tracer.Call, p place) {
	f.Code = "permission-denied"
	if p.denied != "" {
		f.Summary += fmt.Sprintf(" at %s", show(p.denied))
		var st unix.Stat_t
		if unix.Stat(v.root+p.denied, &st) == nil {
			f.fact("The directory %s has %s", show(p.denied), ownership(&st))
			v.lacks(f, c, &st, mayExec, "may not pass through it")
		}
		return
	}
	if !p.exists && !p.last {
		f.fact("%s does not exist", show(p.missing))
		return
	}

	parent := changesParent(c, p)
	if c.Errno == unix.EPERM && v.byAttribute(f, c, p, parent) {
		return
	}
	if parent {
		if !v.changes(&p.dir) {
			f.fact("That needs write access to the directory %s, which has %s", show(p.parent), ownership(&p.dir))
			v.lacks(f, c, &p.dir, mayWrite|mayExec, "may not change it")
			return
		}
		if p.exists && p.dir.Mode&unix.S_ISVTX != 0 && int(p.dir.Uid) != v.uid && int(p.stat.Uid) != v.uid && !v.has(capFowner) {
			f.Code = "sticky-directory"
			f.fact("%s is a sticky directory: only the owner of a file may remove or rename it", show(p.parent))
			f.fact("%s belongs to %s, and the program runs as %s", show(p.path), userName(int(p.stat.Uid)), v.me())
			return
		}
	} else if p.exists {
		want, text := wanted(c)
		if want != 0 && !v.may(&p.stat, want) {
			f.fact("%s has %s", show(p.real), ownership(&p.stat))
			v.lacks(f, c, &p.stat, want, "may not "+text+" it")
			return
		}
		if (c.Op == tracer.OpChmod || c.Op == tracer.OpTouch) && int(p.stat.Uid) != v.uid && !v.has(capFowner) {
			f.fact("Only the owner of a file may do this. %s belongs to %s, and the program runs as %s", show(p.real), userName(int(p.stat.Uid)), v.me())
			return
		}
		if c.Op == tracer.OpChown && v.uid != 0 {
			f.fact("Only root may give a file to another user, and the program runs as %s", v.me())
			return
		}
		if c.Op == tracer.OpOpen && c.Flags&unix.O_CREAT != 0 && p.dir.Mode&unix.S_ISVTX != 0 && int(p.stat.Uid) != v.uid {
			if n, ok := readNumber("/proc/sys/fs/protected_regular"); ok && n > 0 {
				f.Code = "protected-file"
				f.fact("%s is in a sticky directory and belongs to %s, while the program runs as %s", show(p.real), userName(int(p.stat.Uid)), v.me())
				f.fact("With fs.protected_regular = %d, opening such a file with O_CREAT is refused, even for root", n)
				return
			}
		}
	}
	if m, ok := v.mountOf(p.real); ok && m.noExec && c.Op == tracer.OpMap {
		f.Code = "noexec-mount"
		f.fact("The file system mounted at %s has the option noexec, so no code can be loaded from it", show(m.point))
		return
	}
	v.elsewhere(f, p)
}

// elsewhere says what else can refuse access when the mode bits do not.
func (v *view) elsewhere(f *Finding, p place) {
	f.fact("The owner and mode of the file and its directories would allow this, so something else refused it")
	if n, err := unix.Getxattr(v.root+p.real, "system.posix_acl_access", nil); err == nil && n > 0 {
		f.fact("%s has an access control list; see getfacl", show(p.real))
		return
	}
	label, err := os.ReadFile(v.proc + "/attr/current")
	if profile := strings.TrimRight(string(label), "\x00\n"); err == nil && profile != "" && profile != "unconfined" {
		f.fact("The process is confined by a security module, as %s", show(profile))
		return
	}
	if m, ok := v.mountOf(p.real); ok && (strings.HasPrefix(m.kind, "nfs") || strings.HasPrefix(m.kind, "fuse") || m.kind == "cifs" || m.kind == "9p") {
		f.fact("It is on a %s file system, which can have rules of its own", m.kind)
	}
}

// byAttribute recognises files made immutable or append-only.
func (v *view) byAttribute(f *Finding, c *tracer.Call, p place, parent bool) bool {
	const immutable, appendOnly = 0x10, 0x20 // FS_IMMUTABLE_FL, FS_APPEND_FL
	check := func(name string) bool {
		flags := attributes(v.root + name)
		word, option := "immutable", "i"
		switch {
		case flags&immutable != 0:
		case flags&appendOnly != 0:
			word, option = "append-only", "a"
		default:
			return false
		}
		f.Code = "immutable-file"
		f.fact("%s has been made %s with chattr, which binds root as well", show(name), word)
		f.try("sudo chattr -%s %s", option, shellQuote(name))
		return true
	}
	return p.exists && check(p.real) || parent && check(p.parent)
}

// harmless reports whether a file can be opened without consequences. Opening
// a pipe may block, and opening a device can set something in motion.
func harmless(name string) bool {
	var st unix.Stat_t
	if unix.Lstat(name, &st) != nil {
		return false
	}
	t := st.Mode & unix.S_IFMT
	return t == unix.S_IFREG || t == unix.S_IFDIR
}

func attributes(name string) uint32 {
	if !harmless(name) {
		return 0
	}
	fd, err := unix.Open(name, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NOCTTY, 0)
	if err != nil {
		return 0
	}
	defer unix.Close(fd)
	var flags uint64 // the kernel writes an int, whatever the request says
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), unix.FS_IOC_GETFLAGS, uintptr(unsafe.Pointer(&flags)))
	if errno != 0 {
		return 0
	}
	return uint32(flags)
}

// lacks says that the process has no permission, and why that may surprise.
func (v *view) lacks(f *Finding, c *tracer.Call, st *unix.Stat_t, want uint32, what string) {
	f.fact("The program runs as %s and %s", v.me(), what)
	gid := int(st.Gid)
	if int(st.Uid) == v.uid || v.inGroup(gid) || (st.Mode>>3)&want != want {
		return
	}
	group := groupName(gid)
	f.fact("Members of the group %s may", group)
	if listedIn(v.uid, gid) {
		f.Code = "group-not-active"
		f.fact("This user is a member according to /etc/group, but the session began before that and does not know")
		f.try("Log out and in again, or start a shell with: newgrp %s", shellQuote(group))
	}
}

// wanted returns the access a call needs to the file itself.
func wanted(c *tracer.Call) (bits uint32, text string) {
	switch c.Op {
	case tracer.OpOpen:
		switch c.Flags & unix.O_ACCMODE {
		case unix.O_RDONLY:
			if c.Flags&unix.O_TRUNC != 0 {
				return mayRead | mayWrite, "write to"
			}
			return mayRead, "read"
		case unix.O_WRONLY:
			return mayWrite, "write to"
		}
		return mayRead | mayWrite, "read and write"
	case tracer.OpAccess:
		bits = uint32(c.Flags & 7)
		switch {
		case bits&mayWrite != 0:
			return bits, "write to"
		case bits&mayExec != 0:
			return bits, "execute"
		}
		return bits, "read"
	case tracer.OpTruncate, tracer.OpConnect:
		return mayWrite, "write to"
	case tracer.OpChdir:
		return mayExec, "enter"
	case tracer.OpExec:
		return mayExec, "execute"
	case tracer.OpWatch:
		return mayRead, "read"
	}
	return 0, ""
}

func ownership(st *unix.Stat_t) string {
	return fmt.Sprintf("owner %s, group %s and mode %04o", ownerName(int(st.Uid)), groupName(int(st.Gid)), st.Mode&0o7777)
}

func ownerName(uid int) string {
	if name := lookupID("/etc/passwd", uid); name != "" {
		return name
	}
	return fmt.Sprintf("uid %d", uid)
}

func kind(st *unix.Stat_t) string {
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		return "directory"
	case unix.S_IFLNK:
		return "symbolic link"
	case unix.S_IFSOCK:
		return "socket"
	case unix.S_IFIFO:
		return "named pipe"
	case unix.S_IFCHR, unix.S_IFBLK:
		return "device"
	}
	return "regular file"
}

// entries returns up to n names in a directory.
func (v *view) entries(dir string, n int) []string {
	d, err := os.Open(v.root + dir)
	if err != nil {
		return nil
	}
	defer d.Close()
	names, _ := d.Readdirnames(n)
	return names
}

func someNames(names []string) string {
	const most = 3
	shown := make([]string, 0, most)
	for _, n := range names[:min(len(names), most)] {
		shown = append(shown, show(n))
	}
	text := strings.Join(shown, ", ")
	if len(names) > most {
		text += " and more"
	}
	return text
}

func longest(p string) int {
	n := 0
	for part := range strings.SplitSeq(p, "/") {
		n = max(n, len(part))
	}
	return n
}

// similar finds a name in dir that differs from name only in case, or in a
// letter or two if it is long enough for that to mean something.
func (v *view) similar(dir, name string) string {
	best, bestDistance := "", 3
	if len(name) < 8 {
		bestDistance = 2
	}
	for _, other := range v.entries(dir, maxEntries) {
		if strings.EqualFold(other, name) {
			return other
		}
		if len(name) < 4 {
			continue
		}
		if d := distance(name, other, bestDistance); d < bestDistance {
			best, bestDistance = other, d
		}
	}
	return best
}

// distance is the number of letters to insert, remove, replace or swap to
// turn a into b, or limit if there are at least that many.
func distance(a, b string, limit int) int {
	if d := len(a) - len(b); d >= limit || -d >= limit {
		return limit
	}
	var before, row []int
	next := make([]int, len(b)+1)
	for j := range next {
		next[j] = j
	}
	for i := 1; i <= len(a); i++ {
		before, row, next = row, next, make([]int, len(b)+1)
		next[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			next[j] = min(row[j]+1, next[j-1]+1, row[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				next[j] = min(next[j], before[j-2]+1)
			}
		}
	}
	return min(next[len(b)], limit)
}

// shellQuote makes a word safe to paste into a shell.
func shellQuote(s string) string {
	plain := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._-+:@%,=", r)
	}
	if s != "" && s[0] != '-' && strings.IndexFunc(s, func(r rune) bool { return !plain(r) }) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
