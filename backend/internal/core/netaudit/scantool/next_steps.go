package scantool

import (
	"fmt"
	"net/netip"
	"strings"

	"llm-proxy/internal/core/netaudit"
	"llm-proxy/models"
)

// maxNextSteps is how many follow-ups the owner is offered after one scan.
const maxNextSteps = 3

// nextSteps is what the owner is offered after a chat scan, written from the scan itself in fixed sentences: a closer look at the first
// device the operator has not approved (only after a scan that did not read services), a services scan of the same targets (after one
// that did not), a finding explained (after one that did), and the same scan every night (the assistant drafts it with draft_setup).
// Only addresses, port numbers and the scan mode go in, never a device's own text or a name. A target that is not an address or a
// block (a hostname) leaves out the steps that would repeat it.
func nextSteps(mode netaudit.Mode, targets []string, view scanView) []models.NextStep {
	var steps []models.NextStep
	shallow := mode == netaudit.ModeDiscover || mode == netaudit.ModePorts
	if addr := firstUnapproved(view.Hosts); addr != "" && shallow {
		steps = append(steps, models.NextStep{Label: "Look closer at " + addr, Prompt: "Scan " + addr + " for services and versions."})
	}
	if f, ok := firstFinding(view.Findings); ok && !shallow {
		where := fmt.Sprintf("%s port %d", f.Device, f.Port)
		steps = append(steps, models.NextStep{Label: "Explain " + where, Prompt: "Explain what the scan found on " + where + " and what I can do about it."})
	}
	scope, ok := scopeOf(targets)
	if !ok {
		return steps
	}
	if shallow && len(view.Hosts) > 1 {
		steps = append(steps, models.NextStep{Label: "Scan every device for services", Prompt: "Scan " + scope + " for services and versions."})
	}
	steps = append(steps, models.NextStep{Label: "Run this scan every night", Prompt: fmt.Sprintf("Set up an automation that runs this %s scan of %s every night.", mode, scope)})
	if len(steps) > maxNextSteps {
		steps = steps[:maxNextSteps]
	}
	return steps
}

// firstUnapproved is the first device the operator has not approved, or one not on the device list.
func firstUnapproved(hosts []viewHost) string {
	for _, h := range hosts {
		if !h.Unscanned && (h.Device == deviceNew || h.Device == deviceUnlisted) {
			return h.Addr
		}
	}
	return ""
}

// firstFinding is the first check finding about one device's port.
func firstFinding(findings []netaudit.Finding) (netaudit.Finding, bool) {
	for _, f := range findings {
		if f.Port > 0 && f.Device != "" {
			if _, err := netip.ParseAddr(f.Device); err == nil {
				return f, true
			}
		}
	}
	return netaudit.Finding{}, false
}

// scopeOf writes the targets back in canonical form, or reports false when one is not an address or a block.
func scopeOf(targets []string) (string, bool) {
	if len(targets) == 0 {
		return "", false
	}
	out := make([]string, 0, len(targets))
	for _, t := range targets {
		t = strings.TrimSpace(t)
		if p, err := netip.ParsePrefix(t); err == nil {
			out = append(out, p.Masked().String())
			continue
		}
		a, err := netip.ParseAddr(t)
		if err != nil {
			return "", false
		}
		out = append(out, a.String())
	}
	return strings.Join(out, ", "), true
}
