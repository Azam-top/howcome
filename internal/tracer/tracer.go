//go:build linux && (amd64 || arm64)

// Package tracer runs a command under ptrace and reports what goes wrong in
// it: failed system calls, printed text, fatal signals. It does not interpret
// any of this.
package tracer

import (
	"bufio"
	"encoding/binary"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Observer receives events in the order they happen, one at a time. During
// every call except Ended the process is stopped, so that its state in /proc
// can be inspected.
type Observer interface {
	// Started reports a new process. Its Parent may be nil if the parent was
	// gone before it could be identified.
	Started(p *Process)
	// Execed reports that a process now runs another program.
	Execed(p *Process)
	// Failed reports a system call that returned an error.
	Failed(p *Process, c *Call)
	// Printed reports text written to standard output, standard error or the
	// terminal. The text is the program's, long output is cut, and a line may
	// arrive in pieces.
	Printed(p *Process, fd int, text []byte)
	// Exiting reports that a process is about to exit by itself.
	Exiting(p *Process, status int)
	// Dying reports a signal that is about to end a process. SIGKILL is never
	// reported here because the kernel gives no notice of it.
	Dying(p *Process, s *Signal)
	// Ended reports that a process is gone.
	Ended(p *Process, s Status)
}

// Process is a traced process.
type Process struct {
	PID    int
	Parent *Process
	Name   string   // base name of the program it runs
	Path   string   // path the program was started by
	Execed bool     // it has started a program of its own, not only forked
	Killer *Process // traced process that sent it SIGKILL

	// Non-blocking connects report their result later, through another call,
	// and a failing listen does not say which address it was about.
	connecting map[int]*Addr
	bound      map[int]*Addr
}

// Status is how a process ended.
type Status struct {
	Code   int         // exit status, if Signal is 0
	Signal unix.Signal // signal that killed it, or 0
	MaxRSS int64       // largest amount of memory it had resident, in bytes
}

// Failed reports whether the process ended unsuccessfully.
func (s Status) Failed() bool { return s.Code != 0 || s.Signal != 0 }

// Call is a system call that failed.
type Call struct {
	Name  string
	Op    Op
	Errno unix.Errno
	TID   int
	Time  time.Time

	// Paths are as the program gave them. If one is relative, the matching
	// Dir is the directory it started from.
	Path, Dir   string
	Path2, Dir2 string

	Flags uint64 // the argument that modifies the call, such as open flags
	FD    int    // descriptor the call worked on, or -1
	File  string // what that descriptor referred to
	Addr  *Addr  // address of a bind, listen or connect
}

type thread struct {
	tid  int
	proc *Process
	call *inflight // system call whose result is awaited
}

type inflight struct {
	def  *syscallDef
	args [6]uint64
	path string // for exec: read early, as success replaces the memory
}

type tracer struct {
	Config
	obs       Observer // nil once the command has ended
	root      *Process
	threads   map[int]*thread
	processes map[int]*Process
	filtered  bool // the launcher has installed the filter; what follows is the command's doing
	stopped   bool // the command is stopped by job control
}

// loop handles stops until no traced process is left.
func (t *tracer) loop() {
	for {
		var ws unix.WaitStatus
		var usage unix.Rusage
		tid, err := unix.Wait4(-1, &ws, unix.WALL, &usage)
		switch {
		case err == unix.EINTR:
		case err != nil:
			return
		case ws.Stopped():
			t.stop(tid, ws)
		default:
			t.gone(tid, ws, &usage)
		}
	}
}

func (t *tracer) stop(tid int, ws unix.WaitStatus) {
	th := t.threads[tid]
	if th == nil {
		th = t.discover(tid)
	}
	sig, event := ws.StopSignal(), int(uint32(ws)>>16)
	var deliver unix.Signal
	switch event {
	case unix.PTRACE_EVENT_SECCOMP:
		t.enter(th)
	case unix.PTRACE_EVENT_FORK, unix.PTRACE_EVENT_VFORK, unix.PTRACE_EVENT_CLONE:
		th.call = nil
		t.created(th.proc, eventMessage(tid))
	case unix.PTRACE_EVENT_EXEC:
		th = t.execed(th, eventMessage(tid))
	case unix.PTRACE_EVENT_STOP:
		if isStopSignal(sig) {
			listen(tid)
			t.jobControl(th, true)
			return
		}
		t.jobControl(th, false)
	default:
		if sig == unix.SIGTRAP|0x80 {
			t.leave(th)
			break
		}
		deliver = sig
		t.signal(th, sig)
	}
	resume(tid, deliver, th.call != nil)
}

func isStopSignal(sig unix.Signal) bool {
	switch sig {
	case unix.SIGSTOP, unix.SIGTSTP, unix.SIGTTIN, unix.SIGTTOU:
		return true
	}
	return false
}

// jobControl passes on that the command itself was stopped or continued, as
// the shell only sees the front process.
func (t *tracer) jobControl(th *thread, stopped bool) {
	if t.root == nil || th.tid != t.root.PID || stopped == t.stopped {
		return
	}
	t.stopped = stopped
	if stopped {
		t.Stopped()
	} else {
		t.Continued()
	}
}

// created registers a process or thread announced by its creator.
func (t *tracer) created(parent *Process, tid int) {
	if th := t.threads[tid]; th != nil {
		// It was seen before its creator got to announce it.
		if th.proc != parent && th.proc.Parent == nil {
			th.proc.Parent = parent
		}
		return
	}
	tgid, _ := identify(tid)
	t.add(tid, tgid, parent)
}

// discover registers a thread that stopped before its creator announced it.
// Waiting for the announcement would be wrong: if the creator is killed in
// between, it never comes.
func (t *tracer) discover(tid int) *thread {
	tgid, ppid := identify(tid)
	return t.add(tid, tgid, t.processes[ppid])
}

func (t *tracer) add(tid, tgid int, parent *Process) *thread {
	p := t.processes[tgid]
	if p == nil {
		p = &Process{PID: tgid, Parent: parent}
		if parent != nil {
			p.Name, p.Path = parent.Name, parent.Path
		}
		t.processes[tgid] = p
		if t.obs != nil {
			t.obs.Started(p)
		}
	}
	th := &thread{tid: tid, proc: p}
	t.threads[tid] = th
	return th
}

// identify returns the process a thread belongs to and that process's parent.
func identify(tid int) (tgid, ppid int) {
	tgid = tid
	f, err := os.Open("/proc/" + strconv.Itoa(tid) + "/status")
	if err != nil {
		return tgid, 0
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		key, value, _ := strings.Cut(sc.Text(), ":")
		switch key {
		case "Tgid":
			tgid, _ = strconv.Atoi(strings.TrimSpace(value))
		case "PPid":
			ppid, _ = strconv.Atoi(strings.TrimSpace(value))
			return tgid, ppid
		}
	}
	return tgid, ppid
}

// execed handles a successful exec. All other threads of the process are gone
// by now, and the one that called exec has taken over the process ID.
func (t *tracer) execed(leader *thread, former int) *thread {
	p := leader.proc
	caller := leader
	if former != leader.tid && t.threads[former] != nil {
		caller = t.threads[former]
	}
	if caller.call != nil {
		p.Path = caller.call.path
	}
	for tid, th := range t.threads {
		if th.proc == p && tid != leader.tid {
			delete(t.threads, tid)
		}
	}
	leader.call = nil
	if !t.filtered {
		return leader // the launcher itself being started
	}
	p.Execed = true
	p.Name = programName(p)
	if t.obs != nil {
		t.obs.Execed(p)
	}
	return leader
}

func programName(p *Process) string {
	if name := path.Base(p.Path); p.Path != "" && !strings.HasPrefix(p.Path, "/proc/") && !strings.HasPrefix(p.Path, "/dev/fd/") {
		return name
	}
	comm, err := os.ReadFile("/proc/" + strconv.Itoa(p.PID) + "/comm")
	if err != nil {
		return "?"
	}
	return strings.TrimSpace(string(comm))
}

// gone handles the end of a thread. The kernel reports the main thread last,
// so its end is the end of the process.
func (t *tracer) gone(tid int, ws unix.WaitStatus, usage *unix.Rusage) {
	th := t.threads[tid]
	if th == nil {
		return
	}
	delete(t.threads, tid)
	p := th.proc
	if tid != p.PID {
		return
	}
	delete(t.processes, tid)
	status := Status{MaxRSS: usage.Maxrss * 1024}
	if ws.Signaled() {
		status.Signal = ws.Signal()
	} else {
		status.Code = ws.ExitStatus()
	}
	if t.obs != nil {
		t.obs.Ended(p, status)
	}
	if p == t.root {
		t.obs = nil
		t.root = nil
		t.Ended(status)
	}
}

// maxText is how much of one write is looked at. Messages are short; what is
// longer is data or a build log, of which the end matters.
const maxText = 16 << 10

// enter handles a watched system call that is about to run.
func (t *tracer) enter(th *thread) {
	info, err := getSyscallInfo(th.tid)
	if err != nil || info.op != unix.PTRACE_SYSCALL_INFO_SECCOMP || info.arch != auditArch {
		return
	}
	t.filtered = true
	nr, args := info.call()
	def := lookup(nr)
	if def == nil {
		return
	}
	if def.op == OpFork {
		keepTraced(th.tid, def, args)
	}
	if t.obs == nil {
		return
	}
	p := th.proc
	call := &inflight{def: def, args: args}
	switch def.op {
	case opExit:
		t.obs.Exiting(p, int(args[0]&0xff))
		return
	case opWrite, opWritev:
		fd := int(int32(args[0]))
		if fd != 1 && fd != 2 && !isTerminal(fdPath(p.PID, fd)) {
			return
		}
		if text := readText(p.PID, def.op, args); len(text) > 0 {
			t.obs.Printed(p, fd, text)
		}
	case OpExec:
		call.path, _ = readString(p.PID, args[def.path-1])
	case OpKill:
		if target := t.processes[int(int32(args[0]))]; target != nil && unix.Signal(args[1]) == unix.SIGKILL {
			target.Killer = p
		}
	}
	th.call = call
}

func isTerminal(file string) bool {
	return strings.HasPrefix(file, "/dev/pts/") || strings.HasPrefix(file, "/dev/tty") || file == "/dev/console"
}

func readText(pid int, op Op, args [6]uint64) []byte {
	if op == opWritev {
		return readIovecs(pid, args[1], args[2], maxText)
	}
	addr, size := args[1], args[2]
	if size > maxText {
		addr += size - maxText
		size = maxText
	}
	buf := make([]byte, size)
	return buf[:readMemory(pid, addr, buf)]
}

// keepTraced removes CLONE_UNTRACED from a call that creates a process. Such a
// process would escape us but inherit the filter, and every watched system
// call in it would fail.
func keepTraced(tid int, def *syscallDef, args [6]uint64) {
	switch def.nr {
	case unix.SYS_CLONE:
		if args[0]&unix.CLONE_UNTRACED != 0 {
			_ = setFirstArg(tid, args[0]&^unix.CLONE_UNTRACED)
		}
	case unix.SYS_CLONE3:
		// The flags are the first field of the structure.
		if flags, ok := readUint64(tid, args[0]); ok && flags&unix.CLONE_UNTRACED != 0 {
			_ = writeUint64(tid, args[0], flags&^unix.CLONE_UNTRACED)
		}
	}
}

// leave handles the result of a watched system call.
func (t *tracer) leave(th *thread) {
	c := th.call
	th.call = nil
	if c == nil || t.obs == nil {
		return
	}
	info, err := getSyscallInfo(th.tid)
	if err != nil || info.op != unix.PTRACE_SYSCALL_INFO_EXIT {
		return
	}
	value, failed := info.result()
	if failed {
		t.failed(th, c, unix.Errno(-value))
	} else {
		t.succeeded(th, c)
	}
}

func (t *tracer) succeeded(th *thread, c *inflight) {
	p := th.proc
	switch {
	case c.def.op == OpBind && c.def.nr == unix.SYS_BIND:
		remember(&p.bound, int(int32(c.args[0])), readAddr(p.PID, c.args[1], c.args[2]))
	case c.def.op == opSocketError:
		fd := int(int32(c.args[0]))
		addr := p.connecting[fd]
		if addr == nil {
			return
		}
		delete(p.connecting, fd)
		var value [4]byte
		readMemory(p.PID, c.args[3], value[:])
		if errno := unix.Errno(binary.LittleEndian.Uint32(value[:])); errno != 0 {
			t.obs.Failed(p, &Call{Name: "connect", Op: OpConnect, Errno: errno, TID: th.tid, Time: time.Now(), FD: fd, Addr: addr})
		}
	}
}

// remember stores an address by descriptor. A program can open any number of
// connections, so old entries are dropped rather than kept forever.
func remember(m *map[int]*Addr, fd int, a *Addr) {
	if *m == nil || len(*m) >= 1024 {
		*m = make(map[int]*Addr)
	}
	(*m)[fd] = a
}

func (t *tracer) failed(th *thread, c *inflight, errno unix.Errno) {
	p, def := th.proc, c.def
	switch {
	case errno >= 512: // the kernel restarts the call after a signal
		return
	case errno == unix.EINTR, errno == unix.ENOSYS: // the caller retries or falls back
		return
	case def.op == OpConnect && errno == unix.EINPROGRESS:
		remember(&p.connecting, int(int32(c.args[0])), readAddr(p.PID, c.args[1], c.args[2]))
		return
	case def.op == OpConnect && (errno == unix.EALREADY || errno == unix.EISCONN):
		return
	case def.op == OpNewFD && errno == unix.EAGAIN: // nothing to accept yet
		return
	case def.op == OpReadlink && errno == unix.EINVAL: // not a symbolic link
		return
	case def.op == opSocketError:
		return
	case def.op == OpKill && p.Killer == p:
		p.Killer = nil
	}

	call := &Call{Name: def.name, Op: def.op, Errno: errno, TID: th.tid, Time: time.Now(), FD: -1}
	if def.op == opWrite || def.op == opWritev {
		call.Op = OpWrite
	}
	if def.flags != 0 {
		call.Flags = c.args[def.flags-1]
	}
	if def.name == "creat" { // defined as open with these flags
		call.Flags = unix.O_CREAT | unix.O_WRONLY | unix.O_TRUNC
	}
	if def.fd != 0 {
		call.FD = int(int32(c.args[def.fd-1]))
		call.File = fdPath(p.PID, call.FD)
	}
	if def.path != 0 {
		call.Path, call.Dir = t.pathArg(p, c, def.dirfd, def.path)
		if call.Path == "" && c.path != "" {
			call.Path = c.path
		}
	}
	if def.path2 != 0 {
		call.Path2, call.Dir2 = t.pathArg(p, c, def.dirfd2, def.path2)
	}
	switch def.nr {
	case unix.SYS_BIND, unix.SYS_CONNECT:
		call.Addr = readAddr(p.PID, c.args[1], c.args[2])
	case unix.SYS_LISTEN:
		call.Addr = p.bound[call.FD]
	}
	t.obs.Failed(p, call)
}

// pathArg reads a path argument and the directory it starts from.
func (t *tracer) pathArg(p *Process, c *inflight, dirfd, pos uint8) (name, dir string) {
	name, _ = readString(p.PID, c.args[pos-1])
	if strings.HasPrefix(name, "/") {
		return name, ""
	}
	if dirfd != 0 {
		if fd := int(int32(c.args[dirfd-1])); fd != unix.AT_FDCWD {
			return name, fdPath(p.PID, fd)
		}
	}
	return name, workingDir(p.PID)
}

// signal looks at a signal before it is delivered.
func (t *tracer) signal(th *thread, sig unix.Signal) {
	if t.obs == nil || !endsByDefault(sig) || handles(th.proc.PID, sig) {
		return
	}
	t.obs.Dying(th.proc, getSignal(th.tid, sig))
}

func endsByDefault(sig unix.Signal) bool {
	switch sig {
	case unix.SIGCHLD, unix.SIGCONT, unix.SIGURG, unix.SIGWINCH:
		return false
	}
	return !isStopSignal(sig)
}

// handles reports whether the process catches or ignores a signal.
func handles(pid int, sig unix.Signal) bool {
	status, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return false
	}
	var mask uint64
	for line := range strings.Lines(string(status)) {
		if v, ok := strings.CutPrefix(line, "SigIgn:"); ok {
			m, _ := strconv.ParseUint(strings.TrimSpace(v), 16, 64)
			mask |= m
		} else if v, ok := strings.CutPrefix(line, "SigCgt:"); ok {
			m, _ := strconv.ParseUint(strings.TrimSpace(v), 16, 64)
			mask |= m
		}
	}
	return mask&(1<<(uint(sig)-1)) != 0
}

// SyscallName returns the name of a system call if it is one of the watched
// ones, and its number otherwise.
func SyscallName(nr uint64) string {
	if d := lookup(nr); d != nil {
		return d.name
	}
	return "number " + strconv.FormatUint(nr, 10)
}
