package content_database

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/rendering/virtual_geometry/fixture"
)

func TestVirtualizedGeometryImportAndReimport(t *testing.T) {
	root, dir := newConfigFS(t)
	var arch kaiju_mesh.KaijuMeshSet
	for i, name := range []string{"left", "right"} {
		verts, indices := fixture.Arch(64, i)
		arch.Meshes = append(arch.Meshes, kaiju_mesh.KaijuMesh{Key: name, Name: name, Verts: verts, Indexes: indices})
	}
	raw, err := arch.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "Content/arch.glb", raw)
	writeFile(t, dir, "Content/triangle.obj", []byte("o Triangle\nv 0 0 0\nv 1 0 0\nv 0 1 0\nvt 0 0\nvn 0 0 1\nf 1/1/1 2/1/1 3/1/1\n"))
	cache := New()
	check := func(name string, enabled bool, mode string) CachedContent {
		t.Helper()
		cc, err := cache.Resolve(name)
		if err != nil || cc.Missing || cc.Config.Mesh == nil || cc.Config.Mesh.VirtualizedGeometry != mode {
			t.Fatalf("%s config: %#v, %v", name, cc, err)
		}
		product, err := root.ReadFile(cc.Product)
		if err != nil {
			t.Fatal(err)
		}
		set, err := kaiju_mesh.DeserializeSet(product)
		if err != nil {
			t.Fatal(err)
		}
		for i, mesh := range set.Meshes {
			if (mesh.VirtualizedGeometry != nil) != enabled {
				t.Fatalf("%s, section %d, expected enabled=%t, mode %q", name, i, enabled, mode)
			}
			if name == "arch.glb" && !slices.Equal(mesh.Indexes, arch.Meshes[i].Indexes) {
				t.Fatal("source mesh changed")
			}
		}
		return cc
	}
	rebuild := func() {
		t.Helper()
		if err := cache.Build(root); err != nil {
			t.Fatal(err)
		}
	}
	override := func(cc CachedContent, mode string) {
		t.Helper()
		cc.Config.Mesh.VirtualizedGeometry = mode
		if err := WriteConfig(cc.Path, cc.Config, root); err != nil {
			t.Fatal(err)
		}
	}
	rebuild()
	left := check("arch.glb", true, "") // exactly 8,192 triangles across two sections
	small := check("triangle.obj", false, "")
	writeFile(t, dir, pfs.ProjectConfigFile, []byte(`{"VirtualizedGeometry":{"Enabled":false}}`))
	rebuild()
	check("arch.glb", false, "")
	override(left, "Enabled")
	override(small, "Enabled")
	rebuild()
	check("arch.glb", true, "Enabled")
	check("triangle.obj", true, "Enabled")
	override(left, "Disabled")
	override(small, "")
	writeFile(t, dir, pfs.ProjectConfigFile, []byte(`{"VirtualizedGeometry":{"MinimumTriangles":1}}`))
	rebuild()
	check("arch.glb", false, "Disabled")
	check("triangle.obj", true, "")
	input := cache.history[small.Id()].Conversion.Input
	writeFile(t, dir, pfs.ProjectConfigFile, []byte(`{"VirtualizedGeometry":{"MinimumTriangles":1,"PixelError":3}}`))
	rebuild()
	if cache.history[small.Id()].Conversion.Input != input {
		t.Fatal("runtime settings invalidated mesh cache")
	}
	if original, err := root.ReadFile(left.Path); err != nil || !bytes.Equal(original, raw) {
		t.Fatal("source was modified", err)
	}
	if err := cache.WriteDebugIndex(root, "entry", "stage"); err != nil {
		t.Fatal(err)
	}
	config, err := root.ReadFile(pfs.DebugFolder + "/" + vg.SettingsKey)
	if err != nil {
		t.Fatal(err)
	}
	var settings vg.Settings
	if err := json.Unmarshal(config, &settings); err != nil || settings.PixelError != 3 || !settings.Enabled {
		t.Fatal(settings, err)
	}
}

func TestVirtualizedGeometryFolderInheritance(t *testing.T) {
	root, dir := newConfigFS(t)
	cache := New()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const parent = "Content/Models"
	const child = parent + "/Props"
	const arch = child + "/arch.glb"
	const obj = parent + "/triangle.obj"
	verts, indices := fixture.Arch(64, 0)
	data, err := (kaiju_mesh.KaijuMesh{Name: "Arch", Verts: verts, Indexes: indices}).Serialize()
	must(err)
	writeFile(t, dir, arch, data)
	writeFile(t, dir, obj, []byte("o Triangle\nv 0 0 0\nv 1 0 0\nv 0 1 0\nvt 0 0\nvn 0 0 1\nf 1/1/1 2/1/1 3/1/1\n"))
	folder := func(path, mode string) {
		t.Helper()
		m, err := ReadManifest(root, path)
		must(err)
		m.Defaults.VirtualizedGeometry = mode
		must(WriteManifest(root, path, m))
		must(cache.Build(root))
	}
	check := func(path, folderMode, assetMode string, enabled bool) CachedContent {
		t.Helper()
		cc, err := cache.Resolve(path)
		must(err)
		if cc.Missing || cc.Config.Mesh == nil || cc.Config.Mesh.VirtualizedGeometry != assetMode || cc.Defaults.VirtualizedGeometry != folderMode {
			t.Fatalf("unexpected configuration for %s: %+v", path, cc)
		}
		raw, err := root.ReadFile(cc.Product)
		must(err)
		mesh, err := kaiju_mesh.Deserialize(raw)
		must(err)
		if (mesh.VirtualizedGeometry != nil) != enabled {
			t.Fatalf("%s expected cooked=%t", path, enabled)
		}
		return cc
	}
	// Both sources are below the project threshold.
	folder(parent, "Enabled")
	check(obj, "Enabled", "", true)
	check(arch, "Enabled", "", true)
	folder(child, "Disabled")
	cc := check(arch, "Disabled", "", false)
	input := cache.history[cc.Id()].Conversion.Input
	folder(parent, "Disabled")
	check(obj, "Disabled", "", false)
	if cache.history[cc.Id()].Conversion.Input != input {
		t.Fatal("parent edit invalidated a nested override")
	}
	cc.Config.Mesh.VirtualizedGeometry = "Enabled"
	must(WriteConfig(cc.Path, cc.Config, root))
	must(cache.Build(root))
	cc = check(arch, "Disabled", "Enabled", true)
	input = cache.history[cc.Id()].Conversion.Input
	folder(child, "")
	folder(parent, "")
	check(arch, "", "Enabled", true)
	if cache.history[cc.Id()].Conversion.Input != input {
		t.Fatal("folder edit invalidated an asset override")
	}
	cc.Config.Mesh.VirtualizedGeometry = ""
	must(WriteConfig(cc.Path, cc.Config, root))
	must(cache.Build(root))
	check(arch, "", "", false)
}

func TestVirtualizedGeometryExclusions(t *testing.T) {
	doc := map[string]any{"accessors": []any{map[string]any{"count": 24576}}}
	node := map[string]any{}
	primitive := map[string]any{"indices": 0, "material": 0}
	for _, mode := range []string{"BLEND", "MASK", "OPAQUE"} {
		doc["materials"] = []any{map[string]any{"alphaMode": mode}}
		if got, masked := meshGeometryTriangles(doc, node, primitive); (got == 8192) != (mode != "BLEND") || masked != (mode == "MASK") {
			t.Fatalf("%s: %d, masked=%t", mode, got, masked)
		}
	}
	node["skin"] = 0
	if got, _ := meshGeometryTriangles(doc, node, primitive); got > 0 {
		t.Fatal("eligible skin")
	}
	delete(node, "skin")
	primitive["targets"] = []any{map[string]any{}}
	if got, _ := meshGeometryTriangles(doc, node, primitive); got > 0 {
		t.Fatal("eligible morph")
	}
	delete(primitive, "targets")
	primitive["mode"] = 1
	if got, _ := meshGeometryTriangles(doc, node, primitive); got > 0 {
		t.Fatal("eligible lines")
	}
}
