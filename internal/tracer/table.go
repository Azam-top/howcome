//go:build linux && (amd64 || arm64)

package tracer

import "golang.org/x/sys/unix"

// Op says what a system call was meant to do. Several calls share one Op:
// open, openat and openat2 are all OpOpen.
type Op uint8

const (
	OpOther Op = iota
	OpOpen
	OpStat // look at a file without opening it
	OpAccess
	OpReadlink
	OpExec
	OpMkdir
	OpRmdir
	OpUnlink
	OpRename
	OpLink
	OpSymlink
	OpMknod
	OpChmod
	OpChown
	OpTouch // set timestamps or extended attributes
	OpTruncate
	OpAllocate
	OpChdir
	OpMount
	OpWatchInit
	OpWatch // add an inotify watch
	OpSocket
	OpBind
	OpConnect
	OpNewFD // accept, pipe, epoll and the like: calls that need a free descriptor
	OpLock
	OpMap
	OpMemlock
	OpFork
	OpIdentity // change user, group or capabilities
	OpNamespace
	OpPtrace
	OpKill
	OpWrite // to standard output, standard error or the terminal

	// The rest never appear in a Call.
	opSocketError
	opWrite
	opWritev
	opExit
)

// cond is an extra test the seccomp filter makes on the arguments, so that
// uninteresting uses of a frequent call do not stop the program.
type cond uint8

const (
	always        cond = iota
	ifStream           // the descriptor is standard output or error, or might be a terminal
	ifSocketError      // getsockopt(fd, SOL_SOCKET, SO_ERROR)
	ifLock             // fcntl with a locking command
	ifNamed            // the call names a file instead of using AT_EMPTY_PATH
	ifExec             // mmap of memory that will be executed
)

// syscallDef describes one watched system call. The argument positions count
// from 1; 0 means the call has no such argument.
type syscallDef struct {
	nr            uint32
	name          string
	op            Op
	dirfd, path   uint8
	dirfd2, path2 uint8
	flags         uint8
	fd            uint8
	cond          cond
}

// commonSyscalls exist on every supported architecture. Only calls that can
// fail in ways worth explaining are listed; the kernel runs all others at
// full speed.
var commonSyscalls = []syscallDef{
	{nr: unix.SYS_OPENAT, name: "openat", op: OpOpen, dirfd: 1, path: 2, flags: 3},
	{nr: unix.SYS_OPENAT2, name: "openat2", op: OpOpen, dirfd: 1, path: 2, flags: 3},
	{nr: unix.SYS_NEWFSTATAT, name: "newfstatat", op: OpStat, dirfd: 1, path: 2, flags: 4, cond: ifNamed},
	{nr: unix.SYS_STATX, name: "statx", op: OpStat, dirfd: 1, path: 2, flags: 3, cond: ifNamed},
	{nr: unix.SYS_STATFS, name: "statfs", op: OpStat, path: 1},
	{nr: unix.SYS_FACCESSAT, name: "faccessat", op: OpAccess, dirfd: 1, path: 2, flags: 3},
	{nr: unix.SYS_FACCESSAT2, name: "faccessat2", op: OpAccess, dirfd: 1, path: 2, flags: 3},
	{nr: unix.SYS_READLINKAT, name: "readlinkat", op: OpReadlink, dirfd: 1, path: 2},
	{nr: unix.SYS_EXECVE, name: "execve", op: OpExec, path: 1},
	{nr: unix.SYS_EXECVEAT, name: "execveat", op: OpExec, dirfd: 1, path: 2},
	{nr: unix.SYS_MKDIRAT, name: "mkdirat", op: OpMkdir, dirfd: 1, path: 2},
	{nr: unix.SYS_UNLINKAT, name: "unlinkat", op: OpUnlink, dirfd: 1, path: 2, flags: 3},
	{nr: unix.SYS_RENAMEAT, name: "renameat", op: OpRename, dirfd: 1, path: 2, dirfd2: 3, path2: 4},
	{nr: unix.SYS_RENAMEAT2, name: "renameat2", op: OpRename, dirfd: 1, path: 2, dirfd2: 3, path2: 4},
	{nr: unix.SYS_LINKAT, name: "linkat", op: OpLink, dirfd: 1, path: 2, dirfd2: 3, path2: 4},
	{nr: unix.SYS_SYMLINKAT, name: "symlinkat", op: OpSymlink, dirfd: 2, path: 3},
	{nr: unix.SYS_MKNODAT, name: "mknodat", op: OpMknod, dirfd: 1, path: 2},
	{nr: unix.SYS_FCHMODAT, name: "fchmodat", op: OpChmod, dirfd: 1, path: 2},
	{nr: unix.SYS_FCHMODAT2, name: "fchmodat2", op: OpChmod, dirfd: 1, path: 2},
	{nr: unix.SYS_FCHMOD, name: "fchmod", op: OpChmod, fd: 1},
	{nr: unix.SYS_FCHOWNAT, name: "fchownat", op: OpChown, dirfd: 1, path: 2},
	{nr: unix.SYS_FCHOWN, name: "fchown", op: OpChown, fd: 1},
	{nr: unix.SYS_UTIMENSAT, name: "utimensat", op: OpTouch, dirfd: 1, path: 2},
	{nr: unix.SYS_SETXATTR, name: "setxattr", op: OpTouch, path: 1},
	{nr: unix.SYS_LSETXATTR, name: "lsetxattr", op: OpTouch, path: 1},
	{nr: unix.SYS_TRUNCATE, name: "truncate", op: OpTruncate, path: 1},
	{nr: unix.SYS_FTRUNCATE, name: "ftruncate", op: OpTruncate, fd: 1},
	{nr: unix.SYS_FALLOCATE, name: "fallocate", op: OpAllocate, fd: 1},
	{nr: unix.SYS_CHDIR, name: "chdir", op: OpChdir, path: 1},
	{nr: unix.SYS_FCHDIR, name: "fchdir", op: OpChdir, fd: 1},
	{nr: unix.SYS_CHROOT, name: "chroot", op: OpNamespace, path: 1},
	{nr: unix.SYS_MOUNT, name: "mount", op: OpMount, path: 2, flags: 4},
	{nr: unix.SYS_UMOUNT2, name: "umount2", op: OpMount, path: 1},
	{nr: unix.SYS_PIVOT_ROOT, name: "pivot_root", op: OpNamespace, path: 1},
	{nr: unix.SYS_UNSHARE, name: "unshare", op: OpNamespace, flags: 1},
	{nr: unix.SYS_SETNS, name: "setns", op: OpNamespace, flags: 2},

	{nr: unix.SYS_INOTIFY_INIT1, name: "inotify_init1", op: OpWatchInit},
	{nr: unix.SYS_INOTIFY_ADD_WATCH, name: "inotify_add_watch", op: OpWatch, path: 2},

	{nr: unix.SYS_SOCKET, name: "socket", op: OpSocket},
	{nr: unix.SYS_BIND, name: "bind", op: OpBind, fd: 1},
	{nr: unix.SYS_LISTEN, name: "listen", op: OpBind, fd: 1},
	{nr: unix.SYS_CONNECT, name: "connect", op: OpConnect, fd: 1},
	{nr: unix.SYS_ACCEPT, name: "accept", op: OpNewFD},
	{nr: unix.SYS_ACCEPT4, name: "accept4", op: OpNewFD},
	{nr: unix.SYS_GETSOCKOPT, name: "getsockopt", op: opSocketError, fd: 1, cond: ifSocketError},
	{nr: unix.SYS_PIPE2, name: "pipe2", op: OpNewFD},
	{nr: unix.SYS_EPOLL_CREATE1, name: "epoll_create1", op: OpNewFD},
	{nr: unix.SYS_EVENTFD2, name: "eventfd2", op: OpNewFD},

	{nr: unix.SYS_FLOCK, name: "flock", op: OpLock, fd: 1, flags: 2},
	{nr: unix.SYS_FCNTL, name: "fcntl", op: OpLock, fd: 1, flags: 2, cond: ifLock},

	{nr: unix.SYS_MMAP, name: "mmap", op: OpMap, flags: 3, fd: 5, cond: ifExec},
	{nr: unix.SYS_MLOCK, name: "mlock", op: OpMemlock},
	{nr: unix.SYS_MLOCK2, name: "mlock2", op: OpMemlock},
	{nr: unix.SYS_MLOCKALL, name: "mlockall", op: OpMemlock},

	{nr: unix.SYS_CLONE, name: "clone", op: OpFork, flags: 1},
	{nr: unix.SYS_CLONE3, name: "clone3", op: OpFork},

	{nr: unix.SYS_SETUID, name: "setuid", op: OpIdentity},
	{nr: unix.SYS_SETGID, name: "setgid", op: OpIdentity},
	{nr: unix.SYS_SETREUID, name: "setreuid", op: OpIdentity},
	{nr: unix.SYS_SETREGID, name: "setregid", op: OpIdentity},
	{nr: unix.SYS_SETRESUID, name: "setresuid", op: OpIdentity},
	{nr: unix.SYS_SETRESGID, name: "setresgid", op: OpIdentity},
	{nr: unix.SYS_SETGROUPS, name: "setgroups", op: OpIdentity},
	{nr: unix.SYS_CAPSET, name: "capset", op: OpIdentity},

	{nr: unix.SYS_PTRACE, name: "ptrace", op: OpPtrace},
	{nr: unix.SYS_PERF_EVENT_OPEN, name: "perf_event_open", op: OpOther},
	{nr: unix.SYS_BPF, name: "bpf", op: OpOther},
	{nr: unix.SYS_IO_URING_SETUP, name: "io_uring_setup", op: OpOther},
	{nr: unix.SYS_PRLIMIT64, name: "prlimit64", op: OpOther},
	{nr: unix.SYS_SETPRIORITY, name: "setpriority", op: OpOther},
	{nr: unix.SYS_SCHED_SETSCHEDULER, name: "sched_setscheduler", op: OpOther},
	{nr: unix.SYS_CLOCK_SETTIME, name: "clock_settime", op: OpOther},
	{nr: unix.SYS_SETHOSTNAME, name: "sethostname", op: OpOther},
	{nr: unix.SYS_KILL, name: "kill", op: OpKill, flags: 2},

	{nr: unix.SYS_WRITE, name: "write", op: opWrite, fd: 1, cond: ifStream},
	{nr: unix.SYS_WRITEV, name: "writev", op: opWritev, fd: 1, cond: ifStream},
	{nr: unix.SYS_EXIT_GROUP, name: "exit_group", op: opExit},
}

// syscalls is indexed by system call number.
var syscalls = func() []*syscallDef {
	var t []*syscallDef
	for _, list := range [][]syscallDef{commonSyscalls, archSyscalls} {
		for i := range list {
			d := &list[i]
			for uint32(len(t)) <= d.nr {
				t = append(t, nil)
			}
			t[d.nr] = d
		}
	}
	return t
}()

func lookup(nr uint64) *syscallDef {
	if nr >= uint64(len(syscalls)) {
		return nil
	}
	return syscalls[nr]
}
