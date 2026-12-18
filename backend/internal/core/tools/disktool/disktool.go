// Package disktool gives the assistant the disk_usage tool: how full each mounted volume of this computer is. It reads the mount list and each
// volume's size counters and nothing else (no file or folder name), and changes nothing. Unlike top_processes it is also offered in an unattended
// run, because an alert on a full disk is an automation that runs without the owner (Feature Builder rung 1); the answer names mount points only,
// which the connector chat does not get.
package disktool

import (
	"context"
	"encoding/json"
	"fmt"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/internal/platform/metrics"
	"llm-proxy/models"
)

// fix is what the capabilities tool tells the owner while the tool is hidden.
const fix = "Seeing how full the disks are works in your own chat and in automations (not in a connector chat)."

// Reader takes one reading of the mounted volumes: metrics.ReadVolumes over this computer.
type Reader func(ctx context.Context) (metrics.VolumeTable, error)

// Module builds the tool module.
func Module(read Reader) toolregistry.Module {
	return toolregistry.Module{
		Handlers: map[string]toolregistry.ToolHandler{
			models.ToolDiskUsage: toolregistry.Handle(func(ctx context.Context, _ struct{}) (any, error) { return answer(ctx, read) }),
		},
		Available: func(ctx context.Context) bool { return models.OriginConnector(ctx) == "" },
		Fix:       fix,
	}
}

type listing struct {
	Volumes []metrics.VolumeUse `json:"volumes"`
}

func answer(ctx context.Context, read Reader) (string, error) {
	table, err := read(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to read the disks of this computer: %w", err)
	}
	if len(table.Volumes) == 0 {
		return header(table, 0) + " no volume could be read, so nothing is known about the disks.", nil
	}
	text := func(n int) (string, error) {
		body, err := json.Marshal(listing{Volumes: table.Volumes[:min(n, len(table.Volumes))]})
		if err != nil {
			return "", fmt.Errorf("failed to encode the volume list: %w", err)
		}
		return header(table, n) + "\n" + prompts.FenceData(string(body), prompts.SourceHost), nil
	}
	n, err := proxy.FitCount(len(table.Volumes), proxy.ResultCap(ctx), text)
	if err != nil {
		return "", err
	}
	return text(n)
}

// header is fixed wording and numbers only: no mount name reaches it.
func header(t metrics.VolumeTable, n int) string {
	h := "disk_usage: the mounted volumes of this computer, fullest first. used_percent is the percent of the volume that is in use (what an ordinary account cannot use counts as used); sizes are GB."
	if n > 0 {
		h += fmt.Sprintf(" %d listed.", min(n, len(t.Volumes)))
	}
	if left := t.Left + max(0, len(t.Volumes)-n); n > 0 && left > 0 {
		h += fmt.Sprintf(" %d more volumes were left out.", left)
	}
	if t.Unreadable > 0 {
		h += fmt.Sprintf(" %d could not be read.", t.Unreadable)
	}
	return h
}
