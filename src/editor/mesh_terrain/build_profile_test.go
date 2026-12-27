package mesh_terrain

import (
	"kaijuengine.com/matrix"
	"reflect"
	"testing"
)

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
