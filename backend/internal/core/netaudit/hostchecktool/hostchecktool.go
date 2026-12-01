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
			models.ToolHostCheck: toolregistry.Handle(func(ctx context.Context, _ struct{}) (any, error) { return answer(ctx, check) }),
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

func answer(ctx context.Context, check Checker) (string, error) {
	look, err := check(ctx)
	if errors.Is(err, netaudit.ErrNoHostBaseline) {
		return "host_check: the audit has taken no first look at this computer yet, so there is nothing to compare it with. Nothing was checked. The next audit run takes the first look.", nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to check this computer: %w", err)
	}
	shown, more := cut(look.Findings)
	body, err := json.MarshalIndent(struct {
		Findings []listed `json:"findings"`
		More     int      `json:"more"`
	}{shown, more}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to encode the check of this computer: %w", err)
	}
	return header(look, more) + "\n" + prompts.FenceData(string(body), prompts.SourceHost), nil
}

// cut keeps the worst findings first and states how many were left out.
func cut(all []netaudit.Finding) ([]listed, int) {
	order := []string{netaudit.SeverityCritical, netaudit.SeverityHigh, netaudit.SeverityMedium, netaudit.SeverityLow, netaudit.SeverityInfo}
	var out []listed
	for _, sev := range order {
		for _, f := range all {
			if strings.EqualFold(f.Severity, sev) {
				out = append(out, listed{Check: titleOr(f), Severity: f.Severity, Port: f.Port, Proto: f.Proto, Version: f.Version, Evidence: f.Evidence, Details: f.Details})
			}
		}
	}
	if len(out) > maxListed {
		return out[:maxListed], len(out) - maxListed
	}
	return out, 0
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
