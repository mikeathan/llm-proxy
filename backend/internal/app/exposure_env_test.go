package app

import (
	"testing"

	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

func envLookup(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func exposureDataMgr(t *testing.T) *storage.DataManager {
	t.Helper()
	dataMgr, err := storage.NewDataManager(seededPaths(t, t.TempDir()))
	if err != nil {
		t.Fatalf("data manager: %v", err)
	}
	return dataMgr
}

func TestApplyExposureEnv_AddsNamesAndProxies(t *testing.T) {
	dataMgr := exposureDataMgr(t)

	err := ApplyExposureEnv(dataMgr, envLookup(map[string]string{
		EnvAllowedHosts:   "Vertex.NodeHerder.win, llm.example.com",
		EnvTrustedProxies: "127.0.0.1 ::1 10.0.0.0/8",
	}))
	if err != nil {
		t.Fatalf("ApplyExposureEnv: %v", err)
	}

	got := dataMgr.System().Get().Server
	if want := []string{"vertex.nodeherder.win", "llm.example.com"}; !equalStrings(got.AllowedHosts, want) {
		t.Errorf("allowed_hosts = %v, want %v", got.AllowedHosts, want)
	}
	if want := []string{"127.0.0.1", "::1", "10.0.0.0/8"}; !equalStrings(got.TrustedProxies, want) {
		t.Errorf("trusted_proxies = %v, want %v", got.TrustedProxies, want)
	}
}

func TestApplyExposureEnv_OnlyAddsAndIsRepeatable(t *testing.T) {
	dataMgr := exposureDataMgr(t)
	if err := dataMgr.System().Update(func(sys *models.SystemConfig) error {
		sys.Server.AllowedHosts = []string{"kept.example.com"}
		sys.Server.TrustedProxies = []string{"192.168.1.5"}
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	env := envLookup(map[string]string{EnvAllowedHosts: "llm.example.com", EnvTrustedProxies: "127.0.0.1"})

	for i := 0; i < 2; i++ {
		if err := ApplyExposureEnv(dataMgr, env); err != nil {
			t.Fatalf("ApplyExposureEnv #%d: %v", i, err)
		}
	}

	got := dataMgr.System().Get().Server
	if want := []string{"kept.example.com", "llm.example.com"}; !equalStrings(got.AllowedHosts, want) {
		t.Errorf("allowed_hosts = %v, want %v", got.AllowedHosts, want)
	}
	if want := []string{"192.168.1.5", "127.0.0.1"}; !equalStrings(got.TrustedProxies, want) {
		t.Errorf("trusted_proxies = %v, want %v", got.TrustedProxies, want)
	}
}

func TestApplyExposureEnv_SkipsInvalidEntries(t *testing.T) {
	dataMgr := exposureDataMgr(t)

	err := ApplyExposureEnv(dataMgr, envLookup(map[string]string{
		EnvAllowedHosts:   "https://llm.example.com, *.example.com, 192.168.1.9, ok.example.com",
		EnvTrustedProxies: "not-an-address, 127.0.0.1",
	}))
	if err != nil {
		t.Fatalf("ApplyExposureEnv: %v", err)
	}

	got := dataMgr.System().Get().Server
	if want := []string{"ok.example.com"}; !equalStrings(got.AllowedHosts, want) {
		t.Errorf("allowed_hosts = %v, want %v", got.AllowedHosts, want)
	}
	if want := []string{"127.0.0.1"}; !equalStrings(got.TrustedProxies, want) {
		t.Errorf("trusted_proxies = %v, want %v", got.TrustedProxies, want)
	}
}

// A webhook's public name must reach /api/v1/webhooks/ and nothing else; the UI refuses it, so the environment must too.
func TestApplyExposureEnv_RefusesAWebhookHost(t *testing.T) {
	dataMgr := exposureDataMgr(t)
	if err := dataMgr.Registry().Update(func(reg *models.RegistryData) error {
		reg.Communication.Connectors = map[string]models.ConnectorConfig{"hook": {WebhookURL: "https://hooks.example.com/api/v1/webhooks/x"}}
		return nil
	}); err != nil {
		t.Fatalf("seed registry: %v", err)
	}

	if err := ApplyExposureEnv(dataMgr, envLookup(map[string]string{EnvAllowedHosts: "hooks.example.com, llm.example.com"})); err != nil {
		t.Fatalf("ApplyExposureEnv: %v", err)
	}

	if want := []string{"llm.example.com"}; !equalStrings(dataMgr.System().Get().Server.AllowedHosts, want) {
		t.Errorf("allowed_hosts = %v, want %v", dataMgr.System().Get().Server.AllowedHosts, want)
	}
}

func TestApplyExposureEnv_UnsetChangesNothing(t *testing.T) {
	dataMgr := exposureDataMgr(t)
	before := dataMgr.System().Get().Server

	if err := ApplyExposureEnv(dataMgr, envLookup(nil)); err != nil {
		t.Fatalf("ApplyExposureEnv: %v", err)
	}

	after := dataMgr.System().Get().Server
	if len(after.AllowedHosts) != len(before.AllowedHosts) || len(after.TrustedProxies) != len(before.TrustedProxies) {
		t.Errorf("settings changed with no environment set: before %+v after %+v", before, after)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
