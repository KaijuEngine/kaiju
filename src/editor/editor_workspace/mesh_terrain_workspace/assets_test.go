package mesh_terrain_workspace

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func TestTerrainArtistSaveAsAfterExternalEdit(t *testing.T) {
	w, click, _ := inspectorControls(t)
	click("apply")
	if err := w.Save(); err != nil {
		t.Fatal(err)
	}
	root := w.ed.ProjectFileSystem().Root
	original, id := w.session.Path, w.session.Doc.ID
	external, err := mt.Open(root, original)
	if err != nil {
		t.Fatal(err)
	}
	if err := external.Edit(func(d *mt.Document) error { d.Name = "Newer external edit"; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := external.Save(root, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Compile(); err == nil {
		t.Fatal("compiled an obsolete source")
	}
	if err := w.session.Edit(func(d *mt.Document) error { d.Name = "Artist copy"; return nil }); err != nil {
		t.Fatal(err)
	}
	if w.Save() == nil || !w.session.Dirty || w.session.Doc.ID != id || w.session.Path != original {
		t.Fatal("failed save silently replaced edits or the source identity")
	}
	if err := w.SaveAs(); err != nil {
		t.Fatal(err)
	}
	if w.session.Dirty || w.session.Doc.ID == id || w.session.Path != mt.DefaultPath("Artist copy") {
		t.Fatal("copy did not receive an independent identity")
	}
	if err := root.Mkdir(mt.DefaultPath("Folder"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("database/terrain/.backup.terrain.json", []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if list, err := mt.SourcePaths(root); err != nil || !slices.Equal(list, []string{w.session.Path, original}) {
		t.Fatal("source picker included an invalid file or directory", list, err)
	}
	disk, err := mt.Open(root, original)
	if err != nil || disk.Doc.ID != id || disk.Doc.Name != "Newer external edit" {
		t.Fatal("Save As changed the other artist's version", err)
	}
}

func TestTerrainSnapshotExchange(t *testing.T) {
	w, click, _ := inspectorControls(t)
	m, err := mt.Grid(3, 4, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Sections = []int{1, 3}
	m.Colors = []matrix.Color{{.452, 1, .75, .5}, {1, .5, 0, 1}, {}, {}}
	m.NormalGroups = []uint32{1, 1, 0, 2}
	m.Weights = map[string][]matrix.Float{"Clay": {0, .125, .25, 1}}
	m.Pivot = matrix.Vec3{8, -2, 4}
	r := mt.Raster{Width: 2, Height: 2, Values: []matrix.Float{-.25, .5, .12345678, 1.625}}
	dir := t.TempDir()
	for _, tc := range []struct {
		kind, tool, button string
		data               mt.Operation
		bad                []string
	}{
		{"source", "convert", "Mesh", mt.Operation{Tool: "convert", Source: &m}, []string{
			`{"positions":[[1,2]],"indices":[0,0,0]}`,
			`{"positions":[[1,2,3]],"indices":[1,2,3]}`,
			`{"positions":[[1,2,3]],"indices":[0,0,0],"unknown":1}`,
		}},
		{"raster", "heightmap", "Raster", mt.Operation{Tool: "heightmap", Raster: &r}, []string{
			`{"width":2,"height":1,"values":[0]}`,
			`{"width":2,"height":1,"values":[0,null]}`,
			`{"width":1,"height":1,"values":[0]}{}`,
		}},
	} {
		click("tool" + tc.tool)
		for _, mode := range []string{"load", "save"} {
			if b := w.el(mode + tc.button + "JSON"); b.Attribute("data-kind") != tc.kind || b.Attribute("onclick") != "snapshotFile" {
				t.Fatal("missing file control", tc.kind, mode)
			}
		}
		file := filepath.Join(dir, tc.kind+".json")
		if err := writeSnapshot(file, tc.kind, tc.data); err != nil {
			t.Fatal(err)
		}
		if err := w.loadSnapshot(file, tc.kind); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(w.op.Source, tc.data.Source) || !reflect.DeepEqual(w.op.Raster, tc.data.Raster) || w.session.Dirty {
			t.Fatal("lost input data or committed to a layer on import")
		}
		click("preview")
		trial, old := w.preview, w.op
		if trial == nil {
			t.Fatal(w.el("status").InnerLabel().Text())
		}
		for _, bad := range tc.bad {
			if err := os.WriteFile(file, []byte(bad), 0644); err != nil {
				t.Fatal(err)
			}
			if err := w.loadSnapshot(file, tc.kind); err == nil || w.preview != trial || !reflect.DeepEqual(w.op, old) {
				t.Fatal("invalid import changed an active trial", bad)
			}
		}
		if err := writeSnapshot(file, tc.kind, w.op); err != nil {
			t.Fatal(err)
		}
		if err := w.loadSnapshot(file, tc.kind); err != nil || w.preview == trial {
			t.Fatal("valid replacement did not refresh the preview", err)
		}
		click("apply")
		op := w.session.Layer(0).Operations[0]
		if !reflect.DeepEqual(op.Source, tc.data.Source) || !reflect.DeepEqual(op.Raster, tc.data.Raster) {
			t.Fatal("operation lost imported data")
		}
		click("undo")
	}
	if err := writeSnapshot(filepath.Join(dir, "Hill.terrain.json"), "raster", mt.Operation{Tool: "heightmap", Raster: &r}); err == nil {
		t.Fatal("allowed a snapshot to overwrite a terrain document")
	}
}

func TestTerrainAssetPicker(t *testing.T) {
	w, click, submit := inspectorControls(t)
	w.applyAsset("material", "missing")
	w.applyAsset("addPlant", "missing")
	if w.session.Dirty || len(w.session.Doc.Foliage) != 0 || w.session.Doc.Material != "" {
		t.Fatal("a missing asset modified the source")
	}
	w.applyAsset("addPlant", string(rendering.PrimitiveMeshSphere))
	if len(w.session.Doc.Foliage) != 1 || w.session.Doc.Foliage[0].Name != "sphere" {
		t.Fatal("picker did not accept a primitive species")
	}
	w.applyAsset("plantMesh", "plane")
	w.applyAsset("plantMesh", "")
	if w.session.Doc.Foliage[0].Mesh != "plane" {
		t.Fatal("None left a species without geometry")
	}
	w.Undo()
	w.Undo()
	click("toolconvert")
	w.applyAsset("source", "plane")
	mesh := w.op.Source
	w.applyAsset("source", "missing")
	if mesh == nil || w.op.Source != mesh {
		t.Fatal("missing source replaced a valid snapshot")
	}
	w.applyAsset("source", "")
	if w.op.Source != nil {
		t.Fatal("None did not clear source")
	}
	click("toolheightmap")
	files := w.ed.ProjectFileSystem()
	if err := files.MkdirAll("Content", 0755); err != nil {
		t.Fatal(err)
	}
	data, err := textures.EncodeBaked("r16f", 3, 2, []float32{
		0, 0, 0, 1, .25, 0, 0, 1, .5, 0, 0, 1,
		1, 0, 0, 1, .75, 0, 0, 1, -.125, 0, 0, 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	tex := db.CachedContent{Path: "Content/Creek.ktx", Config: db.ContentConfig{ID: "creek", Type: "Texture"}}
	if err := files.WriteFile(tex.Path, data, 0644); err != nil {
		t.Fatal(err)
	}
	w.ed.Cache().IndexCachedContent(tex)
	raw, err := loadImage(filepath.Join(files.Name(), tex.Path), 1024, 1024)
	if err != nil || raw.Values[5] != -.125 {
		t.Fatal(raw, err)
	}
	w.applyAsset("texture", "creek")
	if !reflect.DeepEqual(w.op.Raster, raw) {
		t.Fatal("picker and file import disagree")
	}
	w.applyAsset("texture", "")
	if w.op.Raster != nil {
		t.Fatal("None did not clear the image")
	}
	w.applyAsset("texture", "creek")
	submit("opSegments", "0")
	click("apply")
	if err := w.Save(); err != nil {
		t.Fatal(err)
	}
	reopened, err := mt.Open(files.Root, w.session.Path)
	if err != nil || !reflect.DeepEqual(reopened.Layer(0).Operations[0].Raster, raw) {
		t.Fatal("source did not retain signed samples", err)
	}
}
