package main

import (
	"io"
	"log/slog"
	"testing"
)

// A rebuild swaps the helper's binary and leaves the installed action list as it was (setup.sh), so the list may name an action this version
// no longer has. Refusing it would take every other action of the class down with it.
func TestBuildDropsARetiredActionAndStillRefusesAnUnknownOne(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if _, err := build("net", "scan_udp,os_detect,capture_window,capture_host", "llm-proxy.service", log); err != nil {
		t.Errorf("an old list must still start: %v", err)
	}
	if list := installedActions("capture_window"); len(list) != 0 {
		t.Errorf("a list of only retired actions allows nothing, got %v", list)
	}
	for _, bad := range []string{"scan_udp,rm_rf", "radio_listen"} {
		if _, err := build("net", bad, "llm-proxy.service", log); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}
