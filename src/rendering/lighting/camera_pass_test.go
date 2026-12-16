package lighting

import (
	"encoding/json"
	"testing"
)

func TestCameraPassCatalogAndSnapshots(t *testing.T) {
	kernels := map[uint32]bool{0: true}
	for _, e := range CameraEffects() {
		if kernels[e.Kernel] || len(e.Controls) > 4 {
			t.Fatalf("invalid kernel or controls: %s", e.Key)
		}
		kernels[e.Kernel] = true
		p, err := NewCameraPass("test", e.Key)
		if err != nil {
			t.Fatal(err)
		}
		if e.Key == CameraGraph {
			p.Asset = "00000000-0000-0000-0000-000000000001"
		}
		for i, c := range e.Controls {
			p.Values[i] = c.Max
		}
		s := CameraStack{p}
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var got CameraStack
		if err := json.Unmarshal(raw, &got); err != nil || got != s {
			t.Fatalf("%s did not round trip: %v", raw, err)
		}
		old := got
		got[0].Values[0] = e.Controls[0].Min
		if old != s || got == old {
			t.Fatal("profile snapshots share mutable data")
		}
	}
}

func TestCameraPreviewIsolation(t *testing.T) {
	source, _ := Preset("off")
	program := &CameraProgram{Version: 1}
	preview := program.PreviewProfile(source)
	if !preview.Post.Enabled || source.Post.Enabled || preview.Post.Passes[0].Preview != program || preview.Validate() != nil {
		t.Fatal("invalid preview")
	}
	if _, err := json.Marshal(preview); err == nil {
		t.Fatal("persisted unsaved program")
	}
	if (*CameraProgram)(nil).PreviewProfile(source) != source {
		t.Fatal("ordinary preview changed")
	}
}

func TestCameraStackRejectsInvalidReplacement(t *testing.T) {
	p, _ := NewCameraPass("original", "filmGrain")
	s := CameraStack{p}
	for _, raw := range []string{
		`[{"id":"bad","effect":"cameraEffect","asset":"../outside.material"}]`,
		`[{"id":"bad","effect":"blur","asset":"00000000-0000-0000-0000-000000000001"}]`,
		`[{"effect":"blur"}]`, `[{"id":"x","effect":"blur","params":{"radius":null}}]`,
		`[{"id":"x","effect":"lensDistortion","params":{"zoom":0}}]`,
		`[{}, {}, {}, {}, {}, {}, {}, {}, {}]`, `null`,
	} {
		if json.Unmarshal([]byte(raw), &s) == nil || s != (CameraStack{p}) {
			t.Fatal("accepted or partially applied", raw)
		}
	}
	s[2] = p
	if s.Validate() == nil {
		t.Fatal("noncontiguous list accepted")
	}
}
