//go:build linux && (amd64 || arm64)

package tracer

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"os"
	"strconv"
	"unsafe"

	"golang.org/x/sys/unix"
)

// readMemory copies up to len(buf) bytes from the traced process and returns
// how many it got. The rest may be unmapped; the traced program chose the
// address, so nothing about it can be trusted.
func readMemory(pid int, addr uint64, buf []byte) int {
	if addr == 0 || len(buf) == 0 {
		return 0
	}
	local := []unix.Iovec{{Base: &buf[0], Len: uint64(len(buf))}}
	remote := []unix.RemoteIovec{{Base: uintptr(addr), Len: len(buf)}}
	n, err := unix.ProcessVMReadv(pid, local, remote, 0)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// readString reads a NUL-terminated string of at most PATH_MAX bytes. It
// reports false if the string is longer or not readable; the kernel would
// have refused such a path as well.
func readString(pid int, addr uint64) (string, bool) {
	const chunk = 256
	var out []byte
	for len(out) < unix.PathMax {
		var buf [chunk]byte
		// Do not read across a page boundary: the next page may not exist,
		// and then nothing at all would be returned.
		size := min(chunk, int(4096-addr%4096))
		n := readMemory(pid, addr, buf[:size])
		if n == 0 {
			return "", false
		}
		if i := bytes.IndexByte(buf[:n], 0); i >= 0 {
			return string(append(out, buf[:i]...)), true
		}
		out = append(out, buf[:n]...)
		addr += uint64(n)
	}
	return "", false
}

// writeUint64 overwrites eight bytes of the traced process.
func writeUint64(tid int, addr, v uint64) error {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], v)
	_, err := unix.PtracePokeData(tid, uintptr(addr), b[:])
	return err
}

func readUint64(pid int, addr uint64) (uint64, bool) {
	var b [8]byte
	if readMemory(pid, addr, b[:]) != len(b) {
		return 0, false
	}
	return binary.LittleEndian.Uint64(b[:]), true
}

// readIovecs gathers the buffers of a writev, up to limit bytes.
func readIovecs(pid int, addr, count uint64, limit int) []byte {
	const entry = int(unsafe.Sizeof(unix.Iovec{}))
	vec := make([]byte, entry*int(min(count, 64)))
	vec = vec[:readMemory(pid, addr, vec)]
	var out []byte
	for ; len(vec) >= entry && len(out) < limit; vec = vec[entry:] {
		base := binary.LittleEndian.Uint64(vec)
		size := binary.LittleEndian.Uint64(vec[8:])
		buf := make([]byte, min(size, uint64(limit-len(out))))
		n := readMemory(pid, base, buf)
		out = append(out, buf[:n]...)
		if n < len(buf) {
			break
		}
	}
	return out
}

// Addr is a socket address.
type Addr struct {
	Family int
	IP     netip.AddrPort // AF_INET and AF_INET6
	Path   string         // AF_UNIX; starts with "@" if abstract
}

func readAddr(pid int, addr, size uint64) *Addr {
	var raw [unix.SizeofSockaddrAny]byte
	b := raw[:min(size, uint64(len(raw)))]
	b = b[:readMemory(pid, addr, b)]
	if len(b) < 2 {
		return nil
	}
	a := &Addr{Family: int(binary.LittleEndian.Uint16(b))}
	switch {
	case a.Family == unix.AF_INET && len(b) >= 8:
		a.IP = netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[4:8])), binary.BigEndian.Uint16(b[2:]))
	case a.Family == unix.AF_INET6 && len(b) >= 24:
		a.IP = netip.AddrPortFrom(netip.AddrFrom16([16]byte(b[8:24])), binary.BigEndian.Uint16(b[2:]))
	case a.Family == unix.AF_UNIX && len(b) > 2:
		path := b[2:]
		if path[0] == 0 {
			a.Path = "@" + string(bytes.TrimRight(path[1:], "\x00"))
		} else if i := bytes.IndexByte(path, 0); i >= 0 {
			a.Path = string(path[:i])
		} else {
			a.Path = string(path)
		}
	}
	return a
}

// fdPath returns what an open descriptor refers to, such as "/var/log/x" or
// "socket:[123]", or "" if it is not open.
func fdPath(pid int, fd int) string {
	target, _ := os.Readlink("/proc/" + strconv.Itoa(pid) + "/fd/" + strconv.Itoa(fd))
	return target
}

func workingDir(pid int) string {
	dir, _ := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
	return dir
}
