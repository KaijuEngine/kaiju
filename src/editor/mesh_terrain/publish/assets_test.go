package publish

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"path"
	"reflect"
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestTerrainRepublishProtectsArtistComponents(t *testing.T) {
	d := openProject(t, newProject(t))
	m, err := mt.Grid(2, 2, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Grove", m)
	if err != nil {
		t.Fatal(err)
	}
	s.Doc.Collision = true
	s.Doc.Foliage = []mt.Foliage{{Mesh: "plane"}}
	if err := s.EditFoliage(0, mt.FoliageEdit{Action: "single", Center: matrix.Vec3{0, 1, 0}}); err != nil {
		t.Fatal(err)
	}
	result, err := Publish(d, &s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	root := &d.Stage.Entities[0]
	extra := entity{Id: result.Root + "/handmade", Name: "Trail marker", Scale: matrix.Vec3One()}
	root.Children = append(root.Children, extra)
	if _, err := Place(d, &s.Doc); err != nil || d.Stage.Entities[0].Children[0].Id != extra.Id {
		t.Fatal("lost artist child with a related ID", err)
	}
	section := &d.Stage.Entities[0].Children[1]
	section.DataBinding[0].Fields["Shape"] = int(physics.ShapeBox)
	before := d.Clone()
	if _, err := Place(d, &s.Doc); err == nil || !reflect.DeepEqual(before.Stage, d.Stage) {
		t.Fatal("overwrote an artist-authored box collider")
	}
	s.Doc.Collision = false
	if _, err := Place(d, &s.Doc); err != nil || len(d.Stage.Entities[0].Children[1].DataBinding) != 1 {
		t.Fatal("disabling generated collision removed a custom collider", err)
	}
	plant := &d.Stage.Entities[0].Children[2]
	plant.DataBinding = before.Stage.Entities[0].Children[1].DataBinding
	plant.DataBinding[0].Fields["Shape"] = int(physics.ShapeMesh)
	plant.DataBinding[0].Fields["AssetKey"] = plant.Mesh
	s.Doc.Foliage = nil
	if _, err := Place(d, &s.Doc); err == nil || len(d.Stage.Entities[0].Children) != 3 {
		t.Fatal("removing foliage silently deleted an attached rigidbody")
	}
}

func TestTerrainEmbeddedImage(t *testing.T) {
	d := openProject(t, newProject(t))
	img := image.NewGray(image.Rect(0, 0, 2, 2))
	img.Pix[2] = 255
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	cfg := db.ContentConfig{ID: fmt.Sprintf("%x", sha256.Sum256([]byte("model\x00embedded_0")))[:32], LinkedId: "model", Type: "Texture", Variant: "embedded_0"}
	product := fmt.Sprintf("%s/products/%x", pfs.EditorCache, sha256.Sum256(b.Bytes()))
	if err := d.Files.MkdirAll(path.Dir(product), 0755); err != nil {
		t.Fatal(err)
	}
	if err := d.Files.WriteFile(product, b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	d.Cache.IndexCachedContent(db.CachedContent{Path: "Content/Model.glb", Product: product, Virtual: true, Config: cfg})
	r, err := ReadRaster(d.Files, d.Cache, "", cfg.ID, 0, 0)
	if err != nil || r.Values[2] != 1 {
		t.Fatal("embedded picker input", r, err)
	}
	if err := d.Files.WriteFile(product, []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRaster(d.Files, d.Cache, "", cfg.ID, 0, 0); err == nil || r.Values[2] != 1 {
		t.Fatal("accepted a changed product or lost the captured sample")
	}
}

func TestTerrainPrimitiveFoliage(t *testing.T) {
	root := newProject(t)
	d := openProject(t, root)
	m, err := mt.Grid(4, 4, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := mt.New("Primitive grove", m)
	if err != nil {
		t.Fatal(err)
	}
	cache := rendering.NewMeshCache(nil, nil)
	for i, key := range []string{"texturable_cube", "plane", "sphere", "cylinder", "capsule", "cone", "arrow"} {
		primitive, _, _ := d.TerrainPrimitive(key)
		if mesh, err := d.PreviewMesh(&cache, key); err != nil || mesh.Key() != primitive {
			t.Fatal("primitive preview", key, err)
		}
		if _, err := Convert(d.Files, d.Cache, key); err != nil {
			t.Fatal("primitive source", key, err)
		}
		s.Doc.Foliage = append(s.Doc.Foliage, mt.Foliage{Mesh: key})
		if err := s.EditFoliage(i, mt.FoliageEdit{Action: "single", Center: matrix.Vec3{0, 1, 0}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Save(d.Files.Root, ""); err != nil {
		t.Fatal(err)
	}
	if result, err := Publish(d, &s.Doc); err != nil || result.Foliage != len(s.Doc.Foliage) {
		t.Fatal(result, err)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	reopened := openProject(t, root)
	for i, e := range reopened.Stage.Entities[0].Children[1:] {
		key, name, ok := d.TerrainPrimitive(s.Doc.Foliage[i].Mesh)
		if !ok || e.Mesh != key || e.Name != name {
			t.Fatalf("lost primitive %q after reopen", e.Name)
		}
	}
}
