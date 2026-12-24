//go:build linux && (amd64 || arm64)

package explain

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/Azam-top/howcome/internal/tracer"
)

// States in /proc/net/tcp.
const (
	stateTimeWait = 0x06
	stateListen   = 0x0A
)

// sock is a line of /proc/net/tcp or udp.
type sock struct {
	local netip.AddrPort
	state uint8
	uid   int
	inode string
	proto string
}

// sockets lists the sockets in the network namespace of the process.
func (v *view) sockets(protos ...string) []sock {
	var list []sock
	for _, proto := range protos {
		for line := range eachLine(v.proc + "/net/" + proto) {
			f := strings.Fields(line)
			if len(f) < 10 {
				continue
			}
			local, ok := parseHexAddr(f[1])
			state, err := strconv.ParseUint(f[3], 16, 8)
			if !ok || err != nil {
				continue
			}
			uid, _ := strconv.Atoi(f[7])
			list = append(list, sock{local, uint8(state), uid, f[9], strings.TrimSuffix(proto, "6")})
		}
	}
	return list
}

// parseHexAddr reads an address like "0100007F:0BB8". The address is in 32-bit
// words of host order.
func parseHexAddr(s string) (netip.AddrPort, bool) {
	host, port, _ := strings.Cut(s, ":")
	raw, err := hex.DecodeString(host)
	n, err2 := strconv.ParseUint(port, 16, 16)
	if err != nil || err2 != nil {
		return netip.AddrPort{}, false
	}
	if len(raw) != 4 && len(raw) != 16 {
		return netip.AddrPort{}, false
	}
	for i := 0; i+4 <= len(raw); i += 4 {
		binary.LittleEndian.PutUint32(raw[i:], binary.BigEndian.Uint32(raw[i:]))
	}
	ip, ok := netip.AddrFromSlice(raw)
	return netip.AddrPortFrom(ip.Unmap(), uint16(n)), ok
}

func address(a *tracer.Addr) string {
	switch {
	case a == nil:
		return "the address"
	case a.IP.IsValid():
		return netip.AddrPortFrom(a.IP.Addr().Unmap(), a.IP.Port()).String()
	case a.Path != "":
		return show(a.Path)
	}
	return fmt.Sprintf("an address of family %d", a.Family)
}

// protocol returns the tables to search for a socket like the one in the
// call. The kernel shows the type of an unbound socket only by its name.
func (v *view) protocol(c *tracer.Call) []string {
	name := fmt.Sprintf("%s/fd/%d", v.proc, c.FD)
	var buf [64]byte
	if n, err := unix.Getxattr(name, "system.sockprotoname", buf[:]); err == nil && strings.HasPrefix(string(buf[:n]), "UDP") {
		return []string{"udp", "udp6"}
	}
	return []string{"tcp", "tcp6"}
}

func (v *view) bind(c *tracer.Call) Finding {
	a := c.Addr
	f := Finding{Code: "cannot-listen", Summary: fmt.Sprintf("could not listen on %s: %s", address(a), c.Errno.Error())}
	if a == nil {
		return f
	}
	if a.Path != "" {
		v.bindUnix(&f, c)
		return f
	}
	if !a.IP.IsValid() {
		return f
	}
	port := a.IP.Port()
	switch c.Errno {
	case unix.EADDRINUSE:
		v.portInUse(&f, c)
	case unix.EACCES:
		f.Code = "privileged-port"
		if first, ok := readNumber("/proc/sys/net/ipv4/ip_unprivileged_port_start"); ok && uint64(port) < first {
			f.fact("Ports below %d are reserved for privileged programs, and this one runs as %s", first, v.me())
			f.try("Use a port from %d up", max(first, 1024))
			return f
		}
		f.Code = "permission-denied"
	case unix.EADDRNOTAVAIL:
		f.Code = "address-not-local"
		f.fact("No network interface has the address %s where the program runs", a.IP.Addr())
		f.fact("A program can listen only on addresses of its own machine or container")
		f.try("Listen on 127.0.0.1 for local use, or on 0.0.0.0 for all interfaces")
	}
	return f
}

func (v *view) portInUse(f *Finding, c *tracer.Call) {
	port := c.Addr.IP.Port()
	f.Code = "port-in-use"
	f.Summary = fmt.Sprintf("could not listen on %s: the port is in use", address(c.Addr))
	protos := v.protocol(c)
	holding, waiting := map[string]sock{}, 0
	for _, s := range v.sockets(protos...) {
		if s.local.Port() != port || !overlaps(s.local.Addr(), c.Addr.IP.Addr()) {
			continue
		}
		switch {
		case s.state == stateListen || s.proto == "udp":
			holding["socket:["+s.inode+"]"] = s
		case s.inode == "0":
			waiting++
		default:
			if _, ok := holding["socket:["+s.inode+"]"]; !ok {
				holding["socket:["+s.inode+"]"] = s
			}
		}
	}
	if len(holding) == 0 {
		if waiting > 0 {
			f.Code = "port-in-time-wait"
			f.fact("No program has the port. The system keeps it for a minute after a connection was closed (%s in TIME_WAIT)", plural(waiting, "socket", "sockets"))
			f.try("Wait a minute, or let the program set SO_REUSEADDR before it binds")
		} else {
			f.fact("Nothing has the port any more: whatever had it closed it just now")
		}
		return
	}
	var found []holder
	seen := map[string]bool{}
	v.eachPID(func(pid int) bool {
		var once bool
		eachFD(pid, func(_, target string) bool {
			if _, ok := holding[target]; ok {
				seen[target] = true
				if !once {
					once = true
					found = append(found, v.describe(pid))
				}
			}
			return true
		})
		return len(found) < 5
	})
	for _, h := range found {
		if h.pid == v.pid {
			f.fact("The program itself has it: it tried to listen on the same port twice")
			continue
		}
		f.fact("%s has it", h)
	}
	if len(found) > 0 {
		if found[0].pid != v.pid {
			f.try("Stop that program, or use another port")
		}
		return
	}
	for _, s := range holding {
		f.fact("A process of %s has it. Only that user or root can see which one", userName(s.uid))
		break
	}
	f.try("sudo ss -lptn 'sport = :%d'", port)
}

// overlaps reports whether two addresses cannot both be bound on one port.
func overlaps(a, b netip.Addr) bool {
	a, b = a.Unmap(), b.Unmap()
	return a == b || a.IsUnspecified() || b.IsUnspecified()
}

func (v *view) bindUnix(f *Finding, c *tracer.Call) {
	name := c.Addr.Path
	if c.Errno == unix.EADDRINUSE {
		f.Code = "socket-exists"
		if holders := v.unixOwners(name); len(holders) > 0 {
			f.fact("%s is using it", holders[0])
			return
		}
		if strings.HasPrefix(name, "@") || v.unixInode(name) != "" {
			f.fact("Another process is using it, which this user is not allowed to see")
			return
		}
		f.fact("The file %s is left over from a program that ended without removing it. No process uses it", show(name))
		f.try("rm %s", shellQuote(name))
		return
	}
	like := *c
	like.Path, like.Dir = name, v.cwd()
	summary := f.Summary
	*f = v.path(Subject{PID: v.pid, Call: &like})
	f.Summary = summary
}

func (v *view) cwd() string {
	dir, _ := os.Readlink(v.proc + "/cwd")
	return dir
}

// unixInode returns the inode of the bound socket with this name, or "".
func (v *view) unixInode(name string) string {
	for line := range eachLine(v.proc + "/net/unix") {
		if f := strings.Fields(line); len(f) >= 8 && f[7] == name {
			return f[6]
		}
	}
	return ""
}

func (v *view) unixOwners(name string) []holder {
	inode := v.unixInode(name)
	if inode == "" {
		return nil
	}
	return v.owners(func(_ int, _, target string) bool { return target == "socket:["+inode+"]" })
}

func (v *view) connect(c *tracer.Call) Finding {
	a := c.Addr
	f := Finding{Code: "cannot-connect", Summary: fmt.Sprintf("could not connect to %s: %s", address(a), c.Errno.Error())}
	if a == nil {
		return f
	}
	if a.Path != "" {
		v.connectUnix(&f, c)
		return f
	}
	if !a.IP.IsValid() {
		return f
	}
	ip, port := a.IP.Addr().Unmap(), a.IP.Port()
	switch c.Errno {
	case unix.ECONNREFUSED:
		f.Code = "connection-refused"
		if !ip.IsLoopback() && !ip.IsUnspecified() {
			f.fact("%s was reached and answered that nothing accepts connections on port %d, or a firewall there answered so", ip, port)
			return f
		}
		f.Code = "nothing-listening"
		f.Summary = fmt.Sprintf("could not connect to %s: nothing is listening there", address(a))
		var others []string
		for _, s := range v.sockets(v.protocol(c)...) {
			if s.state == stateListen && s.local.Port() == port {
				others = append(others, s.local.String())
			}
		}
		if len(others) > 0 {
			f.fact("Something listens on the same port, but on another address: %s", someNames(others))
		} else {
			f.fact("No program on this machine listens on port %d", port)
		}
		if v.inContainer() {
			f.fact("This runs in a container, where %s means the container itself and not the host", ip)
		}
		if name := usualService(port); name != "" {
			f.fact("Port %d is normally %s", port, name)
		}
	case unix.ETIMEDOUT:
		f.Code = "connection-timeout"
		f.fact("Nothing answered at all: the machine is off or unreachable, or a firewall drops the packets")
	case unix.ENETUNREACH, unix.EHOSTUNREACH:
		f.Code = "network-unreachable"
		if ip.Is6() {
			f.fact("This is an IPv6 address, and there is no IPv6 route to it from here")
		} else {
			f.fact("There is no route to %s from here", ip)
		}
	case unix.EADDRNOTAVAIL:
		f.Code = "no-local-port"
		if data, err := os.ReadFile("/proc/sys/net/ipv4/ip_local_port_range"); err == nil && port != 0 {
			if r := strings.Fields(string(data)); len(r) == 2 {
				f.fact("Either no local address fits the destination, or all local ports to it (%s to %s) are taken", r[0], r[1])
			}
		}
	case unix.EACCES, unix.EPERM:
		f.Code = "connection-blocked"
		f.fact("This machine refused to send it: a firewall rule, a broadcast address or a security module")
	}
	return f
}

func (v *view) connectUnix(f *Finding, c *tracer.Call) {
	name := c.Addr.Path
	if strings.HasPrefix(name, "@") {
		f.Code = "nothing-listening"
		f.fact("No program listens on the abstract socket %s", show(name))
		return
	}
	if c.Errno == unix.ECONNREFUSED {
		f.Code = "nothing-listening"
		f.fact("The socket file exists, but no program listens on it. The one that created it has probably ended")
		return
	}
	like := *c
	like.Path, like.Dir = name, v.cwd()
	summary := f.Summary
	*f = v.path(Subject{PID: v.pid, Call: &like})
	f.Summary = summary
	if f.Code == "not-found" {
		f.Code = "nothing-listening"
		f.fact("A server creates this file when it starts, so it is probably not running")
	}
}

func (v *view) inContainer() bool {
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv"} {
		if unix.Access(v.root+mark, unix.F_OK) == nil {
			return true
		}
	}
	return false
}

func usualService(port uint16) string {
	switch port {
	case 3306:
		return "MySQL or MariaDB"
	case 5432:
		return "PostgreSQL"
	case 6379:
		return "Redis"
	case 27017:
		return "MongoDB"
	case 5672:
		return "RabbitMQ"
	case 9092:
		return "Kafka"
	case 9200:
		return "Elasticsearch"
	case 11211:
		return "memcached"
	case 2375, 2376:
		return "Docker"
	}
	return ""
}
