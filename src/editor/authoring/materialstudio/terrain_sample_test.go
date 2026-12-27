package materialstudio

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func TestTerrainSampleAllPages(t *testing.T) {
	s := State{Doc: m.New("Basalt", m.DomainSurface), Blend: "opaque"}
	s.Doc.Nodes = []m.Node{m.Constant("base", m.Color, .2, .1, .3)}
	s.Doc.Outputs["color"] = "base"
	names := make([]string, 24)
	for i := range names {
		names[i] = fmt.Sprintf("Rock %d", i+1)
	}
	var edits []Edit
	sum := ""
	for _, i := range []int{23, 16, 12, 8, 4, 0} {
		id := fmt.Sprintf("weight%d", i)
		edits = append(edits, Edit{Op: "terrain.sample", Source: names[i], ID: id, TerrainChannels: names})
		if sum != "" {
			node := m.Apply("sum"+id, "max", sum, id)
			edits = append(edits, Edit{Op: "node.add", Node: &node})
			sum = node.ID
		} else {
			sum = id
		}
	}
	edits = append(edits, Edit{Op: "connect", Target: GraphOutput, Pin: "roughness", Source: sum})
	next := studioPatch(t, s, edits...)
	data, err := json.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	var reopened State
	if err = json.Unmarshal(data, &reopened); err != nil {
		t.Fatal(err)
	}
	program, err := m.Compile(reopened.Doc)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := program.RendererLayout()
	if err != nil || len(layout.Samplers) != 6 {
		t.Fatal(err, layout)
	}
	for i, pair := range layout.Samplers {
		want := fmt.Sprintf("atlas%d", i)
		if pair.Texture.Name != want || pair.Texture.Type != m.Texture2D || pair.Sampler.Name != "filter" || reopened.Doc.Parameters[i].ID != want {
			t.Fatal("invalid binding order", pair)
		}
	}
	last := FindNode(&reopened.Doc, "", "weight23")
	if last.Op != "w" || last.Label != "Rock 24" || FindNode(&reopened.Doc, "", last.Args[0]).Op != "sample_level" {
		t.Fatal(last)
	}
}

func TestTerrainSampleExistingGraph(t *testing.T) {
	s := studioPreset(t, "terrain-weights")
	names := []string{"Soil", "Gravel", "Grass", "Moss", "Snow", "Wetness"}
	add := Edit{Op: "terrain.sample", Source: "Wetness", ID: "bank", TerrainChannels: names, Position: &[2]matrix.Float{9, 7}}
	next := studioPatch(t, s, add)
	n := FindNode(&next.Doc, "", "bank")
	if len(next.Doc.Nodes) != len(s.Doc.Nodes)+1 || len(next.Doc.Parameters) != len(s.Doc.Parameters) || n.Op != "y" || n.Args[0] != "atlas1Weights" || n.Position != *add.Position {
		t.Fatal("expected one new scalar referencing the existing sample", n)
	}
	if !reflect.DeepEqual(next.Doc.Nodes[:len(s.Doc.Nodes)], s.Doc.Nodes) {
		t.Fatal("existing graph changed")
	}
	if _, err := Patch(next, []Edit{add}, nil, nil); err == nil {
		t.Fatal("duplicate id accepted")
	}
	if _, err := Patch(s, []Edit{{Op: "terrain.sample", ID: "bad", Source: "Dry", TerrainChannels: names}}, nil, nil); err == nil {
		t.Fatal("unknown channel accepted")
	}
	Parameter(&s.Doc, "atlas0").Type = m.ColorTexture
	if _, err := AddTerrainSample(&s.Doc, names, "Soil", "", nil); err == nil {
		t.Fatal("overwrote a color slot")
	}
}
