package materialstudio

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func TestStateHistoryIsolationAndGestures(t *testing.T) {
	s, err := FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	s.Frames = []GraphFrame{{Label: "Body", Nodes: []string{"opacity"}}}
	base, _ := json.Marshal(s)
	var h History
	ok, err := h.Edit(&s, "", func(n *State) error {
		n.Frames[0].Nodes[0] = "dropped"
		n.Doc.Functions[0].Nodes[0].Ref = ""
		n.Doc.Outputs["opacity"] = "not found"
		Parameter(&n.Doc, "opacity").Range[0] = .3
		return errors.New("failed transaction")
	})
	if err == nil || ok || h.CanUndo() {
		t.Fatal("recorded failed edit")
	}
	for i := range 75 {
		_, err = h.Edit(&s, "opacity", func(n *State) error {
			Parameter(&n.Doc, "opacity").Default[0] = matrix.Float(i) / 100
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !h.Step(&s, false) || h.CanUndo() || !h.CanRedo() {
		t.Fatal("gesture not grouped")
	}
	raw, _ := json.Marshal(s)
	if string(base) != string(raw) {
		t.Fatal("initial contents mutated")
	}
	if !h.Step(&s, true) || Parameter(&s.Doc, "opacity").Default[0] != .74 {
		t.Fatal("redo lost final drag value")
	}
	h.Step(&s, false)
	_, err = h.Edit(&s, "", func(n *State) error { n.Doc.Name = "Branch"; return nil })
	if err != nil || h.CanRedo() {
		t.Fatal("new edit did not discard future")
	}
}

func TestSourceRoundTripAndInvalidAssets(t *testing.T) {
	for _, preset := range Library() {
		t.Run(preset.ID, func(t *testing.T) {
			s, err := FromPreset(preset.ID)
			if err != nil {
				t.Fatal(err)
			}
			s.Skinned = true
			s.Frames = []GraphFrame{{Label: "Notes", Nodes: []string{s.Doc.Nodes[0].ID}}}
			s.Routes = []GraphRoute{{Target: GraphOutput, Position: matrix.Vec2{10, 20}}}
			data, err := json.Marshal(map[string]any{"Studio": s, "ContentID": "saved", "Program": map[string]int{"Version": 1}})
			if err != nil {
				t.Fatal(err)
			}
			got, err := ReadSource(data)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Routes, s.Routes) || !reflect.DeepEqual(got.Frames, s.Frames) || got.PBR != s.PBR || got.Blend != s.Blend || !got.Skinned {
				t.Fatal("lost authoring metadata")
			}
			a, _ := m.Encode(s.Doc)
			b, _ := m.Encode(got.Doc)
			if string(a) != string(b) {
				t.Fatal("material graph changed on load")
			}
		})
	}
	for _, data := range []string{"{", "null", "{}", "{\"Studio\":{}}", "{\"Studio\":{\"document\":{\"version\":1,\"outputs\":{}}}}"} {
		if _, err := ReadSource([]byte(data)); err == nil {
			t.Fatal("accepted", data)
		}
	}
}

func TestExposeAndReuseAcrossMaterials(t *testing.T) {
	s, err := FromPreset("glass")
	if err != nil {
		t.Fatal(err)
	}
	f, err := AddRamp(&s.Doc, true)
	if err != nil {
		t.Fatal(err)
	}
	dst := m.New("Target", m.DomainUnlit)
	dst.Nodes = []m.Node{m.Constant("base", m.Float, .4), {ID: "output", Op: "call", Ref: f, Args: []string{"base"}}}
	dst.Outputs["color"] = "output"
	if err := ImportFunction(&dst, s.Doc, f); err != nil {
		t.Fatal(err)
	}
	if err := ImportFunction(&dst, s.Doc, f); err != nil {
		t.Fatal(err)
	}
	if len(dst.Functions) != 1 {
		t.Fatal("duplicate imported function")
	}
	if err := Expose(&dst, "", "base"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Compile(dst); err != nil {
		t.Fatal(err)
	}
	p := Parameter(&dst, "base")
	if p.Type != m.Float || p.Default[0] != .4 {
		t.Fatal(p)
	}
	other := dst
	other.Functions = slices.Clone(dst.Functions)
	other.Functions[0].Label = "conflict"
	if err := ImportFunction(&other, s.Doc, f); err == nil {
		t.Fatal("overwrote a local edit")
	}
}
