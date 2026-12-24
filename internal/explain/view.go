//go:build linux && (amd64 || arm64)

package explain

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// scanTime bounds searches through /proc. The traced process is stopped while
// they run.
const scanTime = 500 * time.Millisecond

// view is the system as one process sees it: its root directory, its
// identity and its capabilities.
type view struct {
	pid      int
	proc     string // "/proc/PID", or "/proc/self" if the process is gone
	root     string // prefix for absolute paths, "" if it has the same root as we do
	uid, gid int
	groups   []int
	caps     uint64
	inner    bool // in a user namespace, where capabilities cover only its own users' files
	alive    bool
	deadline time.Time
}

const (
	capDACOverride   = 1
	capDACReadSearch = 2
	capFowner        = 3
)

func newView(pid int) *view {
	v := &view{pid: pid, proc: "/proc/" + strconv.Itoa(pid), deadline: time.Now().Add(scanTime)}
	status, err := os.ReadFile(v.proc + "/status")
	if err != nil {
		v.proc = "/proc/self"
		status, _ = os.ReadFile(v.proc + "/status")
	} else {
		v.alive = true
	}
	for line := range strings.Lines(string(status)) {
		key, value, _ := strings.Cut(line, ":")
		fields := strings.Fields(value)
		switch {
		case key == "Uid" && len(fields) == 4: // real, effective, saved, file system
			v.uid, _ = strconv.Atoi(fields[3])
		case key == "Gid" && len(fields) == 4:
			v.gid, _ = strconv.Atoi(fields[3])
		case key == "Groups":
			for _, g := range fields {
				if n, err := strconv.Atoi(g); err == nil {
					v.groups = append(v.groups, n)
				}
			}
		case key == "CapEff" && len(fields) == 1:
			v.caps, _ = strconv.ParseUint(fields[0], 16, 64)
		}
	}
	uids, _ := os.ReadFile(v.proc + "/uid_map")
	v.inner = len(uids) > 0 && !slices.Equal(strings.Fields(string(uids)), []string{"0", "0", "4294967295"})
	if v.alive {
		if !v.shares("user") {
			v.caps = 0 // they do not extend to files from outside the namespace
		}
		if root, _ := os.Readlink(v.proc + "/root"); root != "/" || !v.shares("mnt") {
			v.root = v.proc + "/root"
		}
	}
	return v
}

// shares reports whether the process is in the same namespace as we are.
func (v *view) shares(ns string) bool {
	theirs, err1 := os.Readlink(v.proc + "/ns/" + ns)
	ours, err2 := os.Readlink("/proc/self/ns/" + ns)
	return err1 != nil || err2 != nil || theirs == ours
}

func (v *view) has(capability int) bool { return v.caps&(1<<capability) != 0 }

// Bits of a permission request, as in a file mode.
const (
	mayRead  = 4
	mayWrite = 2
	mayExec  = 1
)

// may reports whether the mode bits let the process do what want says.
func (v *view) may(st *unix.Stat_t, want uint32) bool {
	isDir := st.Mode&unix.S_IFMT == unix.S_IFDIR
	// The owner of a file from outside a user namespace is shown as this ID.
	const outside = 65534
	powerless := v.inner && (st.Uid == outside || st.Gid == outside)
	if !powerless && v.has(capDACOverride) && (isDir || want&mayExec == 0 || st.Mode&0o111 != 0) {
		return true
	}
	if !powerless && v.has(capDACReadSearch) && (want == mayRead || isDir && want&mayWrite == 0) {
		return true
	}
	bits := st.Mode
	switch {
	case int(st.Uid) == v.uid:
		bits >>= 6
	case v.inGroup(int(st.Gid)):
		bits >>= 3
	}
	return bits&want == want
}

func (v *view) inGroup(gid int) bool { return gid == v.gid || slices.Contains(v.groups, gid) }

// me describes who the process runs as.
func (v *view) me() string { return userName(v.uid) }

func userName(uid int) string {
	if name := lookupID("/etc/passwd", uid); name != "" {
		return fmt.Sprintf("%s (uid %d)", name, uid)
	}
	return fmt.Sprintf("uid %d", uid)
}

func groupName(gid int) string {
	if name := lookupID("/etc/group", gid); name != "" {
		return name
	}
	return fmt.Sprintf("gid %d", gid)
}

// lookupID finds a name in /etc/passwd or /etc/group. The os/user package
// would link the C library.
func lookupID(file string, id int) string {
	for line := range eachLine(file) {
		if f := strings.Split(line, ":"); len(f) > 2 && f[2] == strconv.Itoa(id) {
			return f[0]
		}
	}
	return ""
}

// listedIn reports whether /etc/group makes a user a member of a group. The
// process may not know yet: membership is read at login.
func listedIn(uid, gid int) bool {
	user := lookupID("/etc/passwd", uid)
	for line := range eachLine("/etc/group") {
		if f := strings.Split(line, ":"); len(f) > 3 && f[2] == strconv.Itoa(gid) {
			return user != "" && slices.Contains(strings.Split(strings.TrimSpace(f[3]), ","), user)
		}
	}
	return false
}

func eachLine(file string) func(func(string) bool) {
	data, _ := os.ReadFile(file)
	return func(yield func(string) bool) {
		for line := range strings.Lines(string(data)) {
			if !yield(strings.TrimSuffix(line, "\n")) {
				return
			}
		}
	}
}

func readNumber(file string) (uint64, bool) {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, false
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	return n, err == nil
}

// limit returns a resource limit of the process, such as "Max open files".
func (v *view) limit(name string) (soft, hard string) {
	for line := range eachLine(v.proc + "/limits") {
		if rest, ok := strings.CutPrefix(line, name); ok {
			if f := strings.Fields(rest); len(f) >= 2 {
				return f[0], f[1]
			}
		}
	}
	return "", ""
}

// holder is a process found by a search.
type holder struct {
	pid  int
	name string
	uid  int
}

func (h holder) String() string {
	return fmt.Sprintf("%s (PID %d, user %s)", show(h.name), h.pid, ownerName(h.uid))
}

func (v *view) describe(pid int) holder {
	h := holder{pid: pid, name: "?"}
	dir := "/proc/" + strconv.Itoa(pid)
	if comm, err := os.ReadFile(dir + "/comm"); err == nil {
		h.name = strings.TrimSpace(string(comm))
	}
	var st unix.Stat_t
	if unix.Stat(dir, &st) == nil {
		h.uid = int(st.Uid)
	}
	return h
}

// eachPID calls f for every process until it returns false or time is up. It
// reports whether all were visited.
func (v *view) eachPID(f func(pid int) bool) bool {
	dir, err := os.Open("/proc")
	if err != nil {
		return false
	}
	defer dir.Close()
	names, _ := dir.Readdirnames(-1)
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		if time.Now().After(v.deadline) {
			return false
		}
		if !f(pid) {
			return false
		}
	}
	return true
}

// eachFD calls f with the number and target of every open descriptor of a
// process. It reports whether we were allowed to look.
func eachFD(pid int, f func(fd, target string) bool) bool {
	path := "/proc/" + strconv.Itoa(pid) + "/fd"
	dir, err := os.Open(path)
	if err != nil {
		return false
	}
	defer dir.Close()
	names, _ := dir.Readdirnames(-1)
	for _, fd := range names {
		if target, err := os.Readlink(path + "/" + fd); err == nil && !f(fd, target) {
			break
		}
	}
	return true
}

// owners returns the processes that have a descriptor with the given target,
// such as "socket:[123]".
func (v *view) owners(match func(pid int, fd, target string) bool) []holder {
	var found []holder
	v.eachPID(func(pid int) bool {
		eachFD(pid, func(fd, target string) bool {
			if match(pid, fd, target) {
				found = append(found, v.describe(pid))
				return false
			}
			return true
		})
		return len(found) < 5
	})
	return found
}
