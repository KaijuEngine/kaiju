package authoring

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	terrain "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
)

func TestValidateProjectTerrain(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	report, err := d.ValidateProject(t.Context())
	if err != nil || !report.Valid {
		t.Fatal(report, err)
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["terrains"]; ok {
		t.Fatal("unexpected field on a project without terrain")
	}
	if err := os.Mkdir(filepath.Join(root, "database", "terrain"), 0755); err != nil {
		t.Fatal(err)
	}
	s, err := terrain.New("Meadow", terrain.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Material = assets.MaterialDefinitionPBROpaque
	if err := s.Apply(terrain.Operation{Tool: "rectangle", Segments: 3}); err != nil {
		t.Fatal(err)
	}
	save := func(name string) {
		t.Helper()
		data, err := json.Marshal(s.Doc)
		if err != nil {
			t.Fatal(err)
		}
		write(t, root, "database/terrain/"+name+".terrain.json", string(data))
	}
	save("Meadow")
	write(t, root, "database/terrain/ignore.tmp", "incomplete")
	report, err = d.ValidateProject(t.Context())
	if err != nil || !report.Valid || report.Terrains != 1 || report.Materials != 0 {
		t.Fatal(report, err)
	}
	save("Second")
	s.Doc.ID = "broken"
	s.Doc.Layers[0].Operations = append(s.Doc.Layers[0].Operations, terrain.Operation{Tool: "texture", Radius: 1})
	save("Broken")
	report, err = d.ValidateProject(t.Context())
	if err != nil || report.Valid || report.Terrains != 3 || len(report.Issues) != 2 {
		t.Fatal(report, err)
	}
	if i := report.Issues[0]; i.Path != "database/terrain/Broken.terrain.json" || i.Code != "terrain.invalid" {
		t.Fatal(i)
	}
	if i := report.Issues[1]; i.Path != "database/terrain/Second.terrain.json" || i.Code != "terrain.duplicate" {
		t.Fatal(i)
	}
}

func TestValidateTerrainReferences(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{"Camera.material":{"id":"effect"},"Grass.material":{"id":"grass"}}}`)
	for name, preset := range map[string]string{"Camera": "camera-effect", "Grass": "toon-glass"} {
		state, err := ms.FromPreset(preset)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(struct{ Studio ms.State }{state})
		if err != nil {
			t.Fatal(err)
		}
		write(t, root, "Content/"+name+".material", string(raw))
	}
	d := open(t, root, "")
	s, err := terrain.New("Cliffs", terrain.Mesh{})
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Material = "effect"
	s.Doc.Foliage = []terrain.Foliage{
		{Mesh: "missing", Material: "grass", Density: 1},
		{Mesh: "grass", Material: "missing", Hidden: true},
	}
	p := "Content/World/Mountains/Cliffs.terrain"
	if _, err := db.SaveTerrain(d.Files, d.Cache, s, p); err != nil {
		t.Fatal(err)
	}
	raw, err := d.Files.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	report, err := d.ValidateProject(t.Context())
	if err != nil || report.Valid || report.Terrains != 1 || report.EditableMaterials != 2 || len(report.Issues) != 4 {
		t.Fatal(report, err)
	}
	got := map[string]string{}
	for _, i := range report.Issues {
		if i.Path != p || i.Asset != s.Doc.ID {
			t.Fatal(i)
		}
		got[i.Field] = i.Code
	}
	want := map[string]string{"material": "terrain.material", "foliage[0].mesh": "terrain.mesh", "foliage[1].mesh": "terrain.mesh", "foliage[1].material": "terrain.material"}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	after, err := d.Files.ReadFile(p)
	if err != nil || string(after) != string(raw) {
		t.Fatal("terrain validation wrote to disk", err)
	}
}
