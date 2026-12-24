package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"llm-proxy-stacks/places"
	stacksdk "llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/stack"
	"llm-proxy/internal/core/stackport"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/models"
)

// emptyMap answers every tile with an empty one, so a search runs and finds nothing.
type emptyMap struct{}

func (emptyMap) Get(_ context.Context, req stacksdk.FetchRequest) (stacksdk.FetchResponse, error) {
	if strings.HasSuffix(req.URL, "/planet") {
		return stacksdk.FetchResponse{Body: []byte(`{"tiles":["https://tiles.openfreemap.org/planet/20261216_001001_pt/{z}/{x}/{y}.pbf"]}`)}, nil
	}
	return stacksdk.FetchResponse{Body: []byte{}}, nil
}

func newPlacesToolsRig(t *testing.T) (*toolregistry.LocalToolRegistry, *memPlaces, *stackHost) {
	t.Helper()
	st := placesStack()
	policy := &memPlaces{cfg: models.PlacesConfig{Enabled: true}}
	host, err := newStackHost(st, stacksdk.Host{
		Config:  stackport.Config[models.PlacesConfig]{Store: policy},
		Log:     stackport.Log{Stack: "places"},
		DataDir: stackport.DataDir{Dir: t.TempDir(), Files: st.Manifest().Storage},
		Fetch:   emptyMap{},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	host.Run(ctx)
	t.Cleanup(func() { cancel(); _ = st.Stop(context.Background()) })
	return toolregistry.NewLocalToolRegistry(nil, nil, nil, nil, nil, nil).Use(placesToolModule(host)), policy, host
}

func TestPlacesTools_TheCoreNameIsTheNameTheStackDeclares(t *testing.T) {
	want := []string{models.ToolPlacesNearby, models.ToolPlaceDetails}
	declared := placesStack().Manifest().Tools
	if len(declared) != len(want) {
		t.Fatalf("the stack declares %+v", declared)
	}
	for i, tool := range declared {
		if tool.Name != want[i] || tool.Category != models.CategoryPlaces {
			t.Errorf("the stack declares %+v", tool)
		}
	}
}

// With no position known the model gets the way out as text and the owner gets no card; with one, the card carries the id of the map and nothing else.
func TestPlacesTools_TheCardCarriesOnlyTheIdOfTheMap(t *testing.T) {
	r, _, host := newPlacesToolsRig(t)
	ctx := context.Background()
	if !slices.Contains(listedNames(t, r, ctx), models.ToolPlacesNearby) {
		t.Fatal("not offered to an attended chat")
	}
	out, err := r.ExecuteTool(ctx, call(models.ToolPlacesNearby, `{"what":"parks"}`))
	if text, ok := out.(string); err != nil || !ok || !strings.Contains(text, "Around me") {
		t.Fatalf("with no position: %v, %v", out, err)
	}
	if _, err := host.stack.Handle(ctx, stacksdk.Request{Method: "POST", Path: "/admin/api/places/here", Body: []byte(`{"lat":51.1789,"lon":-1.8262}`)}); err != nil {
		t.Fatal(err)
	}
	out, err = r.ExecuteTool(ctx, call(models.ToolPlacesNearby, `{"what":"parks"}`))
	card, ok := out.(models.ToolCardResult)
	if err != nil || !ok || card.Kind != placesCardKind {
		t.Fatalf("with a position: %+v, %v", out, err)
	}
	var data map[string]any
	if json.Unmarshal(card.Data, &data) != nil || len(data) != 1 || data["id"] == "" {
		t.Errorf("card data = %s", card.Data)
	}
	if strings.Contains(card.Text, "51.") || strings.Contains(card.Text, "1.82") {
		t.Errorf("the model is told a coordinate: %q", card.Text)
	}
}

// What is around the owner says where they are, and an unattended run may be steered by what it read.
func TestPlacesTools_AreHiddenAndRefusedInAnUnattendedRunAndWhileOff(t *testing.T) {
	r, policy, _ := newPlacesToolsRig(t)
	refused := func(name string, ctx context.Context) {
		for tool, args := range map[string]string{models.ToolPlacesNearby: `{"what":"parks","near":"Amesbury"}`, models.ToolPlaceDetails: `{"place":"Stonehenge"}`} {
			if slices.Contains(listedNames(t, r, ctx), tool) {
				t.Errorf("%s: %s offered", name, tool)
			}
			if _, err := r.ExecuteTool(ctx, call(tool, args)); err == nil {
				t.Errorf("%s: %s answered", name, tool)
			}
		}
	}
	refused("unattended", models.WithUnattendedRun(context.Background()))
	_ = policy.Update(func(c *models.PlacesConfig) error { c.Enabled = false; return nil })
	refused("off", context.Background())
}

func TestPlacesStack_TheRegistryModuleMatchesTheManifest(t *testing.T) {
	d := newTestStacks(t)
	spec := placesStack().Manifest().Modules[0]
	m, ok := d.reg.Module(stack.Places, spec.ID)
	if !ok {
		t.Fatal("the module is not in the registry")
	}
	if m.Title != spec.Title || m.Purpose != spec.Purpose || m.Layer != spec.Layer || string(m.Sends) != string(spec.Sends) || m.StepUp != spec.StepUp {
		t.Errorf("registry %+v differs from manifest %+v", m, spec)
	}
	if m.About.Watches != spec.About.Watches || m.About.Never != spec.About.Never || m.About.ShowsUp != spec.About.ShowsUp || m.About.Settings != spec.About.Settings {
		t.Errorf("the card's words differ: registry %+v, manifest %+v", m.About, spec.About)
	}
}

func TestPlacesStack_IsOffUntilTheOwnerOptsInAndBlockedWithoutInternet(t *testing.T) {
	d := newTestStacks(t)
	m, _ := d.reg.Module(stack.Places, placesStack().Manifest().Modules[0].ID)
	if m.Switch.Enabled() {
		t.Error("a fresh install must not ask a map server anything")
	}
	if err := m.Switch.Set(true); err != nil || !d.places.Get().Enabled {
		t.Errorf("switching on: %+v, %v", d.places.Get(), err)
	}
	d.guard = models.NetworkGuardrailsConfig{Enabled: true, AllowLanAccess: true}
	if ok, why := m.Ready(); ok || why != blockedNoInternet {
		t.Errorf("ready = %v, %q", ok, why)
	}
}

// Switching the module off forgets where the owner is at once, not when it runs out.
func TestPlacesStack_SwitchingOffForgetsThePosition(t *testing.T) {
	_, policy, host := newPlacesToolsRig(t)
	ctx := context.Background()
	if _, err := host.stack.Handle(ctx, stacksdk.Request{Method: "POST", Path: "/admin/api/places/here", Body: []byte(`{"lat":51.1789,"lon":-1.8262}`)}); err != nil {
		t.Fatal(err)
	}
	sw := placesSwitch{store: policy, host: host}
	if err := sw.Set(false); err != nil {
		t.Fatal(err)
	}
	if err := sw.Set(true); err != nil {
		t.Fatal(err)
	}
	res, err := host.stack.Handle(ctx, stacksdk.Request{Method: "GET", Path: "/admin/api/places"})
	if err != nil || strings.Contains(string(res.Body), `"here"`) {
		t.Errorf("state after off and on: %s, %v", res.Body, err)
	}
}

// The settings the stack reads are the ones the core stores: one name in both, or a value set in settings.yml is silently ignored.
func TestPlacesStack_ReadsTheSettingsTheCoreStores(t *testing.T) {
	raw, err := json.Marshal(models.PlacesConfig{Enabled: true, CacheMB: 70, LookupURL: "https://maps.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	var got places.Settings
	if err := json.Unmarshal(raw, &got); err != nil || !got.Enabled || got.CacheMB != 70 || got.LookupURL != "https://maps.example.org" {
		t.Errorf("%+v, %v", got, err)
	}
}
