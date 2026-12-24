//go:build linux && (amd64 || arm64)

// Package diagnose decides which failure explains why a command failed. All
// judgement about relevance is in this package; see ARCHITECTURE.md.
package diagnose

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/explain"
	"github.com/Azam-top/howcome/internal/tracer"
)

// Certainty describes the evidence for a finding.
type Certainty string

const (
	Matched Certainty = "matched" // the program printed this error or name after the call failed
	Direct  Certainty = "direct"  // the kernel reported it without interpretation
	Likely  Certainty = "likely"  // it failed shortly before the end, and nothing else ties it
)

// Finding is an explanation and the evidence for it.
type Finding struct {
	explain.Finding
	Certainty Certainty
	Process   string
	PID       int
	Call      *tracer.Call // nil if it is about a signal
	Line      string       // the printed line it was matched to
	Printer   string       // the process that printed it, if another one
}

// Result is what is known when the command has ended.
type Result struct {
	Program string
	Status  tracer.Status
	Started bool     // the command was started at all
	Finding *Finding // nil if nothing explains the failure
	Others  []string // other failures, if asked for
	Problem string   // an internal error during the analysis
}

// How much a finding says about the failure of its process. The numbers are
// compared in choose, where a matching exit status counts as one step.
const (
	rankLikely = 1
	rankSignal = 2 // a signal that is part of ordinary life
	rankNamed  = 3 // a line that names the object, but not the error
	rankError  = 4
	rankFatal  = 5 // a crash, or killed from outside
)

type candidate struct {
	Finding
	rank int
	at   time.Time
}

// Limits on what is kept, so that a command that fails a million calls does
// not grow the tracer.
const (
	maxFailures = 256  // per process
	maxChildren = 64   // per process
	maxLine     = 4096 // bytes
	maxOthers   = 50
	maxEarly    = 2 * time.Second // in total, as a program may retry in a loop
)

type failure struct {
	*tracer.Call
	pid   int
	early *explain.Finding // looked up at once, because the facts do not last
}

// state is what is remembered about a running process.
type state struct {
	proc     *tracer.Process
	failures []failure // oldest first
	pending  map[int][]byte
	printed  bool
	best     *candidate
	children []ended // unsuccessful ones, in the order they ended
}

type ended struct {
	code  int
	at    time.Time
	found *candidate // nil if nothing was found
}

// Diagnosis observes a command. It implements tracer.Observer.
type Diagnosis struct {
	all     bool
	states  map[*tracer.Process]*state
	root    *tracer.Process
	oom     *explain.OOM
	result  Result
	others  map[string]bool
	explain func(explain.Subject) explain.Finding
	spent   time.Duration // on early lookups
}

// New returns a Diagnosis. all asks for a list of the other failures too.
func New(program string, all bool) *Diagnosis {
	return &Diagnosis{
		all:     all,
		states:  map[*tracer.Process]*state{},
		others:  map[string]bool{},
		result:  Result{Program: path.Base(program)},
		explain: explain.Call,
	}
}

// Result returns the diagnosis once the command has ended.
func (d *Diagnosis) Result() Result { return d.result }

// guard keeps a mistake in the analysis from stopping the traced command.
func (d *Diagnosis) guard() {
	if r := recover(); r != nil && d.result.Problem == "" {
		d.result.Problem = fmt.Sprint(r)
	}
}

func (d *Diagnosis) Started(p *tracer.Process) {
	defer d.guard()
	st := &state{proc: p, pending: map[int][]byte{}}
	if parent := d.states[p.Parent]; parent != nil {
		// Until it starts a program of its own, it is a copy of its parent. A
		// shell looks for a command first and forks to say it was not found.
		st.failures = slices.Clone(parent.failures)
	}
	d.states[p] = st
	if d.root == nil {
		d.root = p
		d.oom = explain.WatchOOM(p.PID)
	}
}

func (d *Diagnosis) Execed(p *tracer.Process) {
	defer d.guard()
	st := d.states[p]
	if st == nil {
		return
	}
	// Whatever failed before did not keep the program from starting. Trying
	// the directories in PATH one by one is the usual case. The same goes for
	// earlier children: a shell replaces itself with the last command it runs.
	st.failures, st.best, st.children = nil, nil, nil
	if parent := d.states[p.Parent]; parent != nil {
		parent.failures = slices.DeleteFunc(parent.failures, func(f failure) bool { return f.pid == p.PID && f.Op == tracer.OpExec })
	}
	if p == d.root {
		d.result.Started = true
	}
}

func (d *Diagnosis) Failed(p *tracer.Process, c *tracer.Call) {
	defer d.guard()
	if noise(c) {
		return
	}
	f := failure{Call: c, pid: p.PID}
	if fleeting(c) && d.spent < maxEarly {
		start := time.Now()
		e := d.explain(explain.Subject{PID: p.PID, Call: c})
		f.early = &e
		d.spent += time.Since(start)
	}
	// A child that has not started a program of its own acts for its parent,
	// which is the one that will print the message.
	for q := p; q != nil; q = q.Parent {
		if st := d.states[q]; st != nil {
			if len(st.failures) >= maxFailures {
				st.failures = slices.Delete(st.failures, 0, maxFailures/4)
			}
			st.failures = append(st.failures, f)
		}
		if q.Execed {
			break
		}
	}
	if d.all {
		d.other(p, c)
	}
}

// fleeting reports whether the facts behind a failure are likely to be gone
// when the program prints its message: files are closed, space is freed, and
// another process lets go of its lock.
func fleeting(c *tracer.Call) bool {
	switch c.Errno {
	case unix.EMFILE, unix.ENFILE, unix.ENOSPC, unix.EDQUOT, unix.ENOMEM:
		return true
	case unix.EAGAIN, unix.EACCES:
		return c.Op == tracer.OpFork || c.Op == tracer.OpLock
	}
	return false
}

func (d *Diagnosis) other(p *tracer.Process, c *tracer.Call) {
	if c.Errno == unix.ENOENT && (probe(c.Op) || c.Op == tracer.OpExec) {
		return
	}
	object := c.Path
	if object == "" && c.Addr != nil {
		object = c.Addr.Path
		if c.Addr.IP.IsValid() {
			object = c.Addr.IP.String()
		}
	}
	if object == "" {
		object = c.File
	}
	line := fmt.Sprintf("%s: %s %s: %s", p.Name, c.Name, object, c.Errno.Error())
	if !d.others[line] && len(d.others) < maxOthers {
		d.others[line] = true
		d.result.Others = append(d.result.Others, line)
	}
}

func (d *Diagnosis) Printed(p *tracer.Process, fd int, text []byte) {
	defer d.guard()
	st := d.states[p]
	if st == nil {
		return
	}
	st.printed = true
	buf := append(st.pending[fd], text...)
	for {
		i := bytes.IndexAny(buf, "\n\r")
		if i < 0 {
			break
		}
		d.line(st, string(buf[:i]))
		buf = buf[i+1:]
	}
	if len(buf) > maxLine {
		buf = buf[len(buf)-maxLine:]
	}
	st.pending[fd] = bytes.Clone(buf)
}

// flush treats an unfinished line as finished, since nothing will follow.
func (d *Diagnosis) flush(st *state) {
	for fd, buf := range st.pending {
		if len(buf) > 0 {
			d.line(st, string(buf))
		}
		delete(st.pending, fd)
	}
}

// line looks for the call that a printed line is about.
func (d *Diagnosis) line(st *state, raw string) {
	// Most lines are not about failures; be quick with them.
	full := strings.Contains(raw, "No space left") || strings.Contains(raw, "ENOSPC")
	if len(st.failures) == 0 && !full {
		return
	}
	line := strings.TrimSpace(Clean(raw[:min(len(raw), maxLine)]))
	if line == "" {
		return
	}
	now := time.Now()
	m, ok := match(line, st.failures, now)
	if !ok && full {
		words := strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" :,'\"`()", r) })
		if f, ok := explain.FullDisk(st.proc.PID, words[:min(len(words), 32)]); ok {
			d.set(st, f, Matched, rankError)
			st.best.Line = line
			return
		}
	}
	if !ok {
		// A new error long after the matched one means the program carried on
		// after the first, so that is no longer sure to be the reason.
		if b := st.best; b != nil && b.Call != nil && now.Sub(b.at) > time.Second && newError.MatchString(line) {
			b.rank, b.Certainty = rankLikely, Likely
		}
		return
	}
	if b := st.best; b != nil {
		if b.Call == m.call.Call && b.rank >= m.rank || m.rank < b.rank {
			return
		}
	}
	var f explain.Finding
	if m.call.early != nil {
		f = *m.call.early
	} else {
		f = d.explain(explain.Subject{PID: d.inspect(st.proc, m.call), Call: m.call.Call, Tried: m.tried, NotFound: m.notFound})
	}
	if m.notFound && !strings.Contains(m.call.Path, "\x00") && isSearch(m) {
		f = explain.CommandNotFound(st.proc.PID, path.Base(m.call.Path), m.tried)
	}
	st.best = &candidate{
		Finding: Finding{Finding: f, Certainty: m.certainty, Process: st.proc.Name, PID: st.proc.PID, Call: m.call.Call, Line: line},
		rank:    m.rank, at: now,
	}
}

// isSearch reports whether a shell looked for a command in PATH.
func isSearch(m found) bool {
	return len(m.tried) > 1 || m.call.Op != tracer.OpExec && strings.HasPrefix(m.call.Path, "/")
}

// inspect returns the process whose state to look at: the one that made the
// call if it still exists, and otherwise the one that reports it.
func (d *Diagnosis) inspect(p *tracer.Process, f failure) int {
	for q := range d.states {
		if q.PID == f.pid {
			return f.pid
		}
	}
	return p.PID
}

type found struct {
	call      failure
	certainty Certainty
	rank      int
	tried     []string
	notFound  bool
}

// match finds the failed call a line is about.
func match(line string, failures []failure, now time.Time) (found, bool) {
	said := hints(line)
	if len(said) == 0 && !failureWords.MatchString(line) {
		return found{}, false
	}
	var best failure
	bestScore, bestNamed := -1, unnamed
	for i := len(failures) - 1; i >= 0; i-- {
		f := failures[i]
		strong, weak := false, false
		for _, h := range said {
			if h.errno == f.Errno && (len(h.ops) == 0 || slices.Contains(h.ops, f.Op)) {
				strong = strong || !h.weak
				weak = weak || h.weak
			}
		}
		if len(said) > 0 && !strong && !weak {
			continue
		}
		named := names(line, f.Call)
		if len(said) == 0 && named != namedFull && !strings.Contains(path.Base(f.Path), ".") {
			continue // an ordinary word that happens to be a file name too
		}
		if !strong && named == unnamed || !strong && !weak && now.Sub(f.Time) > 10*time.Second {
			continue
		}
		score := named * 4
		if strong {
			score += 2
		} else if weak {
			score++
		}
		if !probe(f.Op) && f.Op != tracer.OpOpen { // says more than looking for a file does
			score++
		}
		if score > bestScore && !repaired(f.Call) {
			best, bestScore, bestNamed = f, score, named
		}
	}
	if bestScore < 0 {
		return found{}, false
	}

	m := found{call: best, certainty: Matched, rank: rankError}
	strong := slices.ContainsFunc(said, func(h hint) bool { return !h.weak && h.errno == best.Errno })
	switch {
	case bestNamed == unnamed && (namesOther(line, best.Call) || now.Sub(best.Time) > 10*time.Second):
		m.certainty, m.rank = Likely, rankLikely
	case bestNamed == unnamed && best.Errno == unix.ENOENT && (probe(best.Op) || best.Op == tracer.OpOpen) && best.Call != failures[len(failures)-1].Call:
		// Missing files are too common to tie this one to a bare message.
		m.certainty, m.rank = Likely, rankLikely
	case !strong && len(said) == 0:
		m.rank = rankNamed
	}
	if warningWords.MatchString(line) && m.rank > rankLikely {
		m.certainty, m.rank = Likely, rankLikely
	}
	m.notFound = strings.Contains(line, "not found")
	if best.Errno == unix.ENOENT || best.Errno == unix.ENOTDIR {
		base := path.Base(best.Path)
		for _, f := range failures {
			if (f.Errno == unix.ENOENT || f.Errno == unix.ENOTDIR) && f.Path != "" && path.Base(f.Path) == base {
				full := f.Path
				if !strings.HasPrefix(full, "/") {
					full = path.Join(f.Dir, full)
				}
				if !slices.Contains(m.tried, full) {
					m.tried = append(m.tried, full)
				}
			}
		}
	}
	return m, true
}

// probe reports whether a call only looks whether a file is there.
func probe(op tracer.Op) bool {
	return op == tracer.OpStat || op == tracer.OpAccess || op == tracer.OpReadlink
}

// repaired reports whether what was missing exists by now. Programs often
// look for a file, find it missing and create it.
func repaired(c *tracer.Call) bool {
	if c.Errno != unix.ENOENT || c.Op == tracer.OpExec || c.Path == "" {
		return false
	}
	full := c.Path
	if !strings.HasPrefix(full, "/") {
		full = path.Join(c.Dir, full)
	}
	return unix.Access(full, unix.F_OK) == nil
}

func (d *Diagnosis) Exiting(p *tracer.Process, status int) {
	defer d.guard()
	st := d.states[p]
	if st == nil {
		return
	}
	d.flush(st)
	if status == 0 {
		return
	}
	if p == d.root && !p.Execed {
		d.notStarted(st)
		return
	}
	if f, ok := explain.GainsPrivileges(p.PID); ok {
		d.set(st, f, Direct, rankFatal)
		return
	}
	d.likely(st)
}

func (d *Diagnosis) set(st *state, f explain.Finding, c Certainty, rank int) {
	st.best = &candidate{Finding: Finding{Finding: f, Certainty: c, Process: st.proc.Name, PID: st.proc.PID}, rank: rank, at: time.Now()}
}

// notStarted explains why the command itself could not be started.
func (d *Diagnosis) notStarted(st *state) {
	var call *tracer.Call
	var tried []string
	for _, f := range st.failures {
		if f.Op != tracer.OpExec {
			continue
		}
		if f.Errno == unix.ENOENT || f.Errno == unix.ENOTDIR {
			tried = append(tried, f.Path)
			if call != nil {
				continue
			}
		}
		if call == nil || call.Errno == unix.ENOENT || call.Errno == unix.ENOTDIR {
			call = f.Call
		}
	}
	if call == nil {
		return
	}
	d.set(st, d.explain(explain.Subject{PID: st.proc.PID, Call: call, Tried: tried}), Direct, rankError)
	st.best.Process = d.result.Program
	st.best.Call = call
}

// likely picks a call that failed shortly before the process gave up. This is
// the only place where nothing but time connects cause and effect, so it is
// strict: a wrong cause is worse than none.
func (d *Diagnosis) likely(st *state) {
	if st.best != nil || len(st.failures) == 0 {
		return
	}
	last := st.failures[len(st.failures)-1]
	if last.pid != st.proc.PID || time.Since(last.Time) > time.Second || repaired(last.Call) {
		return
	}
	switch last.Errno {
	case unix.EACCES, unix.EPERM, unix.EROFS, unix.ENOSPC, unix.EDQUOT, unix.EMFILE, unix.ENFILE, unix.ENOMEM,
		unix.EADDRINUSE, unix.EADDRNOTAVAIL, unix.ECONNREFUSED, unix.ENETUNREACH, unix.EHOSTUNREACH, unix.ETIMEDOUT,
		unix.ETXTBSY, unix.ENOEXEC, unix.ELOOP:
		if last.Op == tracer.OpOther || last.Op == tracer.OpKill {
			return
		}
	case unix.ENOENT, unix.ENOTDIR:
		// Nearly every program fails to find some files. It means something
		// only if the program then ended without a word. Merely looking whether
		// a file is there means nothing, except for programs that do just that.
		if st.printed || isShell(st.proc.Name) || probe(last.Op) && st.proc.Name != "test" && st.proc.Name != "[" {
			return
		}
	default:
		return
	}
	var f explain.Finding
	if last.early != nil {
		f = *last.early
	} else {
		f = d.explain(explain.Subject{PID: st.proc.PID, Call: last.Call})
	}
	d.set(st, f, Likely, rankLikely)
	st.best.Call = last.Call
}

func (d *Diagnosis) Dying(p *tracer.Process, s *tracer.Signal) {
	defer d.guard()
	st := d.states[p]
	if st == nil {
		return
	}
	d.flush(st)
	rank := rankFatal
	switch s.Number {
	case unix.SIGINT:
		return // someone pressed Ctrl-C
	case unix.SIGABRT, unix.SIGTERM, unix.SIGHUP, unix.SIGQUIT, unix.SIGPIPE, unix.SIGALRM, unix.SIGUSR1, unix.SIGUSR2:
		rank = rankSignal
	}
	if st.best != nil && st.best.rank >= rank {
		return
	}
	d.set(st, explain.Signal(p.PID, s), Direct, rank)
}

func (d *Diagnosis) Ended(p *tracer.Process, s tracer.Status) {
	defer d.guard()
	st := d.states[p]
	delete(d.states, p)
	if st == nil {
		return
	}
	if p == d.root {
		d.result.Status = s
	}
	if !s.Failed() {
		return // whatever went wrong below it, it got over
	}
	d.flush(st)
	if s.Signal == unix.SIGKILL {
		f, sure := d.oom.Killed(p.Killer, s.MaxRSS)
		certainty, rank := Direct, rankFatal
		if !sure {
			certainty = Likely
		}
		if p.Killer != nil {
			rank = rankSignal
		}
		d.set(st, f, certainty, rank)
	}
	if s.Signal == unix.SIGSYS && (st.best == nil || st.best.rank < rankFatal) {
		// A filter can kill at once, without the signal passing by us.
		d.set(st, explain.Signal(p.PID, &tracer.Signal{Number: s.Signal}), Direct, rankFatal)
	}
	code := s.Code
	if s.Signal != 0 {
		code = 128 + int(s.Signal)
	}
	best := choose(st, code)
	if p == d.root {
		if best != nil {
			d.result.Finding = &best.Finding
		}
		return
	}
	if parent := d.states[p.Parent]; parent != nil {
		if len(parent.children) >= maxChildren {
			parent.children = slices.Delete(parent.children, 0, maxChildren/4)
		}
		parent.children = append(parent.children, ended{code, time.Now(), best})
	}
}

// choose picks what explains the end of a process: something it met itself,
// or something one of its unsuccessful children met.
func choose(st *state, code int) *candidate {
	children, own := st.children, st.best
	if len(children) > 0 {
		// The child that made this process give up is the last one, or the last
		// one with the same exit status. What went wrong before it did not
		// matter: the process carried on.
		last, same := len(children)-1, false
		for i := last; i >= 0; i-- {
			if children[i].code == code {
				last, same = i, true
				break
			}
		}
		children = children[last:]
		// The exit status of a shell is that of the last command it ran.
		if same && isShell(st.proc.Name) {
			if own != nil && own.at.Before(children[0].at) {
				own = nil
			}
			children = children[:1]
		}
	}
	var best *candidate
	bestScore := 0
	consider := func(c *candidate, score int) {
		if c != nil && (score > bestScore || score == bestScore && c.at.After(best.at)) {
			best, bestScore = c, score
		}
	}
	for _, child := range children {
		if child.found == nil {
			continue
		}
		score := child.found.rank
		if child.code == code {
			score++
		}
		consider(child.found, score)
	}
	if own != nil {
		consider(own, own.rank+1)
	}
	return best
}

func isShell(name string) bool {
	switch strings.TrimPrefix(name, "-") {
	case "sh", "bash", "dash", "ash", "zsh", "ksh", "mksh", "busybox":
		return true
	}
	return false
}
