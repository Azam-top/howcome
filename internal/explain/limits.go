//go:build linux && (amd64 || arm64)

package explain

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

// descriptors explains EMFILE and ENFILE.
func (v *view) descriptors(c *tracer.Call) Finding {
	f := Finding{Code: "too-many-open-files", Summary: fmt.Sprintf("could not %s: too many files are open", verb(c))}
	if c.Path != "" {
		f.Summary = fmt.Sprintf("could not %s %s: too many files are open", verb(c), show(c.Path))
	}
	if c.Errno == unix.ENFILE {
		f.Code = "system-file-limit"
		if n, ok := readNumber("/proc/sys/fs/file-max"); ok {
			f.fact("The limit of the whole system has been reached: fs.file-max = %d", n)
		}
		return f
	}
	soft, hard := v.limit("Max open files")
	f.fact("The process may have %s open at once, and could raise that to %s", soft, hard)
	total, kinds := 0, map[string]int{}
	if v.alive {
		eachFD(v.pid, func(_, target string) bool {
			total++
			switch {
			case strings.HasPrefix(target, "socket:"):
				kinds["sockets"]++
			case strings.HasPrefix(target, "pipe:"):
				kinds["pipes"]++
			case strings.HasPrefix(target, "anon_inode:"):
				kinds["internal descriptors"]++
			default:
				kinds["files in "+show(path.Dir(target))]++
			}
			return true
		})
	}
	if total > 0 {
		names := make([]string, 0, len(kinds))
		for k := range kinds {
			names = append(names, k)
		}
		slices.SortFunc(names, func(a, b string) int {
			if kinds[a] != kinds[b] {
				return kinds[b] - kinds[a]
			}
			return strings.Compare(a, b)
		})
		f.fact("It has %d open, most of them %s (%d)", total, names[0], kinds[names[0]])
	}
	if soft != hard && hard != "" {
		f.try("ulimit -n %s", hard)
	}
	return f
}

// space explains ENOSPC and EDQUOT.
func (v *view) space(c *tracer.Call) Finding {
	target := c.File
	if c.Path != "" {
		p := v.walk(c.Dir, c.Path, true)
		target = p.real
		if !p.exists {
			target = p.parent
		}
	}
	f := Finding{Code: "disk-full", Summary: fmt.Sprintf("could not %s %s: %s", verb(c), show(target), c.Errno.Error())}
	if c.Errno == unix.EDQUOT {
		f.Code = "quota-exceeded"
		f.fact("The disk quota of %s is used up", v.me())
		return f
	}
	target = strings.TrimSuffix(target, " (deleted)")
	m, _ := v.mountOf(target)
	var st unix.Statfs_t
	if target == "" || unix.Statfs(v.root+m.point, &st) != nil {
		return f
	}
	v.usage(&f, m, &st)
	return f
}

// usage says how full a file system is.
func (v *view) usage(f *Finding, m mount, st *unix.Statfs_t) {
	block := uint64(st.Frsize)
	where := fmt.Sprintf("The file system mounted at %s (%s)", show(m.point), m.kind)
	switch {
	case st.Files > 0 && st.Ffree == 0:
		f.Code = "no-inodes"
		f.fact("%s has no room for more files: all %d inodes are used, although %s are free", where, st.Files, size(st.Bavail*block))
		f.try("Find directories with very many small files and remove what is not needed")
	case st.Bavail == 0 && st.Bfree > 0:
		f.fact("%s has %s in total. The last %s are reserved for root", where, size(st.Blocks*block), size(st.Bfree*block))
	default:
		f.fact("%s has %s in total and %s free", where, size(st.Blocks*block), size(st.Bavail*block))
		if st.Bavail*block > 1<<20 {
			f.fact("The program wanted more than that, or has freed space again since")
		}
	}
	if m.point == "/dev/shm" && v.inContainer() {
		f.fact("Docker gives a container 64 MiB of /dev/shm unless told otherwise")
		f.try("docker run --shm-size=1g ...")
	}
}

// FullDisk looks for a full file system among those a process is writing to,
// for a program that reports one. Writing to files is too frequent to be
// watched, so the failed call itself has not been seen. words are names that
// the program mentioned.
func FullDisk(pid int, words []string) (Finding, bool) {
	v := newView(pid)
	if !v.alive {
		return Finding{}, false
	}
	var places []string
	eachFD(pid, func(fd, target string) bool {
		if strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "/dev/") && writable(pid, fd) {
			places = append(places, target)
		}
		return len(places) < 64
	})
	cwd := v.cwd()
	for _, w := range words {
		if p := v.walk(cwd, w, true); p.exists {
			places = append(places, p.real)
		} else if strings.Contains(w, "/") && p.missing != "" {
			places = append(places, p.parent)
		}
	}
	for _, place := range append(places, cwd) {
		m, ok := v.mountOf(strings.TrimSuffix(place, " (deleted)"))
		var st unix.Statfs_t
		if !ok || m.readOnly || unix.Statfs(v.root+m.point, &st) != nil || st.Blocks == 0 {
			continue
		}
		// Less than one more buffer fits.
		if full := st.Bavail*uint64(st.Frsize) < 128<<10; full || st.Files > 0 && st.Ffree == 0 {
			f := Finding{Code: "disk-full", Summary: fmt.Sprintf("could not write: the file system mounted at %s is full", show(m.point))}
			v.usage(&f, m, &st)
			return f, true
		}
	}
	return Finding{}, false
}

// memory explains ENOMEM.
func (v *view) memory(c *tracer.Call) Finding {
	f := Finding{Code: "out-of-memory", Summary: fmt.Sprintf("could not %s: not enough memory", verb(c))}
	if soft, _ := v.limit("Max address space"); soft != "" && soft != "unlimited" {
		f.fact("The process may use at most %s bytes of address space (ulimit -v)", soft)
	}
	if n, ok := readNumber("/proc/sys/vm/overcommit_memory"); ok && n == 2 {
		f.fact("vm.overcommit_memory = 2, so memory is refused before it is really used up")
	}
	if n := meminfo("MemAvailable"); n > 0 {
		f.fact("%s of memory and %s of swap are available on this machine", size(n), size(meminfo("SwapFree")))
	}
	return f
}

func meminfo(key string) uint64 {
	for line := range eachLine("/proc/meminfo") {
		if rest, ok := strings.CutPrefix(line, key+":"); ok {
			n, _ := strconv.ParseUint(strings.TrimSpace(strings.TrimSuffix(rest, "kB")), 10, 64)
			return n * 1024
		}
	}
	return 0
}

// fork explains why no process or thread could be created.
func (v *view) fork(c *tracer.Call) Finding {
	if c.Errno == unix.ENOMEM {
		f := v.memory(c)
		f.Summary = "could not create a process or thread: not enough memory"
		return f
	}
	f := Finding{Code: "cannot-fork", Summary: "could not create a process or thread: " + c.Errno.Error()}
	if c.Errno != unix.EAGAIN {
		if c.Errno == unix.EPERM && c.Flags&unix.CLONE_NEWUSER != 0 {
			return v.privilege(c)
		}
		return f
	}
	f.Code = "too-many-processes"
	for _, dir := range cgroupDirs(v.proc) {
		limit, ok1 := readNumber(dir + "/pids.max")
		current, ok2 := readNumber(dir + "/pids.current")
		if ok1 && ok2 && current >= limit {
			f.fact("Its control group %s may have %d processes and threads and has %d", show(strings.TrimPrefix(dir, cgroupRoot)), limit, current)
			return f
		}
	}
	soft, _ := v.limit("Max processes")
	n := 0
	v.eachPID(func(pid int) bool {
		var st unix.Stat_t
		if unix.Stat("/proc/"+strconv.Itoa(pid), &st) == nil && int(st.Uid) == v.uid {
			if tasks, err := os.ReadDir("/proc/" + strconv.Itoa(pid) + "/task"); err == nil {
				n += len(tasks)
			}
		}
		return true
	})
	f.fact("%s may have %s processes and threads (ulimit -u) and has about %d", v.me(), soft, n)
	return f
}

// watches explains the limits of inotify.
func (v *view) watches(c *tracer.Call) Finding {
	f := Finding{Code: "too-many-watches", Summary: "could not watch more files: the limit of inotify watches is reached"}
	key := "max_user_watches"
	if c.Op == tracer.OpWatchInit {
		f.Code = "too-many-watchers"
		f.Summary = "could not start watching files: the limit of inotify instances is reached"
		key = "max_user_instances"
		if soft, _ := v.limit("Max open files"); v.alive && soft != "" {
			open := 0
			eachFD(v.pid, func(_, _ string) bool { open++; return true })
			if n, err := strconv.Atoi(soft); err == nil && open >= n {
				return v.descriptors(c)
			}
		}
	}
	setting := "fs.inotify." + key
	limit, ok := readNumber("/proc/sys/fs/inotify/" + key)
	if !ok {
		return f
	}
	// A user namespace, such as that of a container, can have a lower limit.
	inner := strings.Replace(key, "max_user_", "max_inotify_", 1)
	if n, ok := readNumber("/proc/sys/user/" + inner); ok && n < limit {
		limit, setting = n, "user."+inner
	}
	f.fact("%s may have %d in all programs together: %s", v.me(), limit, setting)
	var top []holder
	uses := map[int]int{}
	v.eachPID(func(pid int) bool {
		eachFD(pid, func(fd, target string) bool {
			if target != "anon_inode:inotify" {
				return true
			}
			if uses[pid] == 0 {
				top = append(top, v.describe(pid))
			}
			uses[pid]++
			if c.Op == tracer.OpWatch {
				uses[pid] += countLines("/proc/"+strconv.Itoa(pid)+"/fdinfo/"+fd, "inotify ")
			}
			return true
		})
		return true
	})
	slices.SortFunc(top, func(a, b holder) int { return uses[b.pid] - uses[a.pid] })
	for _, h := range top[:min(len(top), 3)] {
		f.fact("%s has %d", h, uses[h.pid])
	}
	more := max(limit*2, 1024)
	if c.Op == tracer.OpWatch {
		more = max(limit*2, 524288)
	}
	f.try("sudo sysctl %s=%d", setting, more)
	return f
}

func countLines(file, prefix string) int {
	f, err := os.Open(file)
	if err != nil {
		return 0
	}
	defer f.Close()
	n := 0
	for sc := bufio.NewScanner(f); sc.Scan(); {
		if strings.HasPrefix(sc.Text(), prefix) {
			n++
		}
	}
	return n
}

func (v *view) memlock(c *tracer.Call) Finding {
	f := Finding{Code: "cannot-lock-memory", Summary: "could not lock memory: " + c.Errno.Error()}
	soft, hard := v.limit("Max locked memory")
	f.fact("The process may lock %s bytes, and could raise that to %s (ulimit -l counts in KiB)", soft, hard)
	return f
}

// lock explains why a file lock was not granted.
func (v *view) lock(c *tracer.Call) Finding {
	f := Finding{Code: "cannot-lock", Summary: fmt.Sprintf("could not lock %s: %s", show(c.File), c.Errno.Error())}
	if c.Errno != unix.EAGAIN && c.Errno != unix.EACCES {
		if c.Errno == unix.ENOLCK || c.Errno == unix.EOPNOTSUPP {
			if m, ok := v.mountOf(c.File); ok {
				f.fact("It is on a %s file system, which may not support locks", m.kind)
			}
		}
		return f
	}
	f.Code = "locked"
	f.Summary = fmt.Sprintf("could not lock %s: another process holds the lock", show(c.File))
	var st unix.Stat_t
	if unix.Stat(fmt.Sprintf("%s/fd/%d", v.proc, c.FD), &st) != nil && unix.Stat(v.root+c.File, &st) != nil {
		return f
	}
	// 1: FLOCK  ADVISORY  WRITE 1234 00:2a:5678 0 EOF
	file := fmt.Sprintf(":%d", st.Ino)
	var pids []int
	unknown := false
	for line := range eachLine("/proc/locks") {
		l := strings.Fields(line)
		if len(l) < 6 || l[1] == "->" || !strings.HasSuffix(l[5], file) {
			continue
		}
		if pid, _ := strconv.Atoi(l[4]); pid > 0 && pid != v.pid {
			if _, err := os.Stat("/proc/" + l[4]); err == nil {
				pids = append(pids, pid)
				continue
			}
		}
		unknown = true
	}
	slices.Sort(pids)
	for _, pid := range slices.Compact(pids) {
		f.fact("%s holds it", v.describe(pid))
	}
	if len(pids) == 0 && unknown {
		// The process that took the lock has gone, but passed the descriptor on,
		// or the lock belongs to the open file and not to a process.
		for _, h := range v.owners(func(pid int, fd, target string) bool { return pid != v.pid && target == c.File }) {
			f.fact("%s has the file open and may hold it", h)
		}
	}
	return f
}

// privilege explains calls that need a capability.
func (v *view) privilege(c *tracer.Call) Finding {
	f := Finding{Code: "needs-privilege", Summary: fmt.Sprintf("could not %s: %s", verb(c), c.Errno.Error())}
	what := map[tracer.Op]string{
		tracer.OpIdentity: "Changing the user, group or capabilities",
		tracer.OpMount:    "Mounting",
	}[c.Op]
	switch {
	case c.Op == tracer.OpPtrace:
		f.Code = "already-traced"
		f.Summary = "could not trace a process: " + c.Errno.Error()
		f.fact("howcome traces the command itself, and a process can have only one tracer. Debuggers, strace and leak checkers do not work under it")
		return f
	case c.Op == tracer.OpKill:
		f.Summary = "could not send a signal: the process belongs to another user"
	case what != "":
		f.fact("%s needs privileges that this process does not have. It runs as %s", what, v.me())
	default:
		f.fact("The process runs as %s", v.me())
	}
	if c.Op == tracer.OpNamespace || c.Op == tracer.OpFork {
		for _, key := range []string{"kernel/unprivileged_userns_clone", "kernel/apparmor_restrict_unprivileged_userns", "user/max_user_namespaces"} {
			n, ok := readNumber("/proc/sys/" + key)
			if ok && (n == 0) != strings.Contains(key, "restrict") {
				f.fact("Namespaces for ordinary users are restricted here: %s = %d", strings.ReplaceAll(key, "/", "."), n)
			}
		}
	}
	return f
}

// running returns the processes that run a program.
func (v *view) running(program *unix.Stat_t) []holder {
	var found []holder
	v.eachPID(func(pid int) bool {
		var st unix.Stat_t
		if unix.Stat("/proc/"+strconv.Itoa(pid)+"/exe", &st) == nil && st.Ino == program.Ino && st.Dev == program.Dev {
			found = append(found, v.describe(pid))
		}
		return len(found) < 3
	})
	return found
}

// writable reports whether a descriptor is open for writing.
func writable(pid int, fd string) bool {
	for line := range eachLine("/proc/" + strconv.Itoa(pid) + "/fdinfo/" + fd) {
		if value, ok := strings.CutPrefix(line, "flags:"); ok {
			flags, _ := strconv.ParseUint(strings.TrimSpace(value), 8, 32)
			return flags&unix.O_ACCMODE != unix.O_RDONLY
		}
	}
	return false
}
