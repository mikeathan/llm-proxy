package capabilities

import (
	"strings"
	"testing"
)

func TestServiceDetail_NamesAnIdleServiceInFixedWords(t *testing.T) {
	sv := Service{Kind: ServiceHTTP, Name: "pihole", Status: ServiceReady, IdleDays: 45, Reads: []Part{{Name: "summary"}}}
	got := serviceDetail(sv)
	if !strings.Contains(got, "not used for 45 days") || !strings.Contains(got, "Keep") {
		t.Errorf("detail = %q", got)
	}
	sv.IdleDays = 0
	if strings.Contains(serviceDetail(sv), "not used") {
		t.Error("a service in use says nothing")
	}
}
