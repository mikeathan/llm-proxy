package toolpolicy

import (
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

func toolNamed(name string) proxy.Tool { return proxy.Tool{Function: proxy.FunctionSchema{Name: name}} }

func TestParseJob_KnowsTheThreeJobsAndNothingElse(t *testing.T) {
	for in, want := range map[string]Job{"script": JobScript, "panel": JobPanel, "create": JobCreate, "": "", "Script": "", "build": "", "x y": ""} {
		if got := ParseJob(in); got != want {
			t.Errorf("ParseJob(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJobOfTool_AMenuPickNamesItsJob(t *testing.T) {
	for tool, want := range map[string]Job{
		"propose_script_source": JobScript, "propose_panel": JobPanel, "propose_board": JobCreate,
		"propose_source": JobCreate, "propose_watch": JobCreate, "propose_mcp_read": JobCreate, "read_file": "", "": "",
	} {
		if got := JobOfTool(tool); got != want {
			t.Errorf("JobOfTool(%q) = %q, want %q", tool, got, want)
		}
	}
}

func TestJobWhole_TheCoreAndTheBuildFamilyTravelWholeTheRestDoNot(t *testing.T) {
	all := []string{"propose_script_source", "propose_panel", "propose_board", "propose_mcp_read", "propose_source", "propose_watch", "check_setup",
		models.ToolCapabilities, "source__hollyar", "mcp__nodeherder__query_device", "mcp_guide__nodeherder", "mcp__other__thing", "mcp_guide__other"}
	whole := func(job Job, servers []string, name string) bool { return job.Whole(name, servers) }
	for _, name := range all[:9] {
		if !whole(JobScript, []string{"nodeherder"}, name) {
			t.Errorf("%s belongs to the build family", name)
		}
	}
	if !whole(JobScript, []string{"nodeherder"}, "mcp__nodeherder__query_device") || !whole(JobScript, []string{"nodeherder"}, "mcp_guide__nodeherder") {
		t.Error("the named server's tools and guide travel whole")
	}
	if whole(JobScript, []string{"nodeherder"}, "mcp__other__thing") || whole(JobScript, []string{"nodeherder"}, "mcp_guide__other") {
		t.Error("a server the message did not name is a stub")
	}
	if !whole(JobScript, nil, "mcp__other__thing") {
		t.Error("with no server named every server travels whole: the request may be about any of them")
	}
	for _, name := range []string{models.ToolFileRead, models.ToolDirectoryList} {
		if !whole(JobScript, nil, name) {
			t.Errorf("%s reads what the build touches and stays whole", name)
		}
	}
	for _, name := range []string{models.ToolMemoryUpdate, models.ToolFileEditBlock, models.ToolNewsroomFollow} {
		if whole(JobScript, nil, name) {
			t.Errorf("%s is no part of a build and is a stub for a job run", name)
		}
	}
	for _, name := range []string{models.ToolNotifyUser, models.ToolScheduleFollowUp, models.ToolProposeGoal, models.ToolScheduleReminder} {
		if !whole(JobScript, nil, name) || !ConsentGated(name) {
			t.Errorf("%s holds a consent rule in its description and is never a stub", name)
		}
	}
	if Job("").Whole("schedule_reminder", nil) != true {
		t.Error("no job leaves everything whole")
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
