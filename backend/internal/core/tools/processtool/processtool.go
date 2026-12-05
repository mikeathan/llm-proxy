// Package processtool gives the assistant the top_processes tool: what is using this computer's CPU and memory now, the whole computer and the
// processes that use the most of each. It reads and changes nothing else, and keeps each process by its short name only, never its command
// line (arguments carry keys and tokens). It is offered in the owner's own attended chat only, like host_check (G4 of the Feature Builder
// design): the answer names the programs running on this computer.
package processtool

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

// maxListed bounds each list sent to the model; fewer are sent when the chat keeps less, and the count left out is stated.
const maxListed = 10

// fix is what the capabilities tool tells the owner while the tool is hidden.
const fix = "Seeing what uses CPU and memory works in your own chat (not in an unattended run or a connector chat)."

// Reader takes one reading of the process table: metrics.ReadProcessTable over this computer.
type Reader func(ctx context.Context) (metrics.ProcessTable, error)

// Module builds the tool module.
func Module(read Reader) toolregistry.Module {
	return toolregistry.Module{
		Handlers: map[string]toolregistry.ToolHandler{
			models.ToolTopProcesses: toolregistry.Handle(func(ctx context.Context, _ struct{}) (any, error) { return answer(ctx, read) }),
		},
		Available: func(ctx context.Context) bool {
			return !models.IsUnattendedRun(ctx) && models.OriginConnector(ctx) == ""
		},
		Fix: fix,
	}
}

type listing struct {
	Machine  metrics.MachineUse   `json:"machine"`
	ByMemory []metrics.ProcessUse `json:"most_memory"`
	ByCPU    []metrics.ProcessUse `json:"most_cpu"`
	// ByProgram adds the processes that share a name: the answer to "which program uses the most", which one process of a browser's many never gives.
	ByProgram []metrics.ProgramUse `json:"most_memory_by_program"`
}

func answer(ctx context.Context, read Reader) (string, error) {
	table, err := read(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to read what is running on this computer: %w", err)
	}
	byMemory := metrics.TopBy(table.Processes, maxListed, func(p metrics.ProcessUse) float64 { return p.MemoryMB })
	byCPU := metrics.TopBy(table.Processes, maxListed, func(p metrics.ProcessUse) float64 { return p.CPUPercent })
	programs := metrics.ByProgram(table.Processes)
	programs = programs[:min(maxListed, len(programs))]
	text := func(n int) (string, error) {
		body, err := json.Marshal(listing{Machine: table.Machine, ByMemory: byMemory[:min(n, len(byMemory))], ByCPU: byCPU[:min(n, len(byCPU))],
			ByProgram: programs[:min(n, len(programs))]})
		if err != nil {
			return "", fmt.Errorf("failed to encode the process list: %w", err)
		}
		return header(table, n) + "\n" + prompts.FenceData(string(body), prompts.SourceHost), nil
	}
	n, err := proxy.FitCount(max(len(byMemory), len(byCPU), len(programs)), proxy.ResultCap(ctx), text)
	if err != nil {
		return "", err
	}
	return text(n)
}

// header is fixed wording and numbers only: no process name reaches it.
func header(t metrics.ProcessTable, n int) string {
	h := fmt.Sprintf("top_processes: this computer now, measured over %s. %d processes were read; the %d using the most memory and the %d using the most CPU are listed. "+
		"Memory is resident memory in MB; a process's CPU is percent of one core (over 100 means more than one core), the machine's is percent of all %d cores. "+
		"most_memory_by_program adds processes by name (the same name is one program, and shared memory is counted more than once, so a total can read high).",
		metrics.ProcessWindow, len(t.Processes), min(n, len(t.Processes)), min(n, len(t.Processes)), t.Machine.Cores)
	if t.Unreadable > 0 {
		h += fmt.Sprintf(" %d more could not be read (they ended, or this service may not read them).", t.Unreadable)
	}
	return h
}
