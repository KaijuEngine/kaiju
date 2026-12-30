package authoring

import (
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestGeometry(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"root","files":{"Triangle.obj":{"id":"triangle"}}}`)
	write(t, root, "Content/Triangle.obj", `o Tri
usemtl Mat
v 0 0 0
v 1 0 0
v 0 1 0
vt 0 0
vt 1 0
vt 0 1
vn 0 0 1
vn 0 0 1
vn 0 0 1
f 1/1/1 2/2/2 3/3/3`)
	d := open(t, root, "")
	for _, key := range []string{"plane", string(rendering.PrimitiveMeshSphere), "triangle", "triangle#mesh=tri"} {
		verts, indices, err := d.Geometry(key)
		if err != nil || len(verts) == 0 || len(indices) == 0 {
			t.Fatalf("geometry %q: %d verts, %d indices, %v", key, len(verts), len(indices), err)
		}
	}
	for _, key := range []string{"unknown", "triangle#mesh=missing"} {
		if _, _, err := d.Geometry(key); err == nil {
			t.Fatalf("resolved invalid mesh %q", key)
		}
	}
	cache := rendering.NewMeshCache(nil, nil)
	preview, err := d.PreviewMesh(&cache, "Content/Triangle.obj#mesh=tri")
	if err != nil || preview == nil {
		t.Fatalf("preview from project files failed: %v", err)
	}
	if byID, err := d.PreviewMesh(&cache, "triangle#mesh=tri"); err != nil || byID != preview {
		t.Fatalf("preview did not reuse cached submesh: %v", err)
	}
	if _, err := d.PreviewMesh(&cache, "triangle#mesh=missing"); err == nil {
		t.Fatal("preview accepted missing submesh")
	}
	// A GI walk can encounter paths, IDs and submesh names for one model.
	sets := map[string]kaiju_mesh.KaijuMeshSet{}
	first, _, err := d.geometryCached("triangle", sets)
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := d.geometryCached("Content/Triangle.obj#mesh=tri", sets)
	if err != nil || len(sets) != 1 || &first[0] != &other[0] {
		t.Fatalf("geometry did not reuse the source model: %v", err)
	}
	if _, _, err := d.geometryCached("triangle#mesh=missing", sets); err == nil {
		t.Fatal("cached model accepted missing submesh")
	}
	if _, _, err := d.geometryCached("plane", sets); err != nil || len(sets) != 1 {
		t.Fatalf("primitive should bypass project mesh lookup: %v", err)
	}
}

func TestMeshFilesConstrainCompanions(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "private.bin", "unrelated")
	write(t, dir, "Content/other.txt", "unrelated")
	write(t, dir, "Content/companion.bin", "data")
	root, err := os.OpenRoot(filepath.Join(dir, "Content"))
	if err != nil {
		t.Fatal(err)
	}
	m := meshFiles{root, "test.gltf"}
	defer m.Close()
	for _, name := range []string{"../private.bin", filepath.Join(dir, "private.bin"), "other.txt", "../database/project.json"} {
		if _, err := m.Read(name); err == nil {
			t.Fatalf("unexpected mesh access %q", name)
		}
	}
	if got, err := m.ReadText("companion.bin"); err != nil || got != "data" {
		t.Fatal(got, err)
	}
}

func TestBadGeometryRejected(t *testing.T) {
	dir := fixture(t)
	write(t, dir, "Content/.kaiju.json", `{"id":"root","files":{"Bad.glb":{"id":"bad"}}}`)
	write(t, dir, "Content/Bad.glb", "glTF12345678\xff\xff\x00\x00JSON")
	d := open(t, dir, "")
	if _, _, err := d.Geometry("bad"); err == nil {
		t.Fatal("truncated mesh accepted")
	}
}
