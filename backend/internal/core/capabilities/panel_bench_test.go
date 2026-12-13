package capabilities

import "testing"

// BenchmarkBuildPanel measures the pure part of the capabilities endpoint (the table walk and the sentences), the part a change to the
// panel could slow down. The reads the handler does for the owner's data are timed separately where they are made.
func BenchmarkBuildPanel(b *testing.B) {
	f := Facts{Workspace: "ws", Visible: visibleAll()}
	b.ReportAllocs()
	for b.Loop() {
		_ = BuildPanel(f)
	}
}
