package app

import (
	"reflect"
	"testing"

	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

func TestNetworkPolicy_ShippedDefaultsOnlyWhenNothingIsSaved(t *testing.T) {
	mgr, _ := newTestDataManager(t)
	save := func(g *models.AgentGuardrailsConfig) {
		t.Helper()
		if err := mgr.Settings().Update(func(s *models.UserSettings) error { s.Guardrails = g; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	save(nil)
	if got, want := networkPolicy(mgr), tools.GetDefaultGuardrails().Network; !reflect.DeepEqual(got, want) {
		t.Errorf("nothing saved: %+v, want the defaults %+v", got, want)
	}
	// What the owner saved is used as it is: a switch that is off stays off, and no default is mixed in.
	save(&models.AgentGuardrailsConfig{Network: models.NetworkGuardrailsConfig{Enabled: true, AllowLanAccess: true}})
	if got := networkPolicy(mgr); !got.Enabled || !got.AllowLanAccess || got.AllowInternetAccess || len(got.BlockedIPs) != 0 {
		t.Errorf("saved: %+v", got)
	}
	save(&models.AgentGuardrailsConfig{})
	if got := networkPolicy(mgr); got.Enabled {
		t.Errorf("a saved section with the network off: %+v", got)
	}
}
