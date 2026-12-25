package toolregistry

import (
	"testing"

	"llm-proxy/internal/platform/isolation"
	"llm-proxy/models"
)

func TestShellPorts(t *testing.T) {
	const own, proxy = 4001, 4002
	if got := shellPorts(models.HostSandboxingConfig{EgressProxy: proxy}, own); got != (isolation.PortLimit{Except: own}) {
		t.Errorf("by default a shell is refused the service's port only: %+v", got)
	}
	if got := shellPorts(models.HostSandboxingConfig{EgressProxy: proxy, EgressOnly: true}, own); got != (isolation.PortLimit{Only: proxy}) {
		t.Errorf("held to the proxy: %+v", got)
	}
}
