// Package hostchecktool gives the assistant a quick look at the computer the service runs on as the host_check tool. It compares the
// computer with the first look an audit took (open ports, startup files, accounts and the like) and changes nothing: no baseline is
// written, nothing is learned, and the slow pass over the program files is left to the audit and said to be left out. It is offered in
// the owner's own attended chat only (G4 of the Feature Builder design): an unattended run may be steered by text it read, and whoever writes
// to a connector chat is not the owner. The answer names accounts, startup files and ports of this computer.
package hostchecktool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/netaudit"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/models"
)

// maxListed bounds the findings sent to the model; the cut is stated.
const maxListed = 25

// fix is what the capabilities tool tells the owner while the tool is hidden.
const fix = "Checking this computer works in your own chat (not in an unattended run or a connector chat) once a network audit is set up and has taken its first look at this computer."

// Checker takes the quick look: *netaudit.HostWatcher's Check.
type Checker func(ctx context.Context) (netaudit.HostLook, error)

// Module builds the tool module. audits names the network audits of a workspace, resolved on the server for the run's own workspace.
func Module(check Checker, audits func(workspaceID string) []string) toolregistry.Module {
	return toolregistry.Module{
		Handlers: map[string]toolregistry.ToolHandler{
			models.ToolHostCheck: toolregistry.Handle(func(ctx context.Context, _ struct{}) (any, error) {
				text, facts, err := answer(ctx, check)
				if err != nil {
					return nil, err
				}
				return models.WithFacts(ctx, text, facts), nil
			}),
		},
		Available: func(ctx context.Context) bool {
			return !models.IsUnattendedRun(ctx) && models.OriginConnector(ctx) == "" && len(audits(models.GetWorkspaceID(ctx))) > 0
		},
		Fix: fix,
	}
}

type listed struct {
	Check    string                 `json:"check"`
	Severity string                 `json:"severity"`
	Port     int                    `json:"port,omitempty"`
	Proto    string                 `json:"proto,omitempty"`
	Version  string                 `json:"version,omitempty"`
	Evidence string                 `json:"evidence,omitempty"`
	Details  []models.FindingDetail `json:"details,omitempty"`
}

// answer is the text the model reads and the findings' checks, for the owner's next steps (ADR-0095).
func answer(ctx context.Context, check Checker) (string, models.StepFacts, error) {
	look, err := check(ctx)
	if errors.Is(err, netaudit.ErrNoHostBaseline) {
		return "host_check: the audit has taken no first look at this computer yet, so there is nothing to compare it with. Nothing was checked. The next audit run takes the first look.", models.StepFacts{}, nil
	}
	if err != nil {
		return "", models.StepFacts{}, fmt.Errorf("failed to check this computer: %w", err)
	}
	// Worst first, at most maxListed, and then only what fits the call's result cap: the agent cuts a longer result in the middle, and
	// every check a next step may name must be one the model read.
	ordered := worstFirst(look.Findings)
	text := func(n int) (string, error) {
		more := len(look.Findings) - n
		body, err := json.MarshalIndent(struct {
			Findings []listed `json:"findings"`
			More     int      `json:"more"`
		}{listedOf(ordered[:n]), more}, "", "  ")
		if err != nil {
			return "", fmt.Errorf("failed to encode the check of this computer: %w", err)
		}
		return header(look, more) + "\n" + prompts.FenceData(string(body), prompts.SourceHost), nil
	}
	n, err := proxy.FitCount(min(len(ordered), maxListed), proxy.ResultCap(ctx), text)
	if err != nil {
		return "", models.StepFacts{}, err
	}
	out, err := text(n)
	if err != nil {
		return "", models.StepFacts{}, err
	}
	return out, factsOf(ordered[:n]), nil
}

// severityOrder is worst first.
var severityOrder = []string{netaudit.SeverityCritical, netaudit.SeverityHigh, netaudit.SeverityMedium, netaudit.SeverityLow, netaudit.SeverityInfo}

// worstFirst is the findings in severity order.
func worstFirst(all []netaudit.Finding) []netaudit.Finding {
	var out []netaudit.Finding
	for _, sev := range severityOrder {
		for _, f := range all {
			if strings.EqualFold(f.Severity, sev) {
				out = append(out, f)
			}
		}
	}
	return out
}

// factsOf is each listed finding's check id and the program's own title, in the order listed. Evidence, paths and accounts stay out.
func factsOf(listedFindings []netaudit.Finding) models.StepFacts {
	var f models.StepFacts
	for _, finding := range listedFindings {
		f.Checks = append(f.Checks, models.StepCheck{ID: finding.Check, Title: titleOr(finding)})
	}
	return f
}

// listedOf is each finding as the model sees it.
func listedOf(fs []netaudit.Finding) []listed {
	out := make([]listed, len(fs))
	for i, f := range fs {
		out[i] = listed{Check: titleOr(f), Severity: f.Severity, Port: f.Port, Proto: f.Proto, Version: f.Version, Evidence: f.Evidence, Details: f.Details}
	}
	return out
}

func titleOr(f netaudit.Finding) string {
	if t := netaudit.CheckTitle(f.Check); t != "" {
		return t
	}
	return f.Check
}

// header is fixed wording and numbers only: nothing the computer wrote can reach it. It always lists what was left out, so an empty
// list is never read as an all-clear.
func header(look netaudit.HostLook, more int) string {
	h := "host_check: a quick look at this computer, compared with the first look an audit took. It changed nothing, and it is not the audit."
	switch n := len(look.Findings); n {
	case 0:
		h += " Nothing differs in what was checked."
	case 1:
		h += " 1 finding."
	default:
		h += fmt.Sprintf(" %d findings (worst first).", n)
	}
	if more > 0 {
		h += fmt.Sprintf(" %d more are left out of the list.", more)
	}
	if look.IntegritySkipped {
		h += " The program files were not checked (that pass is slow and belongs to the audit)."
	}
	if look.PortsUnchecked {
		h += " The open ports were not checked (they could not be listed, or the audit never recorded a starting point for them)."
	}
	if look.PrivilegeUnchecked {
		h += " The accounts, admin groups and kernel modules were not checked (that needs Linux files this computer does not have)."
	}
	if look.PrivilegeNoStart {
		h += " The accounts, admin groups, kernel modules or raised-rights programs have no stored starting point, so they were not compared (an audit run records it)."
	}
	if look.Unreadable > 0 {
		h += fmt.Sprintf(" %d watched locations could not be read by the account the service runs as.", look.Unreadable)
	}
	return h
}
