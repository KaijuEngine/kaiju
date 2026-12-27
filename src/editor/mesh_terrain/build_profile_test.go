package mesh_terrain

import (
	"encoding/json"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func TestHLODProfile(t *testing.T) {
	for _, p := range []BuildProfile{
		{HLODDistance: -1}, {HLODCellSize: -1}, {HLODEdgeLength: -1},
		{HLODDistance: 20, StreamDistance: 20}, {HLODDistance: 20, StreamDistance: 18},
	} {
		if p.validate() == nil {
			t.Fatalf("accepted invalid proxy profile %+v", p)
		}
	}
	var d Document
	p := BuildProfile{HLODDistance: 20, HLODCellSize: 3, HLODEdgeLength: 1.5, StreamDistance: 100}
	p.Apply(&d)
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var reopened Document
	if err = json.Unmarshal(raw, &reopened); err != nil {
		t.Fatal(err)
	}
	if got := reopened.BuildProfile(); got != p || got.validate() != nil {
		t.Fatalf("lost proxy settings %+v", got)
	}
	BuildProfile{}.Apply(&reopened)
	if reopened.BuildProfile() != (BuildProfile{}) {
		t.Fatal("loading a legacy profile left a proxy active")
	}
}

func TestProfileGridAndChannelOutput(t *testing.T) {
	m := Mesh{Positions: []matrix.Vec3{{-1, 0, -1}, {-1, 0, 1}, {1, 0, 1}, {1, 0, -1}},
		Indices: []uint32{0, 1, 2, 0, 2, 3}, Sections: []int{9, 9}, Weights: map[string][]matrix.Float{"ice": {0, .25, .5, 1}}}
	before := m.Clone()
	p := BuildProfile{GridSize: 2, OutputChannels: ",ice,,ice"}
	out, err := p.Prepare(m)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m, before) || out.Sections[0] != 9 || out.Sections[1] == 9 || out.Colors[1] != (matrix.Color{1, .25, 1, .25}) || out.Weights != nil {
		t.Fatal(out, m)
	}
	p.OutputChannels = "missing"
	if _, err = p.Prepare(m); err == nil {
		t.Fatal("accepted invalid weights")
	}
}
