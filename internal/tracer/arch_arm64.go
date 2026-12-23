//go:build linux && arm64

package tracer

import "golang.org/x/sys/unix"

const auditArch = unix.AUDIT_ARCH_AARCH64

var archSyscalls []syscallDef

// setFirstArg changes the first argument of the system call the thread is
// about to make.
func setFirstArg(tid int, v uint64) error {
	var regs unix.PtraceRegsArm64
	if err := unix.PtraceGetRegsArm64(tid, &regs); err != nil {
		return err
	}
	regs.Regs[0] = v
	return unix.PtraceSetRegsArm64(tid, &regs)
}
