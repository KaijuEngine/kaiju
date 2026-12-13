package jungle

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestAffineBounds(t *testing.T) {
	// Nonuniform, mirrored, sheared transform in the on-disk order.
	rows := [12]float32{-2, 1, 0, 17, 0, 3, 0, -2, 0, 0, 5, 1}
	b, _ := binary.Append(nil, binary.LittleEndian, rows)
	m := model(b)
	local := geometry.NewAABB(matrix.Vec3{1, 2, 3}, matrix.Vec3{2, 1, 3})
	expected := local.Transform(m)
	c, e := worldBounds(m, local)
	if c != (matrix.Vec3{17, 4, 16}) || c != expected.Center || e != expected.Extent {
		t.Fatalf("world bounds %v %v expected %v", c, e, expected)
	}
}

func TestExportedCamera(t *testing.T) {
	c := Camera{
		Width: 1920, Height: 1080, Near: .1, Far: 1000, VerticalFOV: 22.895192899387926,
		Projection: &[4][4]matrix.Float{{2.77777767}, {0, 4.93827152}, {0, 0, -1.000199914, -0.20002}, {0, 0, -1, 0}},
		Path:       []Pose{{Forward: matrix.Vec3{0, 0, -1}, Up: matrix.Vec3Up()}},
	}
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	c.Projection[0][2] = .01
	if err := c.validate(); err == nil {
		t.Fatal("accepted unreproducible lens shift")
	}
	c.Projection[0][2] = 0
	c.Path[0].Forward = c.Path[0].Up
	if err := c.validate(); err == nil {
		t.Fatal("accepted degenerate camera basis")
	}
}

func TestAssetInventory(t *testing.T) {
	root := t.TempDir()
	s := Scene{root: root, Blender: "5.3.0", SourceSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("zip"))),
		ReferenceImages: []string{"reference.png"}, Credits: "credits.txt",
		Sky:       []json.RawMessage{json.RawMessage(`{"path":"sky.exr"}`)},
		Materials: []Material{{Nodes: []json.RawMessage{json.RawMessage(`{"path":"leaf.png"}`)}}},
		SHA256:    map[string]string{}, AssetSHA256: map[string]string{},
	}
	write := func(name, data string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	}
	write("source.sha256", s.SourceSHA256)
	for _, name := range []string{"cells.bin", "instances.bin", "meshes.bin"} {
		s.SHA256[name] = write(name, name)
	}
	for _, name := range []string{"reference.png", "credits.txt", "sky.exr", "leaf.png"} {
		s.AssetSHA256[name] = write(name, name)
	}
	if err := os.Mkdir(filepath.Join(root, "linear"), 0700); err != nil {
		t.Fatal(err)
	}
	s.LinearSHA256 = map[string]string{"linear/sky.png": write("linear/sky.png", "linear/sky.png")}
	if err := s.Verify(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"reference.png", "credits.txt", "sky.exr", "leaf.png", "linear/sky.png"} {
		write(name, "changed")
		if s.Verify() == nil {
			t.Fatalf("undetected asset change in %s", name)
		}
		write(name, name)
	}
	s.AssetSHA256, s.LinearSHA256 = nil, nil // Original v1 exports did not hash textures.
	if err := s.Verify(); err != nil {
		t.Fatal(err)
	}
	write("source.sha256", "other")
	if s.Verify() == nil {
		t.Fatal("accepted mismatched archive marker")
	}
}

func TestTreeMatchesScan(t *testing.T) {
	s := &Scene{Meshes: []Mesh{{Triangles: 7}, {Triangles: 11}, {}}}
	idx := &Index{}
	for i := range 1500 {
		center := matrix.Vec3{matrix.Float(i%50) - 25, 0, matrix.Float(i/50) - 15}
		if i < 200 {
			center = matrix.Vec3{0, 0, -1}
		}
		idx.objects = append(idx.objects, object{center, matrix.Vec3{.2, .4, .7}, uint32(i % 3), uint32(i)})
	}
	idx.cells = []cell{{end: len(idx.objects)}}
	tree := idx.Tree(s)
	for i := range 20 {
		cam := Camera{Width: 640, Height: 480, Near: .1, Far: 15, VerticalFOV: 60, Path: []Pose{{
			Eye: matrix.Vec3{matrix.Float(i) - 10, 0, 0}, Forward: matrix.Vec3{0, 0, -1}, Up: matrix.Vec3Up(),
		}}}
		f := cam.Frustum(0)
		ref := idx.Cull(s, f, false)
		n, tri := tree.Count(s, f)
		if n != ref.Visible || tri != ref.Triangles {
			t.Fatalf("pose %d: %d/%d vs %+v", i, n, tri, ref)
		}
	}
	if n := testing.AllocsPerRun(100, func() { tree.Count(s, geometry.Frustum{}) }); n != 0 {
		t.Fatalf("tree allocs %v", n)
	}
}

func TestFixture(t *testing.T) {
	root := t.TempDir()
	s := Scene{Version: 1, CellSize: 32, Camera: Camera{Width: 1920, Height: 1080, Near: .1, Far: 100, VerticalFOV: 60, Path: []Pose{{Forward: matrix.Vec3{0, 0, -1}, Up: matrix.Vec3Up()}}},
		Totals: Totals{2, 2, 1, 1, 2}, SHA256: map[string]string{}, Meshes: []Mesh{{Name: "test", Corners: 3, Placements: 2, Triangles: 1, UVLayers: []string{"uv"}, Low: matrix.Vec3{-1, -1, 0}, High: matrix.Vec3{1, 1, 0}, Sections: []Section{{0, -1, 1}}}}}
	write := func(name string, b []byte) {
		if err := os.WriteFile(filepath.Join(root, name), b, 0600); err != nil {
			t.Fatal(err)
		}
		s.SHA256[name] = fmt.Sprintf("%x", sha256.Sum256(b))
	}
	encode := func(b []byte, v any) []byte {
		b, err := binary.Append(b, binary.LittleEndian, v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	verts := []float32{-1, -1, 0, 0, 0, 1, 0, 0, 1, -1, 0, 0, 0, 1, 1, 0, 0, 1, 0, 0, 0, 1, .5, 1}
	write("meshes.bin", encode(encode(nil, verts), []uint32{0, 1, 2}))
	var cells, instances []byte
	for _, z := range []float32{-5, 5} {
		cells = encode(cells, []int32{0, 0, int32(matrix.Floor(z / 32)), 1})
		cells = encode(cells, []float32{-1, -1, z, 1, 1, z})
		instances = encode(instances, uint32(0))
		instances = encode(instances, []float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, z})
	}
	write("cells.bin", cells)
	write("instances.bin", instances)
	b, _ := json.Marshal(s)
	write("scene.json", b)
	scene, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = scene.Verify(); err != nil {
		t.Fatal(err)
	}
	groups, err := scene.AllModels()
	if err != nil || len(groups) != 1 || len(groups[0]) != 2 || groups[0][0][14] != -5 || groups[0][1][14] != 5 {
		t.Fatalf("wrong grouped transforms: %v, %v", groups, err)
	}
	tiers, staged := scene.Camera.Window(0).Tiers(scene.Meshes[0], groups[0])
	if staged != 1 || len(tiers[3].Models) != 1 {
		t.Fatalf("expected one in-frustum level: %v", tiers)
	}
	_, staged = scene.Camera.Window(10).Tiers(scene.Meshes[0], groups[0])
	if staged != 2 {
		t.Fatal("dropped offscreen caster")
	}
	idx, err := scene.Index()
	if err != nil {
		t.Fatal(err)
	}
	v, i, err := scene.Geometry(0)
	if err != nil || len(v) != 3 || i[2] != 2 || v[0].UV0[1] != 1 {
		t.Fatalf("decode %v %v %v", v, i, err)
	}
	var got Visibility
	if allocs := testing.AllocsPerRun(100, func() { got = idx.Cull(scene, scene.Camera.Frustum(0), true) }); allocs != 0 {
		t.Fatalf("%g allocs", allocs)
	}
	if got != (Visibility{1, 1, 1, 1}) {
		t.Fatal(got)
	}
	instances[0] = 1
	write("instances.bin", instances)
	if _, err = scene.AllModels(); err == nil {
		t.Fatal("accepted invalid prototype in grouped stream")
	}
	if scene.Verify() == nil {
		t.Fatal("accepted corrupt data")
	}
	if _, err = scene.Index(); err == nil {
		t.Fatal("accepted invalid prototype")
	}
}
