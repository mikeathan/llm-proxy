package netaudit

import (
	"strings"
	"testing"

	"llm-proxy/models"
)

func TestAdviceForFitsTheDeviceAndThePage(t *testing.T) {
	asus := DeviceFacts{Kind: KindRouter, Vendor: "ASUSTek COMPUTER INC."}
	tapo := DeviceFacts{Kind: KindCamera, Vendor: "TP-Link Systems Inc"}
	got := AdviceFor(models.ScanFinding{Check: CheckCertExpired}, asus, GuideFor)
	if got.Fix != asusCertFix || got.Guide == nil || got.Guide.Steps[0] != asusCertGuide.Steps[0] {
		t.Errorf("asus certificate = %+v", got)
	}
	if got := AdviceFor(models.ScanFinding{Check: CheckTLSWeakKey}, tapo, GuideFor); got.Fix != tapoCertFix {
		t.Errorf("tapo key = %q", got.Fix)
	}
	if got := AdviceFor(models.ScanFinding{Check: CheckCertExpired}, DeviceFacts{Kind: KindComputer, Vendor: "ASUSTek"}, GuideFor); got.Fix == asusCertFix {
		t.Error("an ASUS computer is not an ASUS router")
	}
	page := AdviceFor(models.ScanFinding{Check: CheckWebExposure, Matched: []string{"nginx_status_page", "grafana_login"}}, DeviceFacts{}, GuideFor)
	if page.Title != webOpenPage.title {
		t.Errorf("a readable page outranks a sign-in page: %q", page.Title)
	}
	if old := AdviceFor(models.ScanFinding{Check: CheckWebExposure}, DeviceFacts{}, GuideFor); old.Title != CheckTitle(CheckWebExposure) {
		t.Errorf("an older finding keeps the general title: %q", old.Title)
	}
}

func TestAddressDetails(t *testing.T) {
	values := func(f models.ScanFinding) (out []string) {
		for _, d := range AddressDetails(f) {
			out = append(out, d.Value)
		}
		return out
	}
	web := func(ids ...string) models.ScanFinding {
		return models.ScanFinding{Device: "10.0.0.2", Port: 80, Check: CheckWebExposure, Matched: ids}
	}
	cases := map[string]models.ScanFinding{
		"http://10.0.0.2:80/":          web("home_assistant_page"),
		"https://10.0.0.2:8443/":       {Device: "10.0.0.2", Port: 8443, Check: CheckCertExpired},
		"http://10.0.0.2:80/.DS_Store": web("ds_store_file"),
		"http://10.0.0.2:80/server-status http://10.0.0.2:80/server-info": web("apache_status_page"),
		"": {Device: "this-computer", Port: 80, Check: CheckWebExposure},
	}
	for want, f := range cases {
		if got := strings.Join(values(f), " "); got != want {
			t.Errorf("AddressDetails(%v) = %q, want %q", f.Matched, got, want)
		}
	}
}

// A router's own words apply only to what they are about: its UPnP and its sign-in page, not another UDP service or an open page.
func TestAdviceFor_RouterWordsOnlyWhereTheyApply(t *testing.T) {
	router := DeviceFacts{Kind: KindRouter, Vendor: "ASUSTek COMPUTER INC."}
	advice := func(f models.ScanFinding) Advice { return AdviceFor(f, router, GuideFor) }
	if a := advice(models.ScanFinding{Check: CheckUDPService, Port: 161, Service: "SNMP"}); strings.Contains(a.Fix, "UPnP") {
		t.Errorf("SNMP is not UPnP: %q", a.Fix)
	}
	if a := advice(models.ScanFinding{Check: CheckUDPService, Port: 1900, Service: "UPnP"}); !strings.Contains(a.Fix, "Enable UPnP") {
		t.Errorf("UPnP: %q", a.Fix)
	}
	if a := advice(models.ScanFinding{Check: CheckWebExposure, Matched: []string{"metrics_exporter_page"}}); strings.HasPrefix(a.Fix, "Nothing to fix") {
		t.Errorf("an open page is something to fix: %q", a.Fix)
	}
	if a := advice(models.ScanFinding{Check: CheckWebExposure, Matched: []string{"asus_router_login"}}); !strings.HasPrefix(a.Fix, "Nothing to fix") {
		t.Errorf("its sign-in page: %q", a.Fix)
	}
}
