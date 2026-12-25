package sandbox

import (
	"slices"
	"strings"
	"testing"
)

func renderSpec(t *testing.T, s seatbeltSpec) seatbeltProfile {
	t.Helper()
	p, err := s.render()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A folder's name is data: whatever it holds, the rules stay the same and the name arrives whole.
func TestSeatbeltProfile_AFolderNameCannotAddARule(t *testing.T) {
	evil := "/w/a\") (allow default) (\\\n;=x"
	plain, odd := renderSpec(t, seatbeltSpec{write: []string{"/w/a"}}), renderSpec(t, seatbeltSpec{write: []string{evil}})
	if plain.Text != odd.Text {
		t.Errorf("the folder's name changed the rules:\n%s", odd.Text)
	}
	if !slices.Contains(odd.args(), "P0="+evil) {
		t.Errorf("the folder is not passed as a parameter: %q", odd.Params)
	}
}

func TestSeatbeltProfile_RefusesToGrantTheWholeDiskOrARelativePath(t *testing.T) {
	for _, path := range []string{"/", "", "work", "/a\x00b"} {
		if _, err := (seatbeltSpec{read: []string{path}}).render(); err == nil {
			t.Errorf("%q was granted", path)
		}
	}
}

func TestSeatbeltProfile_GrantsOnlyWhatIsAsked(t *testing.T) {
	base := renderSpec(t, seatbeltSpec{read: []string{"/r"}}).Text
	for _, rule := range []string{"file-write*", "network-", "system-socket", "allow default"} {
		if strings.Contains(base, rule) {
			t.Errorf("a child that asked for one folder to read got %q", rule)
		}
	}
	if !strings.HasPrefix(base, "(version 1)\n(deny default)\n") {
		t.Error("the profile does not start by refusing everything")
	}
	if net := renderSpec(t, seatbeltSpec{network: true}).Text; !strings.Contains(net, "(remote ip ") || strings.Contains(net, "(remote unix-socket)") {
		t.Errorf("the network switch must open IP and not Unix sockets:\n%s", net)
	}
	if unix := renderSpec(t, seatbeltSpec{unixSockets: true}).Text; strings.Contains(unix, "(remote ip ") || !strings.Contains(unix, "(remote unix-socket)") {
		t.Errorf("the Unix-socket switch must open Unix sockets and not IP:\n%s", unix)
	}
}

// The runner takes a profile this program wrote and nothing else, or a wrong variable would be a way to run without a jail.
func TestDecodeSeatbeltProfile(t *testing.T) {
	want := renderSpec(t, seatbeltSpec{read: []string{"/r"}, write: []string{"/w"}, network: true})
	encoded, err := want.encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeSeatbeltProfile(encoded)
	if err != nil || got.Text != want.Text || !slices.Equal(got.Params, want.Params) {
		t.Errorf("round trip = %+v, %v", got, err)
	}
	for _, bad := range []string{"", "{}", `{"text":"(version 1)(allow default)"}`} {
		if _, err := decodeSeatbeltProfile(bad); err == nil {
			t.Errorf("%q was taken as a profile", bad)
		}
	}
}
