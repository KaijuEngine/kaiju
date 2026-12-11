package main

import (
	"strings"
	"testing"
)

func TestNESCLINeverUpdatesReferencesByDefault(t *testing.T) {
	for _, cmd := range []string{"run", "capture", "compare", "reference"} {
		c, e := parseConfig([]string{cmd})
		if e != nil || c.record || c.approve {
			t.Fatalf("%s silently updates reference", cmd)
		}
	}
	if _, e := parseConfig([]string{"reference", "--approve"}); e == nil {
		t.Fatal("blanket approval accepted")
	}
}
func TestNESCannotApproveEngineCapture(t *testing.T) {
	if e := validateApproval(map[string]any{"kind": "engine", "backend": "vulkan"}, "a", "a"); e == nil {
		t.Fatal("engine screenshot accepted as oracle")
	}
}
func TestNESReportHasPixelZoom(t *testing.T) {
	if !strings.Contains(renderReport([]result{{ID: "x"}}), "Zoom") {
		t.Fatal("nearest-neighbor zoom control missing")
	}
}
func TestNESReportShowsCaptureMetadata(t *testing.T) {
	s := renderReport([]result{{ID: "x", Details: "backend:vulkan frames:4 hash:abc"}})
	if !strings.Contains(s, "backend:vulkan frames:4 hash:abc") {
		t.Fatal("capture provenance not visible")
	}
}
func TestNESReportUsesRelativeEscapedPaths(t *testing.T) {
	s := renderReport([]result{{ID: "evil<script>", Status: "RED", Error: "<bad>"}})
	if strings.Contains(s, "<script>") || strings.Contains(s, "<bad>") || !strings.Contains(s, "reference.png") {
		t.Fatal("report paths/content are missing or unsafe:", s)
	}
}
