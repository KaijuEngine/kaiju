package editor_settings

import (
	"bytes"
	"encoding/json"
	"testing"

	"kaijuengine.com/rendering"
)

func TestStagePreviewPreferences(t *testing.T) {
	for input, want := range map[string]string{
		"{}":                          StagePreviewAsk,
		`{"StagePreview":"other"}`:    StagePreviewAsk,
		`{"StagePreview":"standard"}`: StagePreviewStandard,
		`{"StagePreview":"faster"}`:   StagePreviewFaster,
	} {
		data := []byte(input)
		for range 2 {
			var s Settings
			if err := s.decodeSettings(json.NewDecoder(bytes.NewReader(data))); err != nil {
				t.Fatal(err)
			}
			if s.StagePreview != want {
				t.Fatalf("%s: got %q, want %q", input, s.StagePreview, want)
			}
			var err error
			data, err = json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestViewDistancePreferences(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  float32
	}{
		{`{"EditorCamera":{"FlySpeed":20}}`, 10000},
		{`{"EditorCamera":{"ViewDistance":0}}`, 10000},
		{`{"EditorCamera":{"ViewDistance":-50}}`, 10000},
		{`{"EditorCamera":{"ViewDistance":1e8}}`, 10000},
		{`{"EditorCamera":{"ViewDistance":750.5},"ViewportGrid":{"spacing":0}}`, 750.5},
	} {
		data := []byte(tc.input)
		for range 2 {
			var s Settings
			s.setDefaults()
			if err := s.decodeSettings(json.NewDecoder(bytes.NewReader(data))); err != nil {
				t.Fatal(err)
			}
			if s.EditorCamera.ViewDistance != tc.want || s.SavedViewportDisplay().ViewDistance != tc.want {
				t.Fatalf("%s: camera distance %v, want %v", tc.input, s.EditorCamera.ViewDistance, tc.want)
			}
			var err error
			data, err = json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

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
	d.Markers.Cameras = false
	d.Markers.Occlusion, d.Markers.Size = "occluded", 36
	data, err = json.Marshal(Settings{ShowGrid: false, ViewportGrid: d.Grid, ViewportMarkers: d.Markers})
	if err != nil {
		t.Fatal(err)
	}
	if got := decode(data); got != d {
		t.Errorf("marker preferences lost, got %#v", got)
	}
	if got := decode([]byte(`{"ViewportGrid":{"spacing":0},"ViewportMarkers":{"size":32}}`)); got.Markers.Size != 32 {
		t.Fatal("invalid grid discarded valid marker preferences")
	}
}
