//go:build linux && amd64

package tracer

import "golang.org/x/sys/unix"

const auditArch = unix.AUDIT_ARCH_X86_64

// archSyscalls are the older calls x86-64 kept and newer architectures
// never had.
var archSyscalls = []syscallDef{
	{nr: unix.SYS_OPEN, name: "open", op: OpOpen, path: 1, flags: 2},
	{nr: unix.SYS_CREAT, name: "creat", op: OpOpen, path: 1},
	{nr: unix.SYS_STAT, name: "stat", op: OpStat, path: 1},
	{nr: unix.SYS_LSTAT, name: "lstat", op: OpStat, path: 1},
	{nr: unix.SYS_ACCESS, name: "access", op: OpAccess, path: 1, flags: 2},
	{nr: unix.SYS_READLINK, name: "readlink", op: OpReadlink, path: 1},
	{nr: unix.SYS_MKDIR, name: "mkdir", op: OpMkdir, path: 1},
	{nr: unix.SYS_RMDIR, name: "rmdir", op: OpRmdir, path: 1},
	{nr: unix.SYS_UNLINK, name: "unlink", op: OpUnlink, path: 1},
	{nr: unix.SYS_RENAME, name: "rename", op: OpRename, path: 1, path2: 2},
	{nr: unix.SYS_LINK, name: "link", op: OpLink, path: 1, path2: 2},
	{nr: unix.SYS_SYMLINK, name: "symlink", op: OpSymlink, path: 2},
	{nr: unix.SYS_MKNOD, name: "mknod", op: OpMknod, path: 1},
	{nr: unix.SYS_CHMOD, name: "chmod", op: OpChmod, path: 1},
	{nr: unix.SYS_CHOWN, name: "chown", op: OpChown, path: 1},
	{nr: unix.SYS_LCHOWN, name: "lchown", op: OpChown, path: 1},
	{nr: unix.SYS_UTIME, name: "utime", op: OpTouch, path: 1},
	{nr: unix.SYS_UTIMES, name: "utimes", op: OpTouch, path: 1},
	{nr: unix.SYS_FUTIMESAT, name: "futimesat", op: OpTouch, dirfd: 1, path: 2},
	{nr: unix.SYS_FORK, name: "fork", op: OpFork},
	{nr: unix.SYS_VFORK, name: "vfork", op: OpFork},
	{nr: unix.SYS_INOTIFY_INIT, name: "inotify_init", op: OpWatchInit},
	{nr: unix.SYS_PIPE, name: "pipe", op: OpNewFD},
	{nr: unix.SYS_EPOLL_CREATE, name: "epoll_create", op: OpNewFD},
	{nr: unix.SYS_EVENTFD, name: "eventfd", op: OpNewFD},
}

// setFirstArg changes the first argument of the system call the thread is
// about to make.
func setFirstArg(tid int, v uint64) error {
	var regs unix.PtraceRegs
	if err := unix.PtraceGetRegs(tid, &regs); err != nil {
		return err
	}
	regs.Rdi = v
	return unix.PtraceSetRegs(tid, &regs)
}
