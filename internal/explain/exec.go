//go:build linux && (amd64 || arm64)

package explain

import (
	"bytes"
	"debug/elf"
	"fmt"
	"io"
	"os"
	"path"
	"runtime"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

// exec explains why a program did not start.
func (v *view) exec(s Subject) Finding {
	c := s.Call
	if s.NotFound && !strings.Contains(c.Path, "/") || c.Errno == unix.ENOENT && len(s.Tried) > 1 {
		return v.CommandNotFound(path.Base(c.Path), s.Tried)
	}
	p := v.walk(c.Dir, c.Path, true)
	f := Finding{Code: "cannot-start", Summary: fmt.Sprintf("could not start %s: %s", show(p.path), c.Errno.Error())}
	switch c.Errno {
	case unix.ENOENT, unix.ENOTDIR, unix.ELOOP:
		if !p.exists {
			v.notThere(&f, s, c, p)
			return f
		}
		v.interpreter(&f, p)
	case unix.EACCES, unix.EPERM:
		v.notExecutable(&f, c, p)
	case unix.ENOEXEC:
		v.format(&f, p)
	case unix.ETXTBSY:
		f.Code = "program-being-written"
		f.fact("%s is still open for writing", show(p.path))
		for _, h := range v.owners(func(pid int, fd, target string) bool { return target == p.real && writable(pid, fd) }) {
			f.fact("%s has it open", h)
		}
	case unix.E2BIG:
		f.Code = "arguments-too-long"
		stack, _ := v.limit("Max stack size")
		f.fact("The arguments and environment together are too long. The limit is a quarter of the stack limit (%s bytes) and 128 KiB for a single argument", stack)
		f.try("Pass the names through xargs or a file instead of the command line")
	case unix.ENOMEM:
		return v.memory(c)
	}
	return f
}

// CommandNotFound explains a name that is in none of the directories searched.
func (v *view) CommandNotFound(name string, tried []string) Finding {
	f := Finding{Code: "command-not-found", Summary: fmt.Sprintf("could not find the command %s", show(name))}
	searched := map[string]bool{}
	for _, t := range tried {
		searched[path.Dir(t)] = true
	}
	f.fact("It is in none of the %s searched", plural(len(searched), "directory", "directories that were"))

	home := ""
	for line := range eachLine("/etc/passwd") {
		if fields := strings.Split(line, ":"); len(fields) > 5 && fields[2] == fmt.Sprint(v.uid) {
			home = fields[5]
			break
		}
	}
	places := []string{"/usr/local/bin", "/usr/local/sbin", "/usr/bin", "/usr/sbin", "/bin", "/sbin", "/snap/bin", "/opt/bin", "/usr/local/go/bin"}
	if home != "" {
		for _, d := range []string{".local/bin", "bin", "go/bin", ".cargo/bin", ".npm-global/bin", ".bun/bin", ".deno/bin"} {
			places = append(places, path.Join(home, d))
		}
	}
	for _, dir := range places {
		if p := v.walk("", path.Join(dir, name), true); !searched[dir] && p.exists && v.may(&p.stat, mayExec) && p.stat.Mode&unix.S_IFMT == unix.S_IFREG {
			f.Code = "not-in-path"
			f.fact("It exists as %s, but that directory is not in PATH", show(path.Join(dir, name)))
			f.try(`export PATH="$PATH:%s"`, dir)
			return f
		}
	}
	for dir := range searched {
		if p := v.walk("", path.Join(dir, name), true); p.exists && !v.may(&p.stat, mayExec) {
			f.fact("%s exists, but is not executable", show(p.path))
			return f
		}
		if p := v.walk("", path.Join(dir, name), false); p.exists && p.stat.Mode&unix.S_IFMT == unix.S_IFLNK {
			f.fact("%s is a symbolic link to %s, which does not exist", show(p.path), show(readlink(v.root+p.real)))
			return f
		}
	}
	return f
}

// CommandNotFound explains a command that a shell looked for in PATH.
func CommandNotFound(pid int, name string, tried []string) Finding {
	return newView(pid).CommandNotFound(name, tried)
}

// shebang returns the interpreter line of a script, without the "#!".
func shebang(head []byte) (line string, ok bool) {
	rest, ok := bytes.CutPrefix(head, []byte("#!"))
	if !ok {
		return "", false
	}
	first, _, _ := bytes.Cut(rest, []byte("\n"))
	return strings.Trim(string(first), " \t"), true
}

func (v *view) head(real string) []byte {
	if !harmless(v.root + real) {
		return nil
	}
	f, err := os.OpenFile(v.root+real, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer f.Close()
	buf := make([]byte, 256) // as much as the kernel looks at
	n, _ := io.ReadFull(f, buf)
	return buf[:n]
}

// interpreter explains the confusing case that a program exists but starting
// it fails with "No such file or directory".
func (v *view) interpreter(f *Finding, p place) {
	if !harmless(v.root + p.real) {
		return
	}
	head := v.head(p.real)
	if line, ok := shebang(head); ok {
		name, _, _ := strings.Cut(line, " ")
		f.fact("%s exists. What is missing is the interpreter named in its first line", show(p.path))
		if strings.HasSuffix(line, "\r") {
			f.Code = "windows-line-endings"
			f.Summary = fmt.Sprintf("could not start %s: its lines end the Windows way", show(p.path))
			f.fact("The first line ends in a carriage return, so the kernel looks for %q", name)
			f.try("sed -i 's/\\r$//' %s", shellQuote(p.path))
			return
		}
		f.Code = "missing-interpreter"
		f.Summary = fmt.Sprintf("could not start %s: its interpreter %s does not exist", show(p.path), show(name))
		return
	}
	bin, err := elf.Open(v.root + p.real)
	if err != nil {
		return
	}
	defer bin.Close()
	loader := elfLoader(bin)
	if loader == "" {
		return
	}
	if l := v.walk("/", loader, true); l.exists {
		return
	}
	f.Code = "missing-interpreter"
	f.Summary = fmt.Sprintf("could not start %s: the loader %s does not exist", show(p.path), show(loader))
	f.fact("%s exists. What is missing is the loader the program was linked for", show(p.path))
	switch {
	case bin.Machine != machine():
		f.fact("The program is for %s and this machine is %s", archName(bin.Machine), archName(machine()))
	case strings.Contains(loader, "ld-linux") && len(v.musl()) > 0:
		f.fact("The program was built for glibc, and this system uses musl, as Alpine does")
		f.try("Use a build for musl, a static build, or an image based on glibc such as Debian")
	case strings.Contains(loader, "ld-musl"):
		f.fact("The program was built for musl, as on Alpine, and this system does not have it")
	}
}

func (v *view) musl() []string {
	var found []string
	for _, name := range v.entries("/lib", maxEntries) {
		if strings.HasPrefix(name, "ld-musl") {
			found = append(found, name)
		}
	}
	return found
}

func elfLoader(bin *elf.File) string {
	for _, prog := range bin.Progs {
		if prog.Type == elf.PT_INTERP && prog.Filesz < unix.PathMax {
			data := make([]byte, prog.Filesz)
			if _, err := prog.ReadAt(data, 0); err != nil {
				return ""
			}
			return string(bytes.TrimRight(data, "\x00"))
		}
	}
	return ""
}

func machine() elf.Machine {
	if runtime.GOARCH == "arm64" {
		return elf.EM_AARCH64
	}
	return elf.EM_X86_64
}

// notExecutable explains EACCES from exec.
func (v *view) notExecutable(f *Finding, c *tracer.Call, p place) {
	if !p.exists {
		v.refused(f, c, p)
		return
	}
	switch {
	case p.stat.Mode&unix.S_IFMT == unix.S_IFDIR:
		f.Code = "is-a-directory"
		f.fact("%s is a directory, not a program", show(p.path))
		return
	case p.stat.Mode&0o111 == 0:
		f.Code = "not-executable"
		f.fact("%s has mode %04o: nobody may execute it", show(p.path), p.stat.Mode&0o7777)
		if int(p.stat.Uid) == v.uid {
			f.try("chmod +x %s", shellQuote(p.path))
		}
		return
	}
	if m, ok := v.mountOf(p.real); ok && m.noExec {
		f.Code = "noexec-mount"
		f.fact("The file system mounted at %s has the option noexec, so no program on it can be started", show(m.point))
		return
	}
	// The script may be fine while its interpreter is not.
	if line, ok := shebang(v.head(p.real)); ok {
		name, _, _ := strings.Cut(line, " ")
		if in := v.walk("/", name, true); in.exists && in.stat.Mode&unix.S_IFMT == unix.S_IFDIR || in.exists && !v.may(&in.stat, mayExec) {
			f.Code = "not-executable"
			f.fact("Its first line names the interpreter %s, which is a %s and cannot be executed", show(name), kind(&in.stat))
			return
		}
	}
	v.refused(f, c, p)
}

// format explains ENOEXEC.
func (v *view) format(f *Finding, p place) {
	f.Code = "not-a-program"
	head := v.head(p.real)
	switch {
	case p.exists && p.stat.Size == 0:
		f.fact("%s is empty", show(p.path))
	case bytes.HasPrefix(head, []byte("\x7fELF")):
		bin, err := elf.Open(v.root + p.real)
		if err != nil {
			f.fact("It begins like a program, but is damaged or incomplete: %s", err)
			return
		}
		defer bin.Close()
		if bin.Machine != machine() {
			f.Code = "wrong-architecture"
			f.fact("The program is for %s and this machine is %s", archName(bin.Machine), archName(machine()))
		} else if bin.Type != elf.ET_EXEC && bin.Type != elf.ET_DYN {
			f.fact("It is an object file that has not been linked into a program")
		}
	case bytes.HasPrefix(head, []byte("MZ")):
		f.Code = "wrong-architecture"
		f.fact("It is a Windows program")
	case bytes.HasPrefix(head, []byte("\xcf\xfa\xed\xfe")), bytes.HasPrefix(head, []byte("\xca\xfe\xba\xbe")):
		f.Code = "wrong-architecture"
		f.fact("It is a macOS program or a Java class")
	case len(head) > 0 && bytes.HasPrefix(head, []byte("\xef\xbb\xbf#!")):
		f.fact("It has a byte order mark before the #!, so the kernel does not recognise the line")
	case len(head) > 0:
		f.fact("It is neither a binary program nor a script that begins with #!")
	}
}

func archName(m elf.Machine) string {
	switch m {
	case elf.EM_X86_64:
		return "x86-64"
	case elf.EM_AARCH64:
		return "arm64"
	case elf.EM_386:
		return "32-bit x86"
	case elf.EM_ARM:
		return "32-bit ARM"
	case elf.EM_RISCV:
		return "RISC-V"
	}
	return strings.TrimPrefix(m.String(), "EM_")
}
