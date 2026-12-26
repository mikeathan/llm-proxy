package netaudit

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"llm-proxy/models"
)

// DeepBudget is the longest a deep check of one device may take: the engine's per-device limit and its script allowance,
// with a little margin. The check runs under this deadline whatever the engine does.
const DeepBudget = 6 * time.Minute

// MaxDeepPorts is the most ports one deep check looks at, so a device that shows many open ports cannot make it long.
const MaxDeepPorts = 16

var (
	// ErrBadDevice means the deep check was asked for something that is not one IPv4 address.
	ErrBadDevice = errors.New("a deep check is of one device, named by its IPv4 address")
	// ErrNoPorts means there is nothing to look at: the device has no open port to check.
	ErrNoPorts = errors.New("there is no open port to check on this device")
)

// DeepScan runs the deep check (ModeDeep) on one device and the ports given, and returns the deep findings. It is the only
// way to run an intrusive mode (Constitution II.3, "Intrusive runs"): the ordinary Scan refuses them.
//
// It refuses before the network is touched when the run is unattended, the device is not one IPv4 address, there are no
// ports or too many, the device is outside the scan scope right now, another scan is running, or nmap cannot be used (the
// limited engine never stands in: it cannot do this). There is no sweep: the device is known, and it is the only thing
// touched. Findings are the deep checks only; open ports and the nightly checks belong to the audit's own scan.
func (s *Service) DeepScan(ctx context.Context, device string, ports []int) (Result, error) {
	scan, err := s.prepareDeep(ctx, device, ports)
	if err != nil {
		return Result{}, err
	}
	res, err := s.runOne(ctx, scan)
	if err != nil {
		return Result{}, err
	}
	res.Findings = DeepFindingsOf(res.Hosts)
	s.refineTLS(ctx, scan.Targets[0], &res)
	return res, nil
}

// runOne runs an authorised intrusive scan of one device, alone and under its own deadline.
func (s *Service) runOne(ctx context.Context, scan ScanRequest) (Result, error) {
	if !s.running.TryLock() {
		return Result{}, ErrScanBusy
	}
	defer s.running.Unlock()

	if unavailable := s.primary.Available(ctx); unavailable != nil || !s.primary.Supports(scan.Mode) {
		if unavailable == nil {
			unavailable = fmt.Errorf("%s does not support this check", s.primary.Name())
		}
		return Result{}, fmt.Errorf("%w: %v", ErrNmapRequired, unavailable)
	}
	runCtx, cancel := context.WithTimeout(ctx, scan.Timeout)
	defer cancel()
	res, err := s.primary.Scan(runCtx, scan)
	if err != nil {
		return Result{}, err
	}
	res.Engine = s.primary.Name()
	return res, nil
}

// SSHLoginScan asks the SSH ports of one device which login methods they allow (ADR-0194). It runs ssh-auth-methods and nothing
// else, and is the one intrusive script an audit may run without the operator present, while they have switched the nightly check on;
// the caller (SSHLogins) holds that switch and the once-a-day limit. The device must be inside the scan scope.
func (s *Service) SSHLoginScan(ctx context.Context, device string, ports []int) (Result, error) {
	scan, err := s.prepareOne(ctx, device, ports, ModeSSHLogin)
	if err != nil {
		return Result{}, err
	}
	return s.runOne(ctx, scan)
}

// prepareDeep validates a deep check and authorises its device; nothing has touched the network yet.
func (s *Service) prepareDeep(ctx context.Context, device string, ports []int) (ScanRequest, error) {
	if models.IsUnattendedRun(ctx) {
		return ScanRequest{}, fmt.Errorf("%w: a deep check is started by the operator, never by a scheduled run", ErrIntrusiveRefused)
	}
	return s.prepareOne(ctx, device, ports, ModeDeep)
}

// prepareOne validates an intrusive scan of one device and authorises it.
func (s *Service) prepareOne(ctx context.Context, device string, ports []int, mode Mode) (ScanRequest, error) {
	addr, err := netip.ParseAddr(strings.TrimSpace(device))
	if err != nil || !addr.Is4() {
		return ScanRequest{}, ErrBadDevice
	}
	portList, err := deepPortList(ports)
	if err != nil {
		return ScanRequest{}, err
	}
	addrs, err := s.authorizer.Authorize(ctx, []string{addr.String()})
	if err != nil {
		return ScanRequest{}, err
	}
	if len(addrs) != 1 || addrs[0] != addr {
		return ScanRequest{}, ErrBadDevice
	}
	scan := ScanRequest{Targets: addrs, Mode: mode, Ports: portList, Timeout: DeepBudget}
	if s.deviceTimeout != nil {
		scan.HostTimeout = s.deviceTimeout()
	}
	return scan, nil
}

// deepPortList checks the ports and writes them as the comma list nmap takes, sorted and without repeats.
func deepPortList(ports []int) (string, error) {
	if len(ports) == 0 {
		return "", ErrNoPorts
	}
	clean := slices.Clone(ports)
	slices.Sort(clean)
	clean = slices.Compact(clean)
	if len(clean) > MaxDeepPorts {
		return "", fmt.Errorf("%w: at most %d ports at a time", ErrBadPorts, MaxDeepPorts)
	}
	parts := make([]string, len(clean))
	for i, p := range clean {
		if p < 1 || p > maxPort {
			return "", fmt.Errorf("%w: %d is outside 1-%d", ErrBadPorts, p, maxPort)
		}
		parts[i] = strconv.Itoa(p)
	}
	return strings.Join(parts, ","), nil
}
