package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/shaderbuild"
	"kaijuengine.com/rendering/spirv"
)

func TestSharedOutputs(t *testing.T) {
	b := bundle{make(map[string]recipe), make(map[string][]byte)}
	r := recipe{Source: "test.vert", Output: "test.vert.spv"}
	data := []byte{1}
	for range 2 {
		if err := b.add(".", r, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.add(".", r, []byte{2}); err == nil {
		t.Fatal("accepted mismatched binaries")
	}
	r.Debug = true
	if err := b.add(".", r, data); err == nil {
		t.Fatal("accepted conflicting debug settings")
	}
}

func TestRollback(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := os.WriteFile(a, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	err := publish(map[string][]byte{
		a: []byte("new"), b: []byte("new"),
		filepath.Join(dir, "missing", "c"): []byte("new"),
	})
	if err == nil {
		t.Fatal("expected a write error")
	}
	if data, err := os.ReadFile(a); err != nil || string(data) != "old" {
		t.Fatalf("failed to restore previous output: %q, %v", data, err)
	}
	if _, err := os.Stat(b); !os.IsNotExist(err) {
		t.Errorf("unexpected output after failure: %v", err)
	}
}

// Offline check of the exact modules and serialized interfaces used at runtime.
// Compiling source again here would miss a stale or misnamed embedded binary.
func TestEmbeddedRecipes(t *testing.T) {
	root := filepath.Join("../..", renderer)
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	b := bundle{make(map[string]recipe), make(map[string][]byte)}
	check := func(r recipe) []byte {
		t.Helper()
		read(filepath.Join(root, "src", r.Source))
		code := read(filepath.Join(root, "spv", r.Output))
		if err := b.add(root, r, code); err != nil {
			t.Fatal(err)
		}
		return code
	}
	paths, err := filepath.Glob(filepath.Join(root, "shaders", "*.shader"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("listing shaders: %v", err)
	}
	names := make(map[string]string)
	for _, path := range paths {
		var d rendering.ShaderData
		raw := read(path)
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if other, ok := names[d.Name]; ok {
			t.Errorf("%s and %s share cache name %q", other, path, d.Name)
		}
		names[d.Name] = path
		stages := make(map[string][]byte)
		for _, s := range shaderbuild.Stages(&d) {
			if s.Path != "" || *s.SPV != "" {
				stages[s.Name] = check(recipe{s.Path, s.Flags, *s.SPV, d.EnableDebug})
			}
		}
		if err := rendering.ReflectShader(&d, stages); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, g := range d.LayoutGroups {
			for _, l := range g.Layouts {
				if l.Kind == spirv.UniformBuffer {
					checkGlobalLayout(t, d.Name+" "+g.Type, l.Block)
				}
			}
		}
		if regenerated, err := json.Marshal(d); err != nil || !bytes.Equal(regenerated, raw) {
			t.Errorf("%s: saved metadata differs from SPIR-V, run go run ./generators/spirv from src", path)
		}
	}
	var extra []recipe
	if err := json.Unmarshal(standalone, &extra); err != nil {
		t.Fatal(err)
	}
	for _, r := range extra {
		check(r)
	}
	modules, err := filepath.Glob(filepath.Join(root, "spv", "*.spv"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range modules {
		if _, ok := b.recipes[path]; !ok {
			t.Errorf("no recipe for %s", path)
		}
	}
}

// Use declaration order because optimized modules do not keep member names.
// Compare each stock stage independently, including stages using inc_vertex.inl.
func checkGlobalLayout(t *testing.T, name string, block *spirv.Block) {
	t.Helper()
	var g rendering.GlobalShaderData
	offsets := [...]uintptr{
		unsafe.Offsetof(g.View), unsafe.Offsetof(g.Projection),
		unsafe.Offsetof(g.UIView), unsafe.Offsetof(g.UIProjection),
		unsafe.Offsetof(g.CameraPosition), unsafe.Offsetof(g.UICameraPosition),
		unsafe.Offsetof(g.Time), unsafe.Offsetof(g.ScreenSize),
		unsafe.Offsetof(g.CascadeCount), unsafe.Offsetof(g.ShadowOrigins),
		unsafe.Offsetof(g.CascadePlaneDistances),
		unsafe.Offsetof(g.VertLights), unsafe.Offsetof(g.LightInfos),
		unsafe.Offsetof(g.SceneSky), unsafe.Offsetof(g.SceneHorizon),
		unsafe.Offsetof(g.SceneGround), unsafe.Offsetof(g.SceneSun),
		unsafe.Offsetof(g.SceneSunRadiance), unsafe.Offsetof(g.SceneIndirect),
		unsafe.Offsetof(g.ClusterParams), unsafe.Offsetof(g.ClusterMasks),
		unsafe.Offsetof(g.SkyGrids), unsafe.Offsetof(g.SkyParams), unsafe.Offsetof(g.SkyTint),
	}
	if block.End != uint64(unsafe.Sizeof(g)) || len(block.Type.Members) != len(offsets) {
		t.Fatalf("%s: global layout spans %d bytes and %d members, expected %d and %d",
			name, block.End, len(block.Type.Members), unsafe.Sizeof(g), len(offsets))
	}
	for i, m := range block.Type.Members {
		if m.Offset == nil || uintptr(*m.Offset) != offsets[i] {
			t.Errorf("%s: global member %d (%s) must start at byte %d", name, i, m.Name, offsets[i])
		}
	}
	lights, infos := block.Type.Members[11].Type, block.Type.Members[12].Type
	if uintptr(lights.ArrayStride) != unsafe.Sizeof(g.VertLights[0]) || uintptr(infos.ArrayStride) != unsafe.Sizeof(g.LightInfos[0]) {
		t.Errorf("%s: incompatible light strides %d, %d", name, lights.ArrayStride, infos.ArrayStride)
	}
}
