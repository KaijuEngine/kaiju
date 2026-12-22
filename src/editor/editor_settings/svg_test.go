package editor_settings

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestSVGEditorPreference(t *testing.T) {
	var s Settings
	if err := s.decodeSettings(json.NewDecoder(strings.NewReader(`{"CodeEditor":"edit-source"}`))); err != nil {
		t.Fatal(err)
	}
	if got := s.EffectiveSVGEditor(); got != "edit-source" {
		t.Fatalf("existing settings should fall back to the code editor, got %q", got)
	}
	s.SVGEditor = "Tools and Apps/inkscape"
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var loaded Settings
	if err := loaded.decodeSettings(json.NewDecoder(bytes.NewReader(data))); err != nil {
		t.Fatal(err)
	}
	if got := loaded.EffectiveSVGEditor(); got != s.SVGEditor {
		t.Fatalf("editor command changed after reload, got %q", got)
	}
}
