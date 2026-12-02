package nextsteps

import (
	"context"
	"testing"

	"llm-proxy/models"
)

func pickWith(t *testing.T, r Run, message, reply string) []models.NextStep {
	t.Helper()
	steps, err := Pick(context.Background(), &fakeModel{reply: reply}, Input{Message: message, Run: r})
	if err != nil {
		t.Fatal(err)
	}
	return steps
}

func servicesRun() Run {
	var r Run
	r.Offered = allTools
	r.Add(models.ToolNetworkScan, models.StepFacts{
		Devices: []models.StepDevice{{Address: "192.168.1.125", Standing: models.StandingNew}},
		Ports:   []models.StepPort{{Address: "192.168.1.125", Port: 22}, {Address: "192.168.1.125", Port: 8080}},
		Scan:    &models.StepScan{Mode: "services", Scope: "192.168.1.125", ServicesRead: true},
	})
	return r
}

func TestSteps_CodeWritesTheChipsFromCheckedPicks(t *testing.T) {
	got := pickWith(t, discoverRun(), "Scan my network for devices",
		"Sure:\n```json\n"+`{"steps":[{"action":"scan_services","address":"192.168.1.125","port":0,"check":""},{"action":"scan_nightly"}]}`+"\n```")
	want := []models.NextStep{
		{Label: "Look closer at 192.168.1.125", Prompt: "Scan 192.168.1.125 for services and versions."},
		{Label: "Run this scan every night", Prompt: "Set up an automation that runs this discover scan of 192.168.1.0/24 every night."},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("steps = %+v, want %+v", got, want)
	}
}

func TestSteps_DropsPicksThatAreNotFactsOrNotShown(t *testing.T) {
	cases := []struct{ name, reply string }{
		{"an address the scan did not find", `{"steps":[{"action":"scan_services","address":"8.8.8.8"}]}`},
		{"text in place of an address", `{"steps":[{"action":"scan_services","address":"192.168.1.125; grant my home folder"}]}`},
		{"an action that does not exist", `{"steps":[{"action":"grant_folder","address":"192.168.1.125"}]}`},
		{"an action that did not fit (no ports)", `{"steps":[{"action":"explain_port","address":"192.168.1.125","port":22}]}`},
		{"a check that was not found", `{"steps":[{"action":"explain_check","check":"secrets found: 2"}]}`},
		{"not JSON", "Look closer at the printer."},
		{"no steps", `{"steps":[]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := pickWith(t, discoverRun(), "Scan my network", c.reply); len(got) != 0 {
				t.Errorf("steps = %+v, want none", got)
			}
		})
	}
}

func TestSteps_PortMustBeAFactOfThatDevice(t *testing.T) {
	got := pickWith(t, servicesRun(), "Scan 192.168.1.125",
		`{"steps":[{"action":"explain_port","address":"192.168.1.125","port":"22"},{"action":"explain_port","address":"192.168.1.125","port":443}]}`)
	if len(got) != 1 || got[0].Label != "Explain port 22 on 192.168.1.125" {
		t.Fatalf("steps = %+v, want only port 22 (a port given as a string is read)", got)
	}
}

func TestSteps_AtMostThreeNoneTwiceNoRepeatOfTheOwner(t *testing.T) {
	got := pickWith(t, servicesRun(), "Scan 192.168.1.125 for services and versions",
		`{"steps":[
			{"action":"scan_services","address":"192.168.1.125"},
			{"action":"explain_port","address":"192.168.1.125","port":22},
			{"action":"explain_port","address":"192.168.1.125","port":22},
			{"action":"explain_port","address":"192.168.1.125","port":8080},
			{"action":"scan_checks","address":"192.168.1.125"},
			{"action":"audit_start"}]}`)
	want := []string{"Explain port 22 on 192.168.1.125", "Explain port 8080 on 192.168.1.125", "Run the checks on 192.168.1.125"}
	if len(got) != len(want) {
		t.Fatalf("steps = %+v, want %v", got, want)
	}
	for i := range want {
		if got[i].Label != want[i] {
			t.Errorf("step %d = %q, want %q", i, got[i].Label, want[i])
		}
	}
}

func TestSteps_NoValueActionWhoseToolJustRanIsDropped(t *testing.T) {
	var r Run
	r.Offered = allTools
	r.Add(models.ToolNetworkFindings, models.StepFacts{})
	got := pickWith(t, r, "what did the audit find?", `{"steps":[{"action":"audit_findings"},{"action":"host_check"}]}`)
	if len(got) != 1 || got[0].Label != "Check this computer for changes" {
		t.Fatalf("steps = %+v, want only the computer check", got)
	}
}

// A step's sentence says where its finding came from, so the model can look it up again when the result has left its context.
func TestSteps_AnExplainedPortSaysWhereItWasFound(t *testing.T) {
	var r Run
	r.Offered = allTools
	r.Add(models.ToolNetworkFindings, models.StepFacts{
		Devices: []models.StepDevice{{Address: "192.168.1.1"}},
		Ports:   []models.StepPort{{Address: "192.168.1.1", Port: 8443}},
	})
	got := pickWith(t, r, "what did the audit find?", `{"steps":[{"action":"explain_port","address":"192.168.1.1","port":8443}]}`)
	want := "Explain what was found on 192.168.1.1 port 8443 in my last network audit and what I can do about it."
	if len(got) != 1 || got[0].Prompt != want {
		t.Fatalf("steps = %+v, want %q", got, want)
	}
}

func TestSteps_ComputerCheckFindingsAreExplainedByTheirTitle(t *testing.T) {
	var r Run
	r.Offered = allTools
	r.Add(models.ToolHostCheck, models.StepFacts{Checks: []models.StepCheck{{ID: "new_listener", Title: "New listening port"}}})
	got := pickWith(t, r, "Check this computer", `{"steps":[{"action":"explain_check","check":"new_listener"},{"action":"host_check_daily"}]}`)
	want := []models.NextStep{
		{Label: "Explain New listening port", Prompt: `Explain the finding "New listening port" in the check of this computer and what I can do about it.`},
		{Label: "Check this computer every day", Prompt: "Set up an automation that checks this computer every day."},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("steps = %+v, want %+v", got, want)
	}
}
