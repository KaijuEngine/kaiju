package editor_settings

import (
	"bytes"
	"encoding/json"
	"testing"

	"kaijuengine.com/rendering"
)

func TestGridPreferences(t *testing.T) {
	decode := func(data []byte) rendering.ViewportDisplay {
		var s Settings
		s.setDefaults()
		if err := s.decodeSettings(json.NewDecoder(bytes.NewReader(data))); err != nil {
			t.Fatal(err)
		}
		return s.SavedViewportDisplay()
	}
	d := rendering.DefaultViewportDisplay()
	d.Grid.Visible = false
	if decode([]byte(`{"ShowGrid":false}`)) != d || decode([]byte(`{"ShowGrid":false,"ViewportGrid":{"spacing":0}}`)) != d {
		t.Fatal("ShowGrid and defaults should survive missing or invalid grid settings")
	}
	d.Grid.Scale = "fixed"
	d.Grid.Spacing = .125
	d.Grid.Opacity = 0
	d.Grid.Axes = false
	data, err := json.Marshal(Settings{ShowGrid: false, ViewportGrid: d.Grid})
	if err != nil {
		t.Fatal(err)
	}
	if got := decode(data); got != d {
		t.Errorf("expected %#v, got %#v", d, got)
	}
}
