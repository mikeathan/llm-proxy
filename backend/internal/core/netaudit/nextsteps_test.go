package netaudit

import (
	"testing"

	"llm-proxy/models"
)

// The overview advises: the kinds of problem to deal with first, one row per fix, the exploited ones before the rest of their severity.
func TestNextStepsOf_GroupsByFixAndPutsTheWorstFirst(t *testing.T) {
	f := func(device, check, severity string, port int, exploited ...string) models.ScanFinding {
		return models.ScanFinding{Device: device, Check: check, Severity: severity, Port: port, Proto: "tcp", Exploited: exploited}
	}
	steps, more := NextStepsOf([]models.ScanFinding{
		f("10.0.0.1", CheckOpenPort, SeverityInfo, 22),
		f("10.0.0.1", CheckUDPService, SeverityLow, 1900),
		f("10.0.0.1", CheckCertExpired, SeverityMedium, 443),
		f("10.0.0.2", CheckKnownVulns, SeverityMedium, 22, "CVE-2026-1"),
		f("10.0.0.3", CheckKnownVulns, SeverityMedium, 22),
		f("10.0.0.4", CheckTelnetOpen, SeverityHigh, 23),
		f(HostDevice, CheckMonitorStalled, SeverityMedium, 0), // the overview names a stopped monitor itself
	})
	if more != 0 || len(steps) != 3 {
		t.Fatalf("steps = %+v, more %d: open ports and low notes are not steps", steps, more)
	}
	if steps[0].Check != CheckTelnetOpen || steps[1].Check != CheckKnownVulns || steps[2].Check != CheckCertExpired {
		t.Fatalf("order = %s, %s, %s", steps[0].Check, steps[1].Check, steps[2].Check)
	}
	if v := steps[1]; v.Places != 2 || !v.Exploited || v.Title == "" || v.Fix == "" || v.Key != "10.0.0.2|tcp|22|known_vulns" {
		t.Fatalf("known flaws = %+v", v)
	}
}

func TestNextStepsOf_ShowsAFewAndCountsTheRest(t *testing.T) {
	var in []models.ScanFinding
	for _, c := range []string{CheckCertExpired, CheckTLSWeakKey, CheckTelnetOpen, CheckSMBv1, CheckFTPAnonymous, CheckVNCNoAuth, CheckRedisNoAuth} {
		in = append(in, models.ScanFinding{Device: "10.0.0.1", Check: c, Severity: SeverityMedium})
	}
	if steps, more := NextStepsOf(in); len(steps) != maxNextSteps || more != len(in)-maxNextSteps {
		t.Fatalf("%d steps and %d more", len(steps), more)
	}
}

// A quiet page must not hide that part of the watching has stopped.
func TestOverviewOf_CarriesWhatHasStopped(t *testing.T) {
	stopped := []MonitorStall{{ID: MonitorRouterLogQuiet, Words: "the router's log"}}
	if o := OverviewOf(OverviewInput{Now: reportTime, Stopped: stopped}); len(o.Stopped) != 1 || o.Next == nil {
		t.Fatalf("overview = %+v", o)
	}
	if o := OverviewOf(OverviewInput{Now: reportTime}); o.Stopped == nil {
		t.Fatal("an empty list, never null")
	}
}
