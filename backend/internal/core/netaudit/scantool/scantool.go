// Package scantool exposes the network scan service to the agent as the network_scan tool. It turns a model's call
// into a Request, runs it through the service, and returns the result as a labelled block of untrusted data.
package scantool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/netaudit"
	"llm-proxy/internal/core/netaudit/findingsview"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/internal/platform/isolation"
	"llm-proxy/internal/platform/scanscope"
	"llm-proxy/models"
)

// Scanner is the part of netaudit.Service the tool uses.
type Scanner interface {
	Scan(ctx context.Context, req netaudit.Request) (netaudit.Result, error)
}

// AckSource lists a workspace's accepted findings. *persistence.WorkspaceManager satisfies it.
type AckSource interface {
	ReadAcks(workspaceID string) ([]models.ScanAck, error)
}

// Deps is what the tool is built from. Scanner is required; the rest are optional.
type Deps struct {
	Scanner Scanner
	// Acks keeps the findings the operator accepted out of what the model is shown.
	Acks AckSource
	// Available hides the tool while it returns false (see netaudit.Readiness.Blocking).
	Available func(context.Context) bool
	// Digest returns the record of the audit's window (netaudit.DigestSource.Digest); the tool adds it after the scan in its own
	// fence, and a run it returns "" for (an ordinary chat) gets the scan alone.
	Digest func(context.Context, *netaudit.CurrentScan, int) string
	// Facts returns the program's own words about the devices the scan found (approved or new, kind), by address.
	Facts func(context.Context, []netaudit.Host) map[string]netaudit.DeviceFact
}

// Module builds the tool module.
func Module(d Deps) toolregistry.Module {
	return toolregistry.Module{
		Handlers: map[string]toolregistry.ToolHandler{
			models.ToolNetworkScan: toolregistry.Handle(func(ctx context.Context, args scanArgs) (any, error) {
				return run(ctx, d, args)
			}),
		},
		Available: d.Available,
	}
}

// targetList reads the targets as an array of strings, or as one comma-separated string — the second form is what
// some models send for a list.
type targetList []string

func (t *targetList) UnmarshalJSON(data []byte) error {
	var list []string
	if err := json.Unmarshal(data, &list); err == nil {
		*t = list
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err != nil {
		return fmt.Errorf("targets must be a list of strings or one comma-separated string")
	}
	for _, part := range strings.Split(single, ",") {
		if part = strings.TrimSpace(part); part != "" {
			*t = append(*t, part)
		}
	}
	return nil
}

type scanArgs struct {
	Targets targetList `json:"targets"`
	Mode    string     `json:"mode"`
	Ports   string     `json:"ports"`
	// Thorough is optional; false is the quick scan.
	Thorough bool `json:"thorough"`
}

func run(ctx context.Context, d Deps, args scanArgs) (any, error) {
	scanner, acks, digest := d.Scanner, d.Acks, d.Digest
	req := netaudit.Request{Targets: args.Targets, Mode: netaudit.Mode(args.Mode), Ports: args.Ports, Thorough: args.Thorough}
	// A network audit has its own settings, kept with the automation: they decide what is scanned and how, and nothing
	// the model passes changes them. A run without settings (an ordinary chat or automation) uses its arguments.
	if cfg, ok := models.ScanSettingsFrom(ctx); ok {
		req = netaudit.RequestFromSettings(cfg)
	}
	req.Unattended = models.IsUnattendedRun(ctx)
	res, err := scanner.Scan(ctx, req)
	if err != nil {
		return nil, explain(err, args.Targets)
	}
	// An automation run builds the observed part of its report from these, not from what the model says it saw.
	if collector := netaudit.CollectorFrom(ctx); collector != nil {
		collector.Add(res)
	}
	shown, hidden := res, 0
	if acks != nil {
		if accepted, err := acks.ReadAcks(models.GetWorkspaceID(ctx)); err == nil {
			shown, hidden = netaudit.HideAccepted(res, accepted, time.Now())
		}
	}
	capChars := resultCap(ctx)
	var facts map[string]netaudit.DeviceFact
	if d.Facts != nil {
		facts = d.Facts(ctx, shown.Hosts)
	}
	text, err := render(req.Mode, scanOutcome{res: shown, facts: facts}, hidden, scanBudget(capChars, digest != nil), len(res.Hosts))
	if err != nil {
		return nil, err
	}
	// The digest gets what the scan left of the cap, so the agent never has to cut the result. The app always wires one; an ordinary
	// chat gets "" from it.
	if digest != nil {
		left := capChars - encodedSize(text) - encodedSize(prompts.FenceScanData("")) - fenceMargin
		if d := digest(ctx, netaudit.CurrentOf(res), left); d != "" {
			text += "\n\n" + prompts.FenceScanData(d)
		}
	}
	return withSteps(ctx, text, nextSteps(req.Mode, req.Targets, viewOf(shown, facts))), nil
}

// withSteps adds the follow-ups for the owner to an attended chat scan's text. An audit (its own settings) and an unattended run have
// nobody to offer them to, and keep the plain text.
func withSteps(ctx context.Context, text string, steps []models.NextStep) any {
	if _, audit := models.ScanSettingsFrom(ctx); audit || models.IsUnattendedRun(ctx) || len(steps) == 0 {
		return text
	}
	return models.StepsResult{Text: text, Steps: steps}
}

// scanOutcome is the scan result the model is shown and the program's own facts about its devices.
type scanOutcome struct {
	res   netaudit.Result
	facts map[string]netaudit.DeviceFact
}

// factsRule tells the model how to read the device words; it is fixed text.
const factsRule = `"device": "known" is one the operator approved, "new" one they have not yet, "unlisted" one not on their device list (nothing is known about it); "kind" is judged from its maker, ports and announcements. Devices the operator named have names on the Network page; you are not given them.`

// fenceMargin covers the separator and the header's own growth when the digest is added.
const fenceMargin = 60

// resultCap is how many characters the agent keeps of this call's result (the turn's cap, or the default).
func resultCap(ctx context.Context) int {
	if n, ok := models.ResultCapFrom(ctx); ok {
		return max(n, proxy.MaxReturnChars)
	}
	return proxy.MaxReturnChars
}

// scanBudget is the share of the cap the scan's own JSON may take: all of it but a third and the fence, kept for the digest when
// there is one.
func scanBudget(capChars int, withDigest bool) int {
	room := capChars - encodedSize(prompts.FenceScanData("")) - 400 // the header line
	if withDigest {
		room -= capChars / 3
	}
	return max(room, 500)
}

// explain turns a refusal that only the operator can fix into ErrToolUnavailable, so the loop stops retrying; every
// other error is model-actionable (a bad target, a bad port list) and stays plain.
func explain(err error, targets []string) error {
	operatorFixable := errors.Is(err, scanscope.ErrScanningOff) || errors.Is(err, netaudit.ErrNmapRequired) ||
		errors.Is(err, isolation.ErrUnconfined) || errors.Is(err, scanscope.ErrOutOfScope) || errors.Is(err, netaudit.ErrProfileOff)
	if !operatorFixable {
		return err
	}
	cause := err
	if blocks, ok := rangeToAdd(err, targets); ok {
		cause = &models.SetupNeeded{Kind: models.SetupScanRange, Targets: blocks, Cause: err}
	}
	return &models.ToolUnavailableError{Reason: err.Error(), Cause: cause}
}

// MaxSetupCards caps how many blocks one refusal offers, so a long target list cannot make a wall of cards.
const MaxSetupCards = 5

// rangeToAdd says whether a refusal is one the owner fixes by adding a scan range, and which blocks. Only blocks the request named
// literally (an address or a block) are offered: a host name resolves to an address the model did not choose, and an offer built from
// it would put text the model wrote behind the owner's button. When a block was refused, only the literal target for that block is
// offered; when scanning is off, every literal target is. What it returns is parsed, so a hostile page cannot make the model's words a
// target.
func rangeToAdd(err error, targets []string) ([]string, bool) {
	var out *scanscope.OutOfScopeError
	switch {
	case errors.As(err, &out):
		return literalBlocks(targets, func(p netip.Prefix) bool { return p == out.Prefix }), true
	case errors.Is(err, scanscope.ErrScanningOff):
		return literalBlocks(targets, func(netip.Prefix) bool { return true }), true
	}
	return nil, false
}

// literalBlocks parses the targets that are a literal address or block, keeps the ones want accepts, and returns them canonical,
// without repeats, at most MaxSetupCards.
func literalBlocks(targets []string, want func(netip.Prefix) bool) []string {
	var blocks []string
	for _, t := range targets {
		prefix, ok := literalBlock(strings.TrimSpace(t))
		if !ok || !want(prefix) || slices.Contains(blocks, prefix.String()) {
			continue
		}
		if blocks = append(blocks, prefix.String()); len(blocks) == MaxSetupCards {
			break
		}
	}
	return blocks
}

func literalBlock(t string) (netip.Prefix, bool) {
	if prefix, err := netip.ParsePrefix(t); err == nil {
		return prefix.Masked(), true
	}
	if addr, err := netip.ParseAddr(t); err == nil {
		addr = addr.Unmap()
		return netip.PrefixFrom(addr, addr.BitLen()), true
	}
	return netip.Prefix{}, false
}

// render writes a short header, the compact view of the result as JSON inside the fenced block, and the rule for reading the
// block. looked is how many addresses were looked at; the view lists only the ones that answered.
func render(mode netaudit.Mode, out scanOutcome, hidden, budget, looked int) (string, error) {
	res := out.res
	view, left := viewOf(res, out.facts).fit(budget)
	body, err := json.Marshal(view)
	if err != nil {
		return "", fmt.Errorf("failed to encode the scan result: %w", err)
	}
	header := fmt.Sprintf("network_scan %s finished with %s: %d device(s) answered of %d address(es) looked at; only the devices that answered are listed, with their open ports. %s", mode, res.Engine, devicesUp(res.Hosts), looked, findingsview.Line(res.Findings))
	if out.facts != nil {
		header += " " + factsRule
	}
	if hidden > 0 {
		header += fmt.Sprintf(" %d finding(s) the operator has accepted are left out.", hidden)
	}
	if left.Hosts > 0 || left.Findings > 0 {
		header += fmt.Sprintf(" To fit the result size %d device(s) and %d check finding(s) are not listed: say that the list is partial and never describe what you were not given.", left.Hosts, left.Findings)
	}
	return header + "\n" + prompts.FenceScanData(string(body)), nil
}

// devicesUp counts the hosts that answered. The count is typed, so the model does not have to count the list, which holds every
// address looked at and shows ports only for the ones that had any.
func devicesUp(hosts []netaudit.Host) int {
	n := 0
	for _, h := range hosts {
		if h.Up {
			n++
		}
	}
	return n
}
