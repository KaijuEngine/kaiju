package main

import "testing"

func TestNESAuditCoversEveryOccurrence(t *testing.T) {
	rows := auditCSS(`@-ms-viewport{width:device-width}.a,.b{display:block}@keyframes blink{50%{opacity:0}}@supports(-moz-appearance:meterbar){i{color:red}}`)
	if len(rows) != 4 {
		t.Fatalf("got %d occurrences: %+v", len(rows), rows)
	}
	if rows[0].Status != "inactive" || len(rows[1].Selectors) != 2 || rows[2].Timeline != "blink" || rows[3].Status != "inactive" {
		t.Fatal(rows)
	}
}

func TestNESAuditRejectsStubSupport(t *testing.T) {
	rows := auditCSS(`.probe{box-shadow:1px 0 red;content:""}`)
	if len(rows) != 2 {
		t.Fatalf("expected both declaration occurrences, got %d", len(rows))
	}
	for _, r := range rows {
		if r.Status == "implemented" || r.Reason == "" {
			t.Fatal("registration mistaken for verified support", r)
		}
	}
}
