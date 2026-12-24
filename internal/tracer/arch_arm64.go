//go:build linux && arm64

package tracer

import "golang.org/x/sys/unix"

const auditArch = unix.AUDIT_ARCH_AARCH64

var archSyscalls []syscallDef

// setFirstArg changes the first argument of the system call the thread is
// about to make.
func setFirstArg(tid int, v uint64) error {
	// PtraceGetRegsArm64 would use a request that arm64 kernels do not have.
	var regs unix.PtraceRegsArm64
	if err := unix.PtraceGetRegSetArm64(tid, unix.NT_PRSTATUS, &regs); err != nil {
		return err
	}
	regs.Regs[0] = v
	return unix.PtraceSetRegSetArm64(tid, unix.NT_PRSTATUS, &regs)
}
