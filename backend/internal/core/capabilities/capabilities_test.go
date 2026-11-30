package capabilities

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"llm-proxy/models"
)

// fixture: Network tools on, the Radio digest off with its fix.
func fixture() []Offer {
	return []Offer{
		{Name: models.ToolNetworkScan, Description: "Scan hosts you own. Only inside the declared scan ranges.", Available: true},
		{Name: models.ToolRadioDigest, Description: "What the radio sensor heard.", Available: false, Fix: "Switch the Radio module on (Settings, Stacks)."},
		{Name: models.ToolNetworkFindings, Description: "Read the latest audit.", Available: true},
	}
}

func find(t *testing.T, entries []Entry, tool string) Entry {
	t.Helper()
	for _, e := range entries {
		if e.Tool == tool {
			return e
		}
	}
	t.Fatalf("no entry for %s in %+v", tool, entries)
	return Entry{}
}

func TestRenderProfiles_NameWhatEachSendsAndWhyOneIsOff(t *testing.T) {
	out := RenderProfiles([]Profile{
		{Name: "ports", Label: "Open ports", Purpose: "Which TCP ports answer.", Sends: "A connection attempt per port.", On: true},
		{Name: "checks", Label: "Safe checks", Purpose: "Weak settings.", Sends: "Service probes and 8 reviewed scripts.", On: false, Fix: "Switch it on in the scan settings."},
	})
	for _, want := range []string{"ports: Which TCP ports answer. Sends: A connection attempt per port.", "checks: off. Switch it on in the scan settings."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "mode") || strings.Contains(out, "--script") {
		t.Errorf("the list says to pass a profile as the mode and never shows a flag:\n%s", out)
	}
	if RenderProfiles(nil) != "" {
		t.Error("no profiles, nothing to say")
	}
}

func TestBuild_UnavailableToolCarriesItsFix(t *testing.T) {
	entries := Build(fixture())
	radio := find(t, entries, models.ToolRadioDigest)
	if radio.Available || radio.Fix != "Switch the Radio module on (Settings, Stacks)." {
		t.Errorf("radio = %+v, want unavailable with its fix", radio)
	}
	if scan := find(t, entries, models.ToolNetworkScan); !scan.Available || scan.Fix != "" {
		t.Errorf("scan = %+v, want available with no fix", scan)
	}
}

func TestBuild_TakesFactsFromTheToolCatalogNotFromTheCaller(t *testing.T) {
	entries := Build(fixture())
	scan := find(t, entries, models.ToolNetworkScan)
	if scan.Reach != models.ReachLAN || scan.ReadOnly {
		t.Errorf("scan reach/readonly = %v/%v, want lan and not read-only (catalog row)", scan.Reach, scan.ReadOnly)
	}
	if got := find(t, entries, models.ToolNetworkFindings); !got.ReadOnly || got.Reach != models.ReachNone {
		t.Errorf("findings = %+v, want read-only with no reach", got)
	}
}

func TestBuild_SummaryIsOneShortLine(t *testing.T) {
	long := strings.Repeat("word ", 100)
	entries := Build([]Offer{{Name: models.ToolFileRead, Description: "Read a file. " + long, Available: true}})
	if got := entries[0].Summary; got != "Read a file." {
		t.Errorf("summary = %q, want the first sentence", got)
	}
	entries = Build([]Offer{{Name: models.ToolFileRead, Description: long, Available: true}})
	if got := entries[0].Summary; len([]rune(got)) > maxSummary {
		t.Errorf("summary is %d runes, cap is %d", len([]rune(got)), maxSummary)
	}
}

func TestBuild_IsSortedAndKeepsToolsOutsideTheCatalog(t *testing.T) {
	entries := Build([]Offer{{Name: "zeta_mcp", Description: "An MCP tool.", Available: true}, {Name: models.ToolFileRead, Description: "Read.", Available: true}})
	if entries[0].Tool != models.ToolFileRead || entries[1].Tool != "zeta_mcp" {
		t.Fatalf("order = %s, %s", entries[0].Tool, entries[1].Tool)
	}
	if e := entries[1]; e.ReadOnly || e.Category != models.CategoryGeneral {
		t.Errorf("a tool outside the catalog must be mutating and general, got %+v", e)
	}
}

func TestCheck_RejectsAnUnknownToolAndAcceptsAnUnavailableOne(t *testing.T) {
	offers := fixture()
	if err := Check(offers, "rm_everything"); !errors.Is(err, ErrUnknownTool) {
		t.Errorf("unknown tool: err = %v, want ErrUnknownTool", err)
	}
	if err := Check(offers, models.ToolRadioDigest); err != nil {
		t.Errorf("an unavailable but real tool is known, err = %v", err)
	}
}

func TestRender_MarksWhatIsNotAvailableAndSaysHow(t *testing.T) {
	out := Render(Build(fixture()))
	if !strings.Contains(out, "radio_digest: not available. Switch the Radio module on (Settings, Stacks).") {
		t.Errorf("render lacks the radio line:\n%s", out)
	}
	if !strings.Contains(out, "network_scan: Scan hosts you own.") {
		t.Errorf("render lacks the scan line:\n%s", out)
	}
}

func TestRenderFolders(t *testing.T) {
	if got := RenderFolders(nil); got != "" {
		t.Errorf("no grants must read nothing, got %q", got)
	}
	got := RenderFolders([]models.FolderGrant{{Path: "/data/a", Mode: models.GrantRead}, {Path: "/data/b", Mode: models.GrantWrite}})
	for _, want := range []string{"/data/a: read only", "/data/b: read and change", "full path"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestRenderFolders_CapsTheList(t *testing.T) {
	var grants []models.FolderGrant
	for i := 0; i < maxFoldersListed+3; i++ {
		grants = append(grants, models.FolderGrant{Path: fmt.Sprintf("/data/%d", i), Mode: models.GrantRead})
	}
	got := RenderFolders(grants)
	if strings.Contains(got, fmt.Sprintf("/data/%d", maxFoldersListed)) || !strings.Contains(got, "and 3 more") {
		t.Errorf("the cut was not said: %q", got)
	}
}
