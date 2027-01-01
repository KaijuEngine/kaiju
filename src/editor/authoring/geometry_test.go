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

func TestGLTFSourcePrimitiveKeys(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"root","files":{"Modes.gltf":{"id":"modes"}}}`)
	write(t, root, "Content/Modes.gltf", `{"asset":{"version":"2.0"},
    "nodes":[{"mesh":0},{"mesh":1}],"scenes":[{"nodes":[0]},{"nodes":[1]}],
    "meshes":[{"name":"Mesh with POINTS","primitives":[{"attributes":{"POSITION":0},"mode":0}]},
    {"primitives":[{"attributes":{"POSITION":0},"mode":3}]}],
    "buffers":[{"uri":"data:application/octet-stream;base64,AAAAAAAAAAAAAAAAAACAPwAAAAAAAAAA","byteLength":24}],
    "bufferViews":[{"buffer":0,"byteLength":24}],
    "accessors":[{"bufferView":0,"componentType":5126,"count":2,"type":"VEC3","min":[0,0,0],"max":[1,0,0]}]}`)
	d := open(t, root, "")
	for key, topology := range map[string]string{"mesh_with_points": "Points", "mesh_1": "Lines"} {
		id := "modes#mesh=" + key
		mesh, err := d.PreviewGeometry(id)
		if err != nil || mesh.Topology != topology || len(mesh.Indexes) != 2 {
			t.Fatalf("preview %q: %s, %v", key, mesh.Topology, err)
		}
		if _, _, err = d.Geometry(id); err == nil {
			t.Fatalf("accepted %s as a triangle surface", topology)
		}
		data, err := mesh.Serialize()
		if err != nil {
			t.Fatal(err)
		}
		set, err := kaiju_mesh.DeserializeSet(data)
		if err != nil {
			t.Fatal(err)
		}
		back, ok := set.MeshByKey(key)
		if !ok || back.Topology != topology || len(back.Indexes) != 2 {
			t.Fatalf("lost %s during GLB round trip", key)
		}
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
