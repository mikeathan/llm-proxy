package mcpclient

import "testing"

func TestBasicSignIn(t *testing.T) {
	a := Auth{Kind: AuthBasic}
	if err := a.Validate(); err != nil {
		t.Fatalf("basic: %v", err)
	}
	if err := (Auth{Kind: AuthBasic, Header: "X-Key"}).Validate(); err == nil {
		t.Error("a header name must not go with the basic sign-in")
	}
	if !a.NeedsSecret() {
		t.Error("basic carries a value")
	}
	h, err := a.Headers("admin:pa:ss")
	if err != nil || h["Authorization"] != "Basic YWRtaW46cGE6c3M=" {
		t.Fatalf("headers = %v, %v: the password may hold a colon", h, err)
	}
	for _, bad := range []string{"", "admin", ":secret"} {
		if _, err := a.Headers(bad); err == nil {
			t.Errorf("%q must be refused: a half-set sign-in never goes out", bad)
		}
	}
}
