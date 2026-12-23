//go:build linux && (amd64 || arm64)

package tracer

import (
	"encoding/binary"
	"unsafe"

	"golang.org/x/sys/unix"
)

// ptrace makes a ptrace request. All requests must come from the thread that
// attached to the process.
func ptrace(request, tid int, addr uintptr, data unsafe.Pointer) (int, error) {
	r, _, errno := unix.RawSyscall6(unix.SYS_PTRACE, uintptr(request), uintptr(tid), addr, uintptr(data), 0, 0)
	if errno != 0 {
		return 0, errno
	}
	return int(r), nil
}

// seizeOptions make the kernel attach us to every new process and thread and
// report each stop unambiguously. PTRACE_O_EXITKILL ends the command if the
// tracer dies: its filtered system calls could only fail from then on.
const seizeOptions = unix.PTRACE_O_TRACESYSGOOD |
	unix.PTRACE_O_TRACEFORK |
	unix.PTRACE_O_TRACEVFORK |
	unix.PTRACE_O_TRACECLONE |
	unix.PTRACE_O_TRACEEXEC |
	unix.PTRACE_O_TRACESECCOMP |
	unix.PTRACE_O_EXITKILL

func seize(pid int) error {
	_, _, errno := unix.RawSyscall6(unix.SYS_PTRACE, unix.PTRACE_SEIZE, uintptr(pid), 0, seizeOptions, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

// resume lets a stopped thread run, delivering sig unless it is 0. A thread
// can be killed at any moment, so failure here is normal and the wait that
// follows will tell.
func resume(tid int, sig unix.Signal, toExit bool) {
	request := uintptr(unix.PTRACE_CONT)
	if toExit {
		request = unix.PTRACE_SYSCALL
	}
	_, _, _ = unix.RawSyscall6(unix.SYS_PTRACE, request, uintptr(tid), 0, uintptr(sig), 0, 0)
}

// listen leaves a thread stopped by job control stopped, and lets it be
// continued by SIGCONT as usual.
func listen(tid int) {
	_, _ = ptrace(unix.PTRACE_LISTEN, tid, 0, nil)
}

func eventMessage(tid int) int {
	msg, _ := unix.PtraceGetEventMsg(tid)
	return int(msg)
}

// syscallInfo is struct ptrace_syscall_info.
type syscallInfo struct {
	op    uint8
	_     uint8
	_     uint16
	arch  uint32
	_     uint64 // instruction pointer
	_     uint64 // stack pointer
	union [8]uint64
}

func getSyscallInfo(tid int) (*syscallInfo, error) {
	var info syscallInfo
	_, err := ptrace(unix.PTRACE_GET_SYSCALL_INFO, tid, unsafe.Sizeof(info), unsafe.Pointer(&info))
	return &info, err
}

// call returns the number and arguments. The layout is the same at entry and
// at a seccomp stop.
func (i *syscallInfo) call() (nr uint64, args [6]uint64) {
	copy(args[:], i.union[1:])
	return i.union[0], args
}

func (i *syscallInfo) result() (value int64, failed bool) {
	return int64(i.union[0]), uint8(i.union[1]) != 0
}

// Signal describes a signal that is about to end a process.
type Signal struct {
	Number unix.Signal
	Code   int32
	Sender int    // process that sent it, 0 if the kernel did
	Addr   uint64 // memory address, for SIGSEGV and SIGBUS
	Call   string // system call that was refused, for SIGSYS
}

func getSignal(tid int, sig unix.Signal) *Signal {
	s := &Signal{Number: sig}
	var raw [128]byte
	if _, err := ptrace(unix.PTRACE_GETSIGINFO, tid, 0, unsafe.Pointer(&raw)); err != nil {
		return s
	}
	s.Code = int32(binary.LittleEndian.Uint32(raw[8:]))
	const fromProcess = 0 // codes above 0 come from the kernel
	switch {
	case s.Code <= fromProcess:
		s.Sender = int(int32(binary.LittleEndian.Uint32(raw[16:])))
	case sig == unix.SIGSEGV || sig == unix.SIGBUS:
		s.Addr = binary.LittleEndian.Uint64(raw[16:])
	case sig == unix.SIGSYS:
		nr := binary.LittleEndian.Uint32(raw[24:])
		s.Call = SyscallName(uint64(nr))
	}
	return s
}
