package app

import (
	"context"

	"llm-proxy/internal/core/tools/processtool"
	"llm-proxy/internal/platform/metrics"
)

// initProcessTool gives the assistant top_processes: what is using this computer's CPU and memory, read from the process table when the
// tool is called and never on a poll. No tool registry, nothing to wire.
func (c *Container) initProcessTool(s *AppServices) {
	registry := localRegistry(s.toolProvider)
	if registry == nil {
		return
	}
	source := metrics.NewProcessSource()
	registry.Use(processtool.Module(func(ctx context.Context) (metrics.ProcessTable, error) {
		return metrics.ReadProcessTable(ctx, source, metrics.ProcessWindow)
	}))
}
