package app

import (
	"context"

	"llm-proxy/internal/core/tools/disktool"
	"llm-proxy/internal/platform/metrics"
)

// initDiskTool gives the assistant disk_usage: how full each mounted volume is, read when the tool is called and never on a poll. No tool
// registry, nothing to wire.
func (c *Container) initDiskTool(s *AppServices) {
	registry := localRegistry(s.toolProvider)
	if registry == nil {
		return
	}
	registry.Use(disktool.Module(func(ctx context.Context) (metrics.VolumeTable, error) {
		return metrics.ReadVolumes(ctx, metrics.SystemVolumes{})
	}))
}
