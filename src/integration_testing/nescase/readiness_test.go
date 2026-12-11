package nescase

import "testing"

func TestNESReadyRequiresSettledLayout(t *testing.T) {
	var r Readiness
	if r.Observe("A", false, true) {
		t.Fatal("ready without a submitted render")
	}
	if r.Observe("A", true, false) {
		t.Fatal("ready while styles/resources pending")
	}
	if r.Observe("B", true, true) {
		t.Fatal("ready immediately after layout changed")
	}
	if r.Observe("B", true, true) {
		t.Fatal("ready before two consecutive unchanged updates")
	}
	if !r.Observe("B", true, true) {
		t.Fatal("unchanged settled layout not ready")
	}
	if r.Observe("C", true, true) {
		t.Fatal("changed layout remained ready")
	}
}
