//go:build linux && (amd64 || arm64)

package tracer

import (
	"unsafe"

	"golang.org/x/sys/unix"
)

// Offsets in struct seccomp_data. Both supported architectures are little
// endian, so the low half of an argument comes first.
const (
	offNr   = 0
	offArch = 4
	offArgs = 16
)

// Writes from these sizes on are taken to be data and not messages. Buffered
// output comes in blocks of at least 4 KiB. Programs that pass data through
// standard output mostly use 8 KiB or more, while a report printed at once may
// be longer than 4. What goes to standard error is nearly always a message.
const (
	bulkToFile   = 4 << 10
	bulkToOutput = 8 << 10
	bulkToError  = 32 << 10
)

// The few instructions the filter is made of.
const (
	load = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
	jeq  = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
	jge  = unix.BPF_JMP | unix.BPF_JGE | unix.BPF_K
	jset = unix.BPF_JMP | unix.BPF_JSET | unix.BPF_K
	ret  = unix.BPF_RET | unix.BPF_K
)

var (
	trace = stmt(ret, unix.SECCOMP_RET_TRACE)
	allow = stmt(ret, unix.SECCOMP_RET_ALLOW)
)

func stmt(code uint16, k uint32) unix.SockFilter { return unix.SockFilter{Code: code, K: k} }

// jump skips yes or no instructions, depending on the test.
func jump(code uint16, k uint32, yes, no uint8) unix.SockFilter {
	return unix.SockFilter{Code: code, Jt: yes, Jf: no, K: k}
}

// arg returns the offset of the low half of an argument, counting from 1.
func arg(n uint8) uint32 { return offArgs + 8*(uint32(n)-1) }

// buildFilter returns a seccomp program that stops the program for the calls
// in the table and lets everything else run.
//
// terminal says that the command writes to a terminal. Some runtimes, Node
// among them, then reopen the terminal and write to a new descriptor instead
// of 1 or 2, so short writes to any descriptor have to be looked at.
func buildFilter(terminal bool) []unix.SockFilter {
	prog := []unix.SockFilter{
		stmt(load, offArch),
		jump(jeq, auditArch, 1, 0),
		allow, // a 32-bit program: its call numbers mean something else
		stmt(load, offNr),
	}
	for _, d := range syscalls {
		if d == nil {
			continue
		}
		var body []unix.SockFilter
		switch d.cond {
		case ifStream:
			body = streamCheck(d, terminal)
		case ifSocketError:
			body = []unix.SockFilter{
				stmt(load, arg(2)),
				jump(jeq, unix.SOL_SOCKET, 0, 3),
				stmt(load, arg(3)),
				jump(jeq, unix.SO_ERROR, 0, 1),
				trace,
				allow,
			}
		case ifLock:
			body = []unix.SockFilter{
				stmt(load, arg(d.flags)),
				jump(jeq, unix.F_SETLK, 4, 0),
				jump(jeq, unix.F_SETLKW, 3, 0),
				jump(jeq, unix.F_OFD_SETLK, 2, 0),
				jump(jeq, unix.F_OFD_SETLKW, 1, 0),
				allow,
				trace,
			}
		case ifNamed:
			body = []unix.SockFilter{
				stmt(load, arg(d.flags)),
				jump(jset, unix.AT_EMPTY_PATH, 0, 1),
				allow,
				trace,
			}
		case ifExec:
			body = []unix.SockFilter{
				stmt(load, arg(d.flags)),
				jump(jset, unix.PROT_EXEC, 0, 1),
				trace,
				allow,
			}
		default:
			body = []unix.SockFilter{trace}
		}
		prog = append(prog, jump(jeq, d.nr, 0, uint8(len(body))))
		prog = append(prog, body...)
	}
	return append(prog, allow)
}

// streamCheck selects the writes that may carry a message.
func streamCheck(d *syscallDef, terminal bool) []unix.SockFilter {
	// The third argument is a size for write, but a count of buffers for
	// writev, where the total cannot be known here.
	limited := func(size uint32) []unix.SockFilter {
		if d.op != opWrite {
			return []unix.SockFilter{trace}
		}
		return []unix.SockFilter{stmt(load, arg(3)), jump(jge, size, 1, 0), trace, allow}
	}
	other := []unix.SockFilter{allow}
	if terminal {
		other = limited(bulkToFile)
	}
	body := []unix.SockFilter{stmt(load, arg(d.fd))}
	for _, s := range []struct{ fd, bulk uint32 }{{1, bulkToOutput}, {2, bulkToError}} {
		// Every check ends the filter, so the next comparison still finds the
		// descriptor and not a size.
		check := limited(s.bulk)
		body = append(body, jump(jeq, s.fd, 0, uint8(len(check))))
		body = append(body, check...)
	}
	return append(body, other...)
}

// installFilter applies the filter to the calling thread. The kernel accepts
// it from an unprivileged process only if that process gives up gaining
// privileges, so that is done only when needed: as root, programs that switch
// users keep working.
func installFilter(filter []unix.SockFilter) error {
	// Without this flag older kernels also slow the program down by turning on
	// a CPU mitigation meant for sandboxes.
	const flags = unix.SECCOMP_FILTER_FLAG_SPEC_ALLOW
	prog := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	set := func() error {
		_, _, errno := unix.RawSyscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, flags, uintptr(unsafe.Pointer(&prog)))
		if errno != 0 {
			return errno
		}
		return nil
	}
	err := set()
	if err == unix.EACCES {
		if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
			return err
		}
		err = set()
	}
	return err
}
