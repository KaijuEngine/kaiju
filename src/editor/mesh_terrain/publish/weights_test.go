package publish

import (
	"bytes"
	"encoding/json"
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/stages"
	component "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
	"reflect"
	"testing"
)

func addWeightMaterial(t *testing.T, d *authoring.Document) {
	t.Helper()
	state, err := ms.FromPreset("terrain-weights")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(struct{ Studio ms.State }{state})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.WriteStudio(t.Context(), "Content/Strata.material", "strata", "", raw); err != nil {
		t.Fatal(err)
	}
}

func TestTerrainChannelPublication(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	addWeightMaterial(t, d)
	m, err := mt.Grid(4, 2, 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	m.Weights = map[string][]matrix.Float{}
	names := []string{"Soil", "Gravel", "Grass", "Moss", "Snow", "Wetness"}
	for k, n := range names {
		vals := make([]matrix.Float, len(m.Positions))
		for i := range vals {
			vals[i] = matrix.Float([]int{17, 45, 81, 0, 205, 254}[k]) / 255
		}
		m.Weights[n] = vals
	}
	for range m.Positions {
		m.Colors = append(m.Colors, matrix.Color{.25, .5, .75, 1})
	}
	s, err := mt.New("Cliff", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.TextureChannels = "Soil, Gravel, Grass, Moss, Snow, Wetness"
	s.Doc.ChannelTexelWidth = .25
	s.Doc.GridSize = 2
	if _, err = Compile(d, &s.Doc); err == nil {
		t.Fatal("accepted material without graph slots")
	}
	s.Doc.Material = "strata"
	if err = s.EditBuildProfile("add", "High"); err != nil {
		t.Fatal(err)
	}
	if err = s.Save(d.Files.Root, ""); err != nil {
		t.Fatal(err)
	}
	r, err := Compile(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.WeightMaps) != r.Sections || len(r.WeightMaps[0]) != 2 || r.Sections < 2 {
		t.Fatal(r)
	}
	for i, id := range r.WeightMaps[0] {
		cc, err := d.Cache.Read(id)
		if err != nil {
			t.Fatal(err)
		}
		b, err := d.Files.ReadFile(cc.Path)
		if err != nil {
			t.Fatal(err)
		}
		pixel, err := textures.ReadBaked(b)
		if err != nil || pixel.Format != textures.TextureColorFormatRgbaUnorm {
			t.Fatal(err, id)
		}
		want := [][]byte{{17, 45, 81, 0}, {205, 254, 0, 0}}[i]
		if !bytes.Contains(pixel.Mem, want) {
			t.Fatal("missing channel sample", want)
		}
	}
	if len(d.Stage.Entities) != 0 {
		t.Fatal("compile touched Stage")
	}
	placed, err := Place(d, &s.Doc)
	if err != nil || !reflect.DeepEqual(placed, r) {
		t.Fatal(err, r, placed)
	}
	if err = d.Save(); err != nil {
		t.Fatal(err)
	}
	d2 := openProject(t, root)
	for i, e := range d2.Stage.Entities[0].Children {
		if !reflect.DeepEqual(e.Textures, r.WeightMaps[i]) {
			t.Fatal(i, e.Textures)
		}
		got, err := Convert(d2.Files, d2.Cache, e.Mesh)
		if err != nil || len(got.Colors) == 0 || got.Colors[0] != m.Colors[0] {
			t.Fatal("tint", err)
		}
	}
	s, err = mt.Open(d2.Files.Root, s.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Doc.Profiles[0].ChannelNames(), names) {
		t.Fatal("profile lost names")
	}
	s.Doc.TextureChannels = "Wetness,Grass"
	if _, err = Place(d2, &s.Doc); err == nil {
		t.Fatal("stale weight maps permitted")
	}
	s.Doc.TextureChannels = ""
	if _, err = Publish(d2, &s.Doc); err != nil {
		t.Fatal(err)
	}
	if len(d2.Stage.Entities[0].Children[0].Textures) > 0 {
		t.Fatal("weight maps not retired")
	}
}

func TestPublishKeepsReceiverBindings(t *testing.T) {
	d := openProject(t, newProject(t))
	m, err := mt.Grid(4, 4, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Mossbank", m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Publish(d, &s.Doc); err != nil {
		t.Fatal(err)
	}
	child := &d.Stage.Entities[0].Children[0]
	child.Material = "Granite"
	child.DataBinding = []stages.EntityDataBinding{{RegistraionKey: component.TerrainVTKey(), Fields: map[string]any{"Enabled": false}}}
	for _, receiver := range []bool{true, false} {
		child.DataBinding[0].Fields["Receiver"] = receiver
		if _, err = Publish(d, &s.Doc); err != nil {
			t.Fatal(err)
		}
		child = &d.Stage.Entities[0].Children[0]
		if (child.Material == "Granite") != receiver {
			t.Fatal("receiver material ownership", receiver, child.Material)
		}
	}
}
