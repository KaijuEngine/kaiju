package nescase

import (
	"strings"
	"testing"
)

func minimalManifest() Manifest {
	return Manifest{Schema: 1, Stylesheet: "engine/ui/markup/css/testdata/nes.min.css", StylesheetSHA256: StylesheetSHA256, Font: Font{Family: "Press Start 2P", Source: "font.ttf", License: "OFL.txt"}, Capabilities: "kaiju-nes-chromium-v1", Cases: []Case{{ID: "buttons-default", HTML: "buttons.html", Width: 900, Height: 700, DPR: 1, Reference: "references/buttons-default.png"}}}
}

func TestNESManifestRejectsDuplicateIDs(t *testing.T) {
	m := minimalManifest()
	m.Cases = append(m.Cases, m.Cases[0])
	if err := m.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate case IDs must fail before rendering, got %v", err)
	}
}

func TestStandaloneFontProfile(t *testing.T) {
	m := minimalManifest()
	m.Capabilities = "standalone-html"
	m.Stylesheet, m.StylesheetSHA256 = "", ""
	m.Font.Family = "OpenSans-Regular"
	m.Font.SHA256, m.Font.LicenseSHA256 = strings.Repeat("a", 64), strings.Repeat("b", 64)
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Font){
		func(f *Font) { f.Family = "../outside" },
		func(f *Font) { f.Source = "../outside.ttf" },
		func(f *Font) { f.Family = "nested/face" },
		func(f *Font) { f.Family = "" },
	} {
		candidate := m
		change(&candidate.Font)
		if err := candidate.Validate(); err == nil {
			t.Fatalf("accepted invalid standalone font profile %+v", candidate.Font)
		}
	}
}

func TestNESManifestValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Manifest)
	}{
		{"missing HTML", func(m *Manifest) { m.Cases[0].HTML = "" }},
		{"nonpositive viewport", func(m *Manifest) { m.Cases[0].Width = 0 }},
		{"nonpositive DPR", func(m *Manifest) { m.Cases[0].DPR = 0 }},
		{"negative clock", func(m *Manifest) { m.Cases[0].ClockMS = -1 }},
		{"unknown action", func(m *Manifest) { m.Cases[0].Actions = []Action{{Op: "force-color"}} }},
		{"missing target", func(m *Manifest) { m.Cases[0].Actions = []Action{{Op: "hover"}} }},
		{"missing reference", func(m *Manifest) { m.Cases[0].Reference = "" }},
		{"wrong stylesheet hash", func(m *Manifest) { m.StylesheetSHA256 = strings.Repeat("0", 64) }},
		{"path traversal", func(m *Manifest) { m.Cases[0].HTML = "../secrets" }},
		{"unsafe ID", func(m *Manifest) { m.Cases[0].ID = "../outside" }},
		{"invalid font hash", func(m *Manifest) { m.Font.SHA256 = "not-a-hash" }},
		{"wrong NES family", func(m *Manifest) { m.Font.Family = "OpenSans-Regular" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := minimalManifest()
			tt.change(&m)
			if err := m.Validate(); err == nil {
				t.Fatal("incomplete/unsafe manifest accepted")
			}
		})
	}
	if err := minimalManifest().Validate(); err != nil {
		t.Fatalf("bootstrap manifest: %v", err)
	}
}
