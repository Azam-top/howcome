//go:build linux && (amd64 || arm64)

package explain

import (
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

// Signal explains a signal that is about to end a process, which is stopped.
func Signal(pid int, s *tracer.Signal) Finding {
	v := newView(pid)
	name := unix.SignalName(s.Number)
	f := Finding{Code: "killed-by-signal", Summary: fmt.Sprintf("was ended by the signal %s", name)}
	if s.Sender != 0 && s.Sender != pid {
		f.fact("%s sent it", v.describe(s.Sender))
		return f
	}
	if s.Sender != 0 {
		switch s.Number {
		case unix.SIGSEGV, unix.SIGBUS, unix.SIGILL, unix.SIGFPE, unix.SIGSYS:
			f.fact("It sent the signal to itself. Language runtimes do that after they have noticed a crash and reported it")
			return f
		}
	}
	switch s.Number {
	case unix.SIGSEGV:
		f.Code = "invalid-memory-access"
		f.Summary = "crashed: it used memory that does not belong to it (SIGSEGV)"
		switch {
		case v.nearStack(s.Addr):
			f.Code = "stack-overflow"
			f.Summary = "crashed: it used up its stack (SIGSEGV)"
			soft, _ := v.limit("Max stack size")
			f.fact("The address is just below the stack, which may grow to %s bytes. Endless recursion is the usual cause", soft)
		case s.Addr < 4096:
			f.fact("It used a null pointer: the address was %#x", s.Addr)
		default:
			f.fact("The address was %#x", s.Addr)
		}
	case unix.SIGBUS:
		v.bus(&f, s)
	case unix.SIGSYS:
		f.Code = "blocked-by-seccomp"
		f.Summary = "was killed for making a forbidden system call (SIGSYS)"
		if s.Call != "" {
			f.fact("The system call was %s", s.Call)
		}
		f.fact("A seccomp filter forbids it. Containers, browsers and service managers install such filters")
	case unix.SIGFPE:
		f.Code = "arithmetic-error"
		f.Summary = "crashed: it divided an integer by zero or overflowed (SIGFPE)"
	case unix.SIGILL:
		f.Code = "illegal-instruction"
		f.Summary = "crashed: the processor does not know an instruction in it (SIGILL)"
		f.fact("Either it was built for a newer processor than this one, or it stopped itself this way on an internal error")
	case unix.SIGABRT:
		f.Code = "aborted"
		f.Summary = "stopped itself with abort() (SIGABRT)"
		f.fact("Programs do this when an internal check fails. The reason is usually in what it printed")
	case unix.SIGPIPE:
		f.Code = "broken-pipe"
		f.Summary = "was ended because nobody reads its output any more (SIGPIPE)"
	case unix.SIGXFSZ:
		f.Code = "file-size-limit"
		soft, _ := v.limit("Max file size")
		f.Summary = "was ended for writing a file that is too large (SIGXFSZ)"
		f.fact("It may write files of at most %s bytes (ulimit -f)", soft)
	case unix.SIGXCPU:
		f.Code = "cpu-time-limit"
		soft, _ := v.limit("Max cpu time")
		f.Summary = "was ended for using too much processor time (SIGXCPU)"
		f.fact("It may use %s seconds (ulimit -t)", soft)
	}
	return f
}

// nearStack reports whether an address is in the gap below the main stack.
func (v *view) nearStack(addr uint64) bool {
	for m := range v.mappings() {
		if m.name == "[stack]" {
			return addr < m.from && m.from-addr <= 1<<20
		}
	}
	return false
}

type mapping struct {
	from, to, offset uint64
	name             string
}

func (v *view) mappings() func(func(mapping) bool) {
	return func(yield func(mapping) bool) {
		if !v.alive {
			return
		}
		// from-to mode offset device inode name
		for line := range eachLine(v.proc + "/maps") {
			f := strings.Fields(line)
			if len(f) < 5 {
				continue
			}
			var m mapping
			from, to, _ := strings.Cut(f[0], "-")
			m.from, _ = strconv.ParseUint(from, 16, 64)
			m.to, _ = strconv.ParseUint(to, 16, 64)
			m.offset, _ = strconv.ParseUint(f[2], 16, 64)
			if len(f) > 5 {
				m.name = strings.Join(f[5:], " ")
			}
			if !yield(m) {
				return
			}
		}
	}
}

// bus explains SIGBUS, which nearly always means that a mapped file had no
// data for the address.
func (v *view) bus(f *Finding, s *tracer.Signal) {
	f.Code = "bus-error"
	f.Summary = "crashed: the memory it used has nothing behind it (SIGBUS)"
	for m := range v.mappings() {
		if s.Addr < m.from || s.Addr >= m.to || !strings.HasPrefix(m.name, "/") {
			continue
		}
		name := strings.TrimSuffix(m.name, " (deleted)")
		f.fact("The address belongs to the mapped file %s", show(name))
		at := s.Addr - m.from + m.offset
		var st unix.Stat_t
		link := fmt.Sprintf("%s/map_files/%x-%x", v.proc, m.from, m.to)
		if unix.Stat(link, &st) != nil && unix.Stat(v.root+name, &st) != nil {
			st.Size = -1
		}
		if st.Size >= 0 && at >= uint64(st.Size) {
			f.Code = "file-truncated"
			f.fact("The file is %d bytes long, and byte %d was needed. It was shortened while in use", st.Size, at)
			return
		}
		mt, _ := v.mountOf(name)
		var fs unix.Statfs_t
		if unix.Statfs(v.root+mt.point, &fs) == nil && fs.Bavail == 0 {
			f.Code = "disk-full"
			if mt.point == "/dev/shm" {
				f.Code = "shared-memory-full"
			}
			f.fact("The file system mounted at %s is full (%s)", show(mt.point), size(fs.Blocks*uint64(fs.Frsize)))
			if mt.point == "/dev/shm" && v.inContainer() {
				f.fact("Docker gives a container 64 MiB of /dev/shm unless told otherwise")
				f.try("docker run --shm-size=1g ...")
			}
		}
		return
	}
}

const cgroupRoot = "/sys/fs/cgroup"

// cgroupDirs returns the directories of the control group a process is in
// and of the groups around it, innermost first. Only cgroup v2 is supported.
func cgroupDirs(proc string) []string {
	for line := range eachLine(proc + "/cgroup") {
		name, ok := strings.CutPrefix(line, "0::")
		if !ok {
			continue
		}
		var dirs []string
		for name = path.Clean("/" + name); ; name = path.Dir(name) {
			dirs = append(dirs, path.Join(cgroupRoot, name))
			if name == "/" {
				return dirs
			}
		}
	}
	return nil
}

// OOM recognises processes ended by the out-of-memory killer, by comparing
// the kernel's counters before and after.
type OOM struct {
	dirs   []string
	before []uint64
	system uint64
}

// WatchOOM notes the counters for the control group of a process.
func WatchOOM(pid int) *OOM {
	o := &OOM{dirs: cgroupDirs("/proc/" + strconv.Itoa(pid)), system: field("/proc/vmstat", "oom_kill")}
	for _, d := range o.dirs {
		o.before = append(o.before, field(d+"/memory.events", "oom_kill"))
	}
	return o
}

func field(file, key string) uint64 {
	for line := range eachLine(file) {
		if rest, ok := strings.CutPrefix(line, key+" "); ok {
			n, _ := strconv.ParseUint(strings.TrimSpace(rest), 10, 64)
			return n
		}
	}
	return 0
}

// Killed explains a process that ended by SIGKILL. killer is the traced
// process that sent it, if any. sure is false if the cause is only inferred.
func (o *OOM) Killed(killer *tracer.Process, maxRSS int64) (f Finding, sure bool) {
	f = Finding{Code: "killed", Summary: "was killed (SIGKILL)"}
	if killer != nil {
		f.fact("%s (PID %d), which is part of the same command, killed it", show(killer.Name), killer.PID)
		return f, true
	}
	used := size(uint64(maxRSS))
	for i, d := range o.dirs {
		if field(d+"/memory.events", "oom_kill") <= o.before[i] {
			continue
		}
		f = Finding{Code: "out-of-memory", Summary: "was killed because memory ran out (SIGKILL from the out-of-memory killer)"}
		f.fact("It had used up to %s", used)
		for _, dir := range o.dirs[i:] {
			if limit, ok := readNumber(dir + "/memory.max"); ok && field(dir+"/memory.events", "oom") > 0 {
				where := strings.TrimPrefix(dir, cgroupRoot)
				if where == "" {
					f.fact("The memory limit of this container is %s", size(limit))
				} else {
					f.fact("Its control group %s is limited to %s", show(where), size(limit))
				}
				return f, true
			}
		}
		f.fact("The machine as a whole has %s of memory", size(meminfo("MemTotal")))
		return f, true
	}
	if field("/proc/vmstat", "oom_kill") > o.system {
		f = Finding{Code: "out-of-memory", Summary: "was killed (SIGKILL), probably because memory ran out"}
		f.fact("The kernel killed a process for lack of memory while this command ran")
		f.fact("It had used up to %s", used)
		return f, false
	}
	f.fact("No process of this command sent the signal, and the kernel did not run out of memory")
	f.fact("It came from outside: a person, a service manager, a container runtime or a job time limit")
	return f, true
}

// GainsPrivileges reports whether a process runs a program that is meant to
// run as another user but cannot, because of the flag no_new_privs.
func GainsPrivileges(pid int) (Finding, bool) {
	proc := "/proc/" + strconv.Itoa(pid)
	var st unix.Stat_t
	if unix.Stat(proc+"/exe", &st) != nil || st.Mode&unix.S_ISUID == 0 {
		return Finding{}, false
	}
	v := newView(pid)
	status, _ := os.ReadFile(proc + "/status")
	if !strings.Contains(string(status), "NoNewPrivs:\t1") || v.uid == int(st.Uid) {
		return Finding{}, false
	}
	f := Finding{Code: "privileges-blocked", Summary: fmt.Sprintf("needs to run as %s and cannot do so under howcome", ownerName(int(st.Uid)))}
	f.fact("Linux lets an ordinary user trace a command this way only if the command gives up gaining privileges")
	f.fact("This may be the only reason it failed. Run it without howcome to find out")
	f.try("Put howcome behind it instead, as in: sudo howcome command")
	return f, true
}
