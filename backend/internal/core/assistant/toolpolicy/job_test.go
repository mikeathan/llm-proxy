package toolpolicy

import (
	"slices"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

func toolNamed(name string) proxy.Tool { return proxy.Tool{Function: proxy.FunctionSchema{Name: name}} }

func TestParseJob_KnowsTheJobsAndNothingElse(t *testing.T) {
	for in, want := range map[string]Job{"script": JobScript, "panel": JobPanel, "create": JobCreate, "widget": JobWidget, "": "", "Script": "", "build": "", "x y": ""} {
		if got := ParseJob(in); got != want {
			t.Errorf("ParseJob(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJobOfTool_AMenuPickNamesItsJob(t *testing.T) {
	for tool, want := range map[string]Job{
		"propose_script_source": JobScript, "propose_panel": JobPanel, "propose_board": JobCreate, "propose_widget": JobWidget,
		"propose_source": JobCreate, "propose_watch": JobCreate, "propose_mcp_read": JobCreate, "read_file": "", "": "",
	} {
		if got := JobOfTool(tool); got != want {
			t.Errorf("JobOfTool(%q) = %q, want %q", tool, got, want)
		}
	}
}

// Tiers (docs/PLANS/cross-cutting/job-run-tool-room-fit.md): tier 0 is never stubbed, tier 1 travels whole while the window has room and is stubbed
// largest saving first when it has not, tier 2 is stubbed for a job run. The categories are the job's; which servers and sources count as named
// comes from the message.
func TestJobTier_WhatANeverStubsWhatYieldsAndWhatIsAStub(t *testing.T) {
	tier := func(job Job, name string, servers, sources []string) Tier { return job.TierOf(name, servers, sources) }
	named := []string{"nodeherder"}
	for _, name := range []string{"propose_script_source", "check_setup", "mcp__nodeherder__query_device", "mcp_guide__nodeherder", models.ToolFileRead, models.ToolDirectoryList} {
		if got := tier(JobScript, name, named, nil); got != TierKept {
			t.Errorf("script: %s is tier %d, want 0 (never stubbed)", name, got)
		}
	}
	if got := tier(JobScript, "source__jellyfin", named, []string{"jellyfin"}); got != TierKept {
		t.Errorf("a source the message names is tier %d, want 0", got)
	}
	for job, names := range map[Job][]string{
		JobScript: {"propose_panel", "propose_mcp_read", models.ToolCapabilities},
		JobPanel:  {"propose_script_source", "propose_mcp_read", models.ToolCapabilities},
		JobCreate: {"propose_board", "propose_source", "propose_watch", "propose_panel", "propose_script_source", "propose_mcp_read", "propose_widget", models.ToolCapabilities},
	} {
		for _, name := range names {
			if got := tier(job, name, named, nil); got != TierYields {
				t.Errorf("%s: %s is tier %d, want 1 (whole while the window has room)", job, name, got)
			}
		}
	}
	if got := tier(JobPanel, "propose_panel", nil, nil); got != TierKept {
		t.Errorf("the panel job's own tool is tier %d, want 0", got)
	}
	// A widget asked for in a panel's job lost its description's last lines, where the live values are explained (conv_20261222175755).
	if got := tier(JobWidget, "propose_widget", nil, nil); got != TierKept {
		t.Errorf("the widget job's own tool is tier %d, want 0", got)
	}
	// Outside every tier: stubs, including the tools that carry a consent rule (their stub keeps the rule) and a server or source nobody named.
	for _, name := range []string{"propose_board", "propose_source", "propose_watch", "source__hollyar", "mcp__other__thing", "mcp_guide__other",
		models.ToolMemoryUpdate, models.ToolFileEditBlock, models.ToolNewsroomFollow, models.ToolNotifyUser, models.ToolScheduleFollowUp, models.ToolProposeGoal, models.ToolScheduleReminder} {
		if got := tier(JobScript, name, named, nil); got != TierRest {
			t.Errorf("script: %s is tier %d, want 2 (a stub)", name, got)
		}
	}
	if got := tier(JobScript, "mcp__other__thing", nil, nil); got != TierYields {
		t.Errorf("with no server named every server's tools are tier %d, want 1: the request may be about any of them", got)
	}
	if got := Job("").TierOf("schedule_reminder", nil, nil); got != TierKept {
		t.Errorf("no job leaves everything whole, got tier %d", got)
	}
}

// A stub keeps the sentence of a consent-gated tool that says when it may be used and what to do when it fails; the sentence is read from the
// tool's own description, so a reworded description moves it. These are the descriptions as the recording of conv_20261221124521 sent them.
func TestConsentNote_IsTheRuleSentenceOfTheDescription(t *testing.T) {
	cases := map[string]struct{ desc, want string }{
		models.ToolScheduleFollowUp: {"Leave yourself a note. Use it only when the owner agrees or asks you to come back to something, never to do work now and never for a plain reminder (use schedule_reminder for that). The task must say everything. If this tool returns an error, nothing was saved: tell the owner.",
			"Use it only when the owner agrees or asks you to come back to something, never to do work now and never for a plain reminder (use schedule_reminder for that). If this tool returns an error, nothing was saved: tell the owner."},
		models.ToolProposeGoal: {"Suggest a standing goal. Use it only when the owner states a lasting outcome, never for one task now (do it). Nothing starts. If this tool returns an error, nothing was saved: tell the owner.",
			"Use it only when the owner states a lasting outcome, never for one task now (do it). If this tool returns an error, nothing was saved: tell the owner."},
		models.ToolNotifyUser: {"Send a notification. Do NOT use this to deliver task results — those belong in your assistant response, not in a notification. If 'connector' is specified, sends only there. IMPORTANT: If this tool returns an error, the message was NOT delivered — report the failure to the user, do not say it succeeded.",
			"Do NOT use this to deliver task results — those belong in your assistant response, not in a notification. If this tool returns an error, the message was NOT delivered — report the failure to the user, do not say it succeeded."},
		models.ToolScheduleReminder: {"Schedule a reminder. Use it when the user says 'remind me …'. Read the day off the context. If this tool returns an error, the reminder was NOT saved: tell the user.",
			"Use it when the user says 'remind me …'. If this tool returns an error, the reminder was NOT saved: tell the user."},
	}
	for name, c := range cases {
		got, ok := ConsentNote(name, c.desc)
		if !ok || got != c.want {
			t.Errorf("%s: got %q (%v), want %q", name, got, ok, c.want)
		}
	}
	if _, ok := ConsentNote(models.ToolScheduleFollowUp, "A description reworded so that the rule is nowhere to be found."); ok {
		t.Error("a description without the marker has no note: the caller then keeps the description whole")
	}
	if _, ok := ConsentNote("network_scan", "Use it only when the owner agrees."); ok {
		t.Error("a tool that is not consent-gated has no note")
	}
}

func TestNamedSources_AreTheOnesTheMessageNamesCaseInsensitively(t *testing.T) {
	tools := []proxy.Tool{toolNamed("source__jellyfin"), toolNamed("source__hollyar"), toolNamed("mcp__nodeherder__x")}
	got := NamedSources("show me the Jellyfin counts", tools)
	if len(got) != 1 || got[0] != "jellyfin" {
		t.Fatalf("got %v", got)
	}
	if got := NamedSources("build me something", tools); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestNamedServers_AreTheOnesTheMessageNamesCaseInsensitively(t *testing.T) {
	tools := []proxy.Tool{toolNamed("mcp__nodeherder__list"), toolNamed("mcp__nodeherder__query_device"), toolNamed("mcp_guide__nodeherder"), toolNamed("mcp__home__x"), toolNamed("read_file")}
	got := NamedServers("Build a script over the list read of NodeHerder", tools)
	if len(got) != 1 || got[0] != "nodeherder" {
		t.Fatalf("got %v", got)
	}
	if got := NamedServers("build me something", tools); len(got) != 0 {
		t.Fatalf("no server named: %v", got)
	}
}

// The owner typed "nodeherde" and the server's tools travelled as stubs: the run was about a server it could no longer read the arguments of.
func TestNamedServers_AllowsOneWrongLetterInALongName(t *testing.T) {
	tools := []proxy.Tool{toolNamed("mcp__nodeherder__query_device"), toolNamed("mcp__hue__lights")}
	for message, want := range map[string][]string{
		"list values from nodeherder": {"nodeherder"}, "a script over nodeherde, please": {"nodeherder"}, "from NodeHerdr": {"nodeherder"},
		"from nodehrdr": nil, "a huge list": nil, "the hue lights": {"hue"}, "the sue lights": nil, "": nil,
	} {
		if got := NamedServers(message, tools); !slices.Equal(got, want) {
			t.Errorf("%q names %v, want %v", message, got, want)
		}
	}
}
