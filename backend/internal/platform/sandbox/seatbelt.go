package sandbox

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The Seatbelt profile of a macOS child (ADR-0186). This file only writes the profile's text, on every OS, so it is tested everywhere; seatbelt_darwin.go
// applies it.

// seatbeltSpec is what one child is allowed. Paths must be real paths: Seatbelt compares what a file resolves to, and /tmp, /var and /etc
// are links on macOS.
type seatbeltSpec struct {
	read  []string // files and folders (with all below them) the child may read and execute
	write []string // the same, and it may change them
	// network lets the child use IP sockets, and with it the system's name lookup.
	network     bool
	unixSockets bool
	ports       PortLimit // where the child may connect, with network
}

// seatbeltProfile is a rendered profile: its text and the parameters the text names. A path travels only as a parameter, never in the text,
// so no folder name can add a rule.
type seatbeltProfile struct {
	Text   string   `json:"text"`
	Params []string `json:"params"` // KEY=value
}

// seatbeltBase is what every child gets. Everything not named is refused: files, the network, other programs' services (which is what
// keeps a child from asking launchd or an app to act for it) and signals.
//   - file-read-metadata: a child may see that a file exists, as Landlock also lets it; its content and a folder's list stay refused.
//   - process-info and sysctl kern.proc: the list of the user's programs, their arguments and their environment. Refusing them takes both rules:
//     "deny default" does not cover process-info, and either rule alone leaves kern.procargs2 readable.
//   - /mp- and /psm_: the names python's multiprocessing gives its own semaphores and shared memory.
//   - notification center, opendirectoryd, dirhelper: user names, time zone changes and the per-user temp folder's name, which libc asks for.
const seatbeltBase = `(version 1)
(deny default)
(allow process-fork)
(allow signal (target same-sandbox))
(deny process-info*)
(allow process-info* (target same-sandbox))
(allow file-read-metadata)
(allow file-read-data (literal "/"))
(allow file-read* (literal "/dev/zero") (literal "/dev/random") (literal "/dev/urandom") (literal "/dev/autofs_nowait") (subpath "/dev/fd"))
(allow file-read* file-write-data file-ioctl (literal "/dev/null") (literal "/dev/dtracehelper"))
(allow file-write-data (literal "/dev/stdout") (literal "/dev/stderr") (subpath "/dev/fd"))
(allow sysctl-read)
(deny sysctl-read (sysctl-name-prefix "kern.proc"))
(allow ipc-posix-sem (ipc-posix-name-prefix "/mp-"))
(allow ipc-posix-shm* (ipc-posix-name-prefix "/psm_"))
(allow ipc-posix-shm-read-data (ipc-posix-name "apple.shm.notification_center"))
(allow mach-lookup
  (global-name "com.apple.system.notification_center")
  (global-name "com.apple.system.opendirectoryd.libinfo")
  (global-name "com.apple.system.opendirectoryd.membership")
  (global-name "com.apple.bsd.dirhelper"))
`

// seatbeltNetwork lets a child use IP. The resolver is reached over a Unix socket of its own, and certificates are checked by a system service; neither
// is a way to another program. com.apple.trustd is left out on purpose: others measured that Go's certificate check fails when it is allowed beside the agent.
const seatbeltNetwork = `(allow system-socket)
(allow network-outbound (remote ip "*:*"))
(allow network-bind network-inbound (local ip "*:*"))
(allow network-outbound (literal "/private/var/run/mDNSResponder"))
(allow mach-lookup (global-name "com.apple.trustd.agent"))
`

// seatbeltProxyOnly is seatbeltNetwork for a child that may use the egress proxy only: one TCP port of this computer ("ip" would let a datagram through as well), no name lookup of its own (it would
// leave the computer), and still a server of its own.
const seatbeltProxyOnly = `(allow system-socket)
(allow network-outbound (remote tcp "localhost:%d"))
(allow network-bind network-inbound (local ip "*:*"))
(allow mach-lookup (global-name "com.apple.trustd.agent"))
`

// networkRules are the rules of a child with its network on. The last rule that matches decides, so the refused port comes last.
func (s seatbeltSpec) networkRules() string {
	switch {
	case s.ports.Only > 0:
		return fmt.Sprintf(seatbeltProxyOnly, s.ports.Only)
	case s.ports.Except > 0:
		return seatbeltNetwork + fmt.Sprintf("(deny network-outbound (remote tcp \"*:%d\"))\n", s.ports.Except)
	}
	return seatbeltNetwork
}

const seatbeltUnixSockets = `(allow system-socket)
(allow network-outbound (remote unix-socket))
(allow network-bind network-inbound (local unix-socket))
`

// render writes the profile of s.
func (s seatbeltSpec) render() (seatbeltProfile, error) {
	var b strings.Builder
	var p seatbeltProfile
	b.WriteString(seatbeltBase)
	filters := func(paths []string) (string, error) {
		var f strings.Builder
		for _, path := range paths {
			if path == "/" || !strings.HasPrefix(path, "/") || strings.ContainsRune(path, 0) {
				return "", fmt.Errorf("seatbelt: refusing to grant %q", path)
			}
			key := "P" + strconv.Itoa(len(p.Params))
			p.Params = append(p.Params, key+"="+path)
			f.WriteString(` (subpath (param "` + key + `"))`)
		}
		return f.String(), nil
	}
	read, err := filters(uniq(s.read))
	if err != nil {
		return p, err
	}
	write, err := filters(uniq(s.write))
	if err != nil {
		return p, err
	}
	if all := read + write; all != "" {
		b.WriteString("(allow file-read* file-map-executable process-exec*" + all + ")\n")
	}
	if write != "" {
		b.WriteString("(allow file-write*" + write + ")\n")
	}
	if s.network {
		b.WriteString(s.networkRules())
	}
	if s.unixSockets {
		b.WriteString(seatbeltUnixSockets)
	}
	p.Text = b.String()
	return p, nil
}

func uniq(paths []string) []string {
	out := slices.Clone(paths)
	slices.Sort(out)
	return slices.Compact(out)
}

// encode and decodeSeatbeltProfile carry a profile from the service to its runner.
func (p seatbeltProfile) encode() (string, error) {
	b, err := json.Marshal(p)
	return string(b), err
}

func decodeSeatbeltProfile(s string) (seatbeltProfile, error) {
	var p seatbeltProfile
	if err := json.Unmarshal([]byte(s), &p); err != nil {
		return p, fmt.Errorf("seatbelt: read the profile: %w", err)
	}
	if !strings.HasPrefix(p.Text, seatbeltBase) {
		return p, fmt.Errorf("seatbelt: the profile is not one this program wrote")
	}
	return p, nil
}

// args are sandbox-exec's own arguments for the profile, before the program it starts.
func (p seatbeltProfile) args() []string {
	out := []string{"-p", p.Text}
	for _, kv := range p.Params {
		out = append(out, "-D", kv)
	}
	return out
}
