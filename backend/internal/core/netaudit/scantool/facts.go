package scantool

import (
	"context"
	"net/netip"
	"strings"

	"llm-proxy/internal/core/netaudit"
	"llm-proxy/models"
)

// factsOf is what a chat scan leaves for the owner's next steps (ADR-0095): the devices that answered by address with the program's own
// words about them, their open ports and the ports a check found something on, and the scan's mode and targets when every target was an
// address or a block. A device's own text never goes in.
func factsOf(mode netaudit.Mode, targets []string, view scanView) models.StepFacts {
	var f models.StepFacts
	for _, h := range view.Hosts {
		if h.Unscanned {
			continue
		}
		f.Devices = append(f.Devices, models.StepDevice{Address: h.Addr, Standing: models.DeviceStanding(h.Device), Class: h.Kind})
		for _, p := range h.Ports {
			f.Ports = append(f.Ports, models.StepPort{Address: h.Addr, Port: p.Port})
		}
	}
	for _, finding := range view.Findings {
		if _, err := netip.ParseAddr(finding.Device); err == nil && finding.Port > 0 {
			f.Ports = append(f.Ports, models.StepPort{Address: finding.Device, Port: finding.Port})
		}
	}
	if scope, ok := scopeOf(targets); ok {
		f.Scan = &models.StepScan{Mode: string(mode), Scope: scope, ServicesRead: mode != netaudit.ModeDiscover && mode != netaudit.ModePorts}
	}
	return f
}

// withFacts adds the facts to an attended chat scan's text. An audit (its own settings) has nobody to offer next steps to.
func withFacts(ctx context.Context, text string, facts models.StepFacts) any {
	if _, audit := models.ScanSettingsFrom(ctx); audit {
		return text
	}
	return models.WithFacts(ctx, text, facts)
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
