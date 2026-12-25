//go:build linux && (amd64 || arm64)

package sandbox

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The socket denial. Landlock (ABI 4, the kernel of Ubuntu 24.04) controls files, not the connection to a path-based Unix
// socket: a jailed child that cannot read /etc/hostname can still connect to the system D-Bus (docs/architecture/pitfalls.md 67). The
// jail cannot say no to that, so this filter does: it refuses socket(AF_UNIX, ...), which every such connection starts with. The same
// filter refuses socket(AF_INET) and socket(AF_INET6) for a child whose network is off, because Landlock's network rule denies TCP bind
// and connect only and a UDP datagram left the host (found 2026-12-18). Nothing else is refused except io_uring_setup, which can open
// sockets without the socket call. socketpair is left alone: an anonymous pair cannot reach a path, and node, python and the shell use
// them for their children. Netlink is left alone too: it reads interface and route state and carries no IP traffic.
//
// The program is a few instructions built here so it can be read: check the architecture (anything but the native one is killed, so
// a 32-bit or x32 call cannot slip past by another number), refuse the two calls, allow the rest.

const (
	bpfLdAbsW   = 0x20 // BPF_LD | BPF_W | BPF_ABS
	bpfJeqK     = 0x15 // BPF_JMP | BPF_JEQ | BPF_K
	bpfJsetK    = 0x45 // BPF_JMP | BPF_JSET | BPF_K
	bpfRet      = 0x06 // BPF_RET | BPF_K
	bpfJmpClass = 0x05

	seccompNrOffset   = 0  // seccomp_data.nr
	seccompArchOffset = 4  // seccomp_data.arch
	seccompArg0Offset = 16 // seccomp_data.args[0], low word (both supported architectures are little-endian)

	seccompArgSize = 8

	bpfAndK      = 0x54 // BPF_ALU | BPF_AND | BPF_K
	sockTypeMask = 0xf  // the rest of socket's second argument is SOCK_CLOEXEC and SOCK_NONBLOCK
	afSMC        = 43   // shared memory communications: a stream that opens a TCP connection of its own

	seccompRetAllow = 0x7fff0000
	seccompRetKill  = 0x80000000 // SECCOMP_RET_KILL_PROCESS
	seccompRetErrno = 0x00050000

	x32SyscallBit = 0x40000000
	afUnix        = 1
)

// ins is one instruction with named jump targets, resolved to offsets by assemble (BPF jumps only forward).
type ins struct {
	code   uint16
	k      uint32
	jt, jf string
	label  string
}

func assemble(prog []ins) []unix.SockFilter {
	at := map[string]int{}
	for i, in := range prog {
		if in.label != "" {
			at[in.label] = i
		}
	}
	out := make([]unix.SockFilter, len(prog))
	for i, in := range prog {
		f := unix.SockFilter{Code: in.code, K: in.k}
		jump := func(label string) uint8 {
			if label == "" {
				return 0
			}
			to, ok := at[label]
			if !ok || to <= i || to-i-1 > 255 {
				panic("seccomp: bad jump to " + label) // a programming error, caught by the first test run
			}
			return uint8(to - i - 1)
		}
		f.Jt, f.Jf = jump(in.jt), jump(in.jf)
		out[i] = f
	}
	return out
}

// socketFilter is the program for the denial d: allow everything except socket(AF_UNIX) when d.unix, socket(AF_INET) and
// socket(AF_INET6) when d.inet (EACCES), and io_uring_setup whenever there is any denial (EPERM: io_uring can open a socket with no
// socket call). It is nil when d asks for nothing. Netlink, packet and Unix socketpairs are never named: interface and route state is
// not network traffic, and an anonymous pair reaches no path.
func socketFilter(d socketDenial) []unix.SockFilter {
	if !d.any() {
		return nil
	}
	prog := []ins{
		{code: bpfLdAbsW, k: seccompArchOffset},
		{code: bpfJeqK, k: nativeAuditArch, jt: "native"},
		{code: bpfRet, k: seccompRetKill},
		{label: "native", code: bpfLdAbsW, k: seccompNrOffset},
		{code: bpfJsetK, k: x32SyscallBit, jf: "numbered"},
		{code: bpfRet, k: seccompRetKill},
		{label: "numbered", code: bpfJeqK, k: unix.SYS_IO_URING_SETUP, jt: "eperm"},
	}
	if d.plainTCP {
		prog = append(prog,
			ins{code: bpfJeqK, k: unix.SYS_SENDTO, jt: "flags3"},
			ins{code: bpfJeqK, k: unix.SYS_SENDMMSG, jt: "flags3"},
			ins{code: bpfJeqK, k: unix.SYS_SENDMSG, jt: "flags2"})
	}
	prog = append(prog,
		ins{code: bpfJeqK, k: unix.SYS_SOCKET, jf: "allow"},
		ins{code: bpfLdAbsW, k: seccompArg0Offset})
	prog = append(prog, familyChecks(d.families())...)
	if d.plainTCP {
		prog = append(prog, plainTCPChecks(d.tcpOnly)...)
	}
	return assemble(append(prog,
		ins{label: "eacces", code: bpfRet, k: seccompRetErrno | uint32(unix.EACCES)},
		ins{label: "eperm", code: bpfRet, k: seccompRetErrno | uint32(unix.EPERM)},
		ins{label: "allow", code: bpfRet, k: seccompRetAllow},
	))
}

// plainTCPChecks lets an IP stream socket be TCP and nothing else, and refuses a send that opens a connection (fast open), which older kernels do not
// show to Landlock. MPTCP reaches a TCP server and Landlock's port rule does not see it (measured on kernel 7.0). The errors are those
// of a kernel without the feature, so a program falls back to plain TCP. With tcpOnly every IP socket that is not a stream is refused.
func plainTCPChecks(tcpOnly bool) []ins {
	other := "allow"
	if tcpOnly {
		other = "eacces"
	}
	arg := func(n uint32) uint32 { return seccompArg0Offset + n*seccompArgSize }
	return []ins{
		{label: "ip", code: bpfLdAbsW, k: arg(1)},
		{code: bpfAndK, k: sockTypeMask},
		{code: bpfJeqK, k: unix.SOCK_STREAM, jf: other},
		{code: bpfLdAbsW, k: arg(2)},
		{code: bpfJeqK, k: 0, jt: "allow"},
		{code: bpfJeqK, k: unix.IPPROTO_TCP, jt: "allow"},
		{code: bpfRet, k: seccompRetErrno | uint32(unix.EPROTONOSUPPORT)},
		{label: "flags3", code: bpfLdAbsW, k: arg(3)},
		{code: bpfJsetK, k: unix.MSG_FASTOPEN, jt: "fastopen", jf: "allow"},
		{label: "flags2", code: bpfLdAbsW, k: arg(2)},
		{code: bpfJsetK, k: unix.MSG_FASTOPEN, jt: "fastopen", jf: "allow"},
		{label: "fastopen", code: bpfRet, k: seccompRetErrno | uint32(unix.EOPNOTSUPP)},
	}
}

// familyCheck is a socket family and where the filter goes on for it.
type familyCheck struct {
	family uint32
	then   string
}

// families lists the socket families d refuses or looks at further.
func (d socketDenial) families() []familyCheck {
	var out []familyCheck
	if d.unix {
		out = append(out, familyCheck{afUnix, "eacces"})
	}
	switch {
	case d.inet:
		out = append(out, familyCheck{unix.AF_INET, "eacces"}, familyCheck{unix.AF_INET6, "eacces"})
	case d.plainTCP:
		out = append(out, familyCheck{afSMC, "eacces"}, familyCheck{unix.AF_INET, "ip"}, familyCheck{unix.AF_INET6, "ip"})
	}
	return out
}

// familyChecks compares socket's first argument with each family in turn: a match goes where its check says, the last miss to the allow.
func familyChecks(families []familyCheck) []ins {
	out := make([]ins, len(families))
	for i, f := range families {
		out[i] = ins{code: bpfJeqK, k: f.family, jt: f.then}
		if i == len(families)-1 {
			out[i].jf = "allow"
		}
	}
	return out
}

// applySocketDeny installs the filter for d on the calling thread, which must be the thread that then execs the real command (the runner
// pins it), and the filter stays across exec. It needs no privilege once no_new_privs is set. A denial that asks for nothing installs nothing.
//
// It goes through prctl(PR_SET_SECCOMP), not the seccomp(2) syscall, on purpose: the service's own systemd unit allows
// `@system-service` and the three Landlock calls, and systemd keeps seccomp(2) in a group (@sandbox) the unit does not list, so under
// the real unit seccomp(2) answers "operation not permitted" while prctl is allowed. A container has no such filter, which is how the
// first version passed every test and still failed on vertex (2026-11-06). The cost is that the filter covers one thread, not all
// (no TSYNC), which is enough because the runner execs from this thread and exec replaces the process.
func applySocketDeny(d socketDenial) error {
	prog := socketFilter(d)
	if len(prog) == 0 {
		return nil
	}
	runtime.LockOSThread() // never unlocked: the process is about to be replaced by exec
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("seccomp: set no_new_privs: %w", err)
	}
	fprog := unix.SockFprog{Len: uint16(len(prog)), Filter: &prog[0]}
	err := unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&fprog)), 0, 0)
	runtime.KeepAlive(prog)
	if err != nil {
		return fmt.Errorf("seccomp: install the socket filter: %w", err)
	}
	return nil
}

func socketDenySupported() bool { return true }

func init() { applySocketDenial = applySocketDeny }
