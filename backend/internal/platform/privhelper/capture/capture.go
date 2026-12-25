// Package capture holds the packet readers the privileged helper runs as its own binary: the look at this computer's own traffic (capture_host,
// Constitution I.13) and the Wi-Fi frames a USB adapter hears (radio_listen, Constitution I.16). Each listens on one interface for a short window
// under the file jail with the one capability its class holds, keeps the first bytes of each frame, parses no frame, sends nothing, never turns
// on promiscuous mode and stops at the window or a limit. The unprivileged service decodes the records. The logic is portable and tested
// anywhere; the Linux file only opens, filters and binds the socket.
package capture

import (
	"errors"
	"regexp"
)

// Source is where frames come from.
type Source interface {
	// Next returns the next frame, cut to what the source keeps, or nil when nothing arrived within the poll interval. An error ends the window.
	Next() ([]byte, error)
	// Stats returns the socket's own counters: frames that passed the filter and frames the kernel dropped.
	Stats() (seen, dropped uint32)
	Close() error
}

// ifacePattern is a Linux interface name: at most 15 characters, none a slash or a space. The catalogue checks the same rule; the program
// checks it again because it is the one that opens the socket.
var ifacePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,14}$`)

// ValidInterface reports whether name is an interface name this program will open.
func ValidInterface(name string) bool { return ifacePattern.MatchString(name) }

// errNotOpened marks an expected failure to open: Open's returned stop says why.
var errNotOpened = errors.New("the capture could not start")
