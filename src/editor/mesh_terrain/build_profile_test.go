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
	if got := reopened.BuildProfile(); !reflect.DeepEqual(got, p) || got.validate() != nil {
		t.Fatalf("lost proxy settings %+v", got)
	}
	BuildProfile{}.Apply(&reopened)
	if !reflect.DeepEqual(reopened.BuildProfile(), BuildProfile{}) {
		t.Fatal("loading a legacy profile left a proxy active")
	}
}

func TestHLODLevelsValidationAndIsolation(t *testing.T) {
	p := BuildProfile{Name: "High", GridSize: 4, HLODDistance: 10, StreamDistance: 100, HLODLevels: []HLODLevel{
		{CellSize: 16, Distance: 20, EdgeLength: 1},
		{CellSize: 32, Distance: 40, EdgeLength: 2},
		{CellSize: 64, Distance: 80, EdgeLength: 4},
	}}
	d := Document{Profiles: []BuildProfile{p}}
	p.Apply(&d)
	requireEdit(t, d.checkBuildProfiles())
	if all := d.BuildProfile().AllHLODLevels(); len(all) != 4 || all[0].CellSize != 8 || all[3].Distance != 80 {
		t.Fatal(all)
	}
	copy := d.clone(false)
	copy.HLODLevels[1].Distance = 45
	copy.Profiles[0].HLODLevels[1].Distance = 50
	d.ResolveVariant("").HLODLevels[1].Distance = 55
	d.BuildProfile().HLODLevels[1].Distance = 60
	if d.HLODLevels[1].Distance != 40 || p.HLODLevels[1].Distance != 40 {
		t.Fatal("profile or history shares editable levels")
	}
	for i, mutate := range []func(*BuildProfile){
		func(q *BuildProfile) { q.HLODDistance = 0 },
		func(q *BuildProfile) { q.HLODLevels[0].CellSize = 8 },
		func(q *BuildProfile) { q.HLODLevels[1].CellSize = 15 },
		func(q *BuildProfile) { q.HLODLevels[0].Distance = 10 },
		func(q *BuildProfile) { q.HLODLevels[1].Distance = 15 },
		func(q *BuildProfile) { q.StreamDistance = 80 },
		func(q *BuildProfile) { q.HLODLevels[0].EdgeLength = 0 },
		func(q *BuildProfile) { q.HLODLevels[2].EdgeLength = -1 },
		func(q *BuildProfile) {
			q.HLODLevels = append(q.HLODLevels, HLODLevel{Distance: 90, CellSize: 128, EdgeLength: 8})
		},
	} {
		q := p.clone()
		mutate(&q)
		bad := Document{Profiles: []BuildProfile{q}}
		if bad.checkBuildProfiles() == nil {
			t.Fatalf("accepted invalid saved profile %d: %+v", i, q)
		}
		bad.Profiles = nil
		q.Apply(&bad)
		if bad.checkBuildProfiles() == nil {
			t.Fatalf("accepted invalid current settings %d: %+v", i, q)
		}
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
