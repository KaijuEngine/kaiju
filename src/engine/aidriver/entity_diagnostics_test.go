package aidriver

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestEntityDiagnosticDiscoveryAndGuards(t *testing.T) {
	s := NewSession(&engine.Host{Window: &windowing.Window{}})
	h := s.Handler()
	for _, name := range []string{"game.inspect_entity", "game.assert_entity", "game.assert_visible"} {
		if !slices.Contains(s.Capabilities, name) || len(s.Help(name)) == 0 {
			t.Fatalf("missing %s", name)
		}
		raw, _ := json.Marshal(session.Args{"query": name})
		_, err := h(t.Context(), "inspect", raw)
		want := "unknown inspection"
		if name == "game.inspect_entity" {
			want = "entity id"
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal(name, err)
		}
	}
	for call, want := range map[string]string{
		"inspect_entity{id='key',name='key'}":                       "one entity",
		"assert_entity{name='key',active=false,rendered=false}":     "game.pause",
		"assert_entity{id='key'}":                                   "supply active",
		"assert_visible{name='key',minimumPixels=0}":                "positive",
		"assert_visible{name='key',maximumPixels=0}":                "game.pause",
		"assert_visible{id='key',tolerance=255}":                    "tolerance",
		"assert_visible{id='key',foo=true}":                         "unknown field",
		"assert_visible{id='key',minimumPixels=10,maximumPixels=5}": "maximumPixels",
	} {
		raw, _ := json.Marshal(session.Args{"script": "return kaiju.game." + call})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal(call, err)
		}
	}
}

func TestDiagnosticImageEvidence(t *testing.T) {
	a := diagnosticFrame{width: 2, height: 1, pixels: []byte{255, 0, 0, 255, 0, 0, 0, 255}}
	b := diagnosticFrame{width: 2, height: 1, pixels: []byte{0, 0, 0, 255, 0, 2, 0, 0}}
	shots := [3]diagnosticFrame{a, b, a}
	if n, err := countChangedPixels(shots, 2, nil); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if n, err := countChangedPixels([3]diagnosticFrame{a, a, a}, 0, nil); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	shots[2] = b
	if n, err := countChangedPixels(shots, 2, &CheckpointRegion{X: 1, Width: 1, Height: 1}); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err := countChangedPixels(shots, 2, nil); err == nil {
		t.Fatal("accepted unstable frames")
	}
	shots[2].height = 2
	if _, err := countChangedPixels(shots, 2, nil); err == nil {
		t.Fatal("accepted resize")
	}
}

func TestEntityExpectations(t *testing.T) {
	h := engine.NewHost("diagnostic", nil, nil)
	e := engine.NewEntity(h.WorkGroup())
	e.SetName("Key")
	h.SetEntityId(e, "key")
	e.Deactivate()
	d := inspectDrawings(h, e)
	if d.Active || d.Name != "Key" || len(d.Warnings) == 0 {
		t.Fatal(d)
	}
	r := entityCheck{ID: "key", Active: new(false), ActiveDrawings: new(0), Rendered: new(false)}
	if err := r.validate("game.assert_entity"); err != nil {
		t.Fatal(err)
	}
	d.ChangedPixels = new(0)
	if err := r.check(d); err != nil {
		t.Fatal(err)
	}
	d.ChangedPixels = new(1)
	if err := r.check(d); err == nil {
		t.Fatal("ignored visible pixels")
	}
	d.ChangedPixels = nil
	d.ActiveDrawings = 1
	if err := r.check(d); err == nil {
		t.Fatal("ignored active drawing")
	}
	d.Drawings = []rendering.TransformDrawing{{Active: true}}
	d.Active = true
	if err := r.check(d); err == nil || !strings.Contains(err.Error(), "active=false") {
		t.Fatal(err)
	}
}
