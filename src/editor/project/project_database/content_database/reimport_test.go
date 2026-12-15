package content_database

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func exportTestGLB(t *testing.T, names ...[2]string) []byte {
	t.Helper()
	gltf, bin := multiMeshGLTFFixture(t)
	var doc map[string]any
	if err := json.Unmarshal([]byte(gltf), &doc); err != nil {
		t.Fatal(err)
	}
	delete(doc["buffers"].([]any)[0].(map[string]any), "uri")
	primitive := doc["meshes"].([]any)[0].(map[string]any)["primitives"]
	var nodes, meshes []any
	var indices []int
	for i, name := range names {
		nodes = append(nodes, map[string]any{"name": name[0], "mesh": i})
		meshes = append(meshes, map[string]any{"name": name[1], "primitives": primitive})
		indices = append(indices, i)
	}
	doc["nodes"], doc["meshes"] = nodes, meshes
	doc["scenes"].([]any)[0].(map[string]any)["nodes"] = indices
	data, err := meshFastEncodeGLB(doc, bin)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestOfflineDebugIndexUsesConvertedGLB(t *testing.T) {
	root, dir := newConfigFS(t)
	cache := New()
	const file = "Content/models/Nocturne.glb"
	writeFile(t, dir, file, exportTestGLB(t, [2]string{"Vault", "Door"}))
	if err := cache.Build(root); err != nil {
		t.Fatal(err)
	}
	cc, err := cache.Resolve(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := RefreshDebugIndex(root, "entryPointStage", "main"); err != nil {
		t.Fatal(err)
	}
	before, err := root.ReadFile(".kaiju/debug/paths.json")
	var paths map[string]string
	if err != nil || json.Unmarshal(before, &paths) != nil || cc.Product == "" || paths[cc.Id()] != cc.Product || paths[file] != cc.Product {
		t.Fatalf("expected a converted model, got %s: %v", before, err)
	}
	writeFile(t, dir, file, []byte("partial export"))
	if err := RefreshDebugIndex(root, "entryPointStage", "main"); err == nil || !strings.Contains(err.Error(), file) {
		t.Fatalf("missing stale model error: %v", err)
	}
	if after, err := root.ReadFile(".kaiju/debug/paths.json"); err != nil || !bytes.Equal(before, after) {
		t.Fatal("replaced last good debug index", err)
	}
}

func TestGLBReexportRecovery(t *testing.T) {
	root, dir := newConfigFS(t)
	cache := New()
	const file = "Content/models/Nocturne.glb"
	refresh := func(data []byte) CachedContent {
		t.Helper()
		writeFile(t, dir, file, data)
		if err := cache.Build(root); err != nil {
			t.Fatal(err)
		}
		cc, err := cache.Resolve(file)
		if err != nil {
			t.Fatal(err)
		}
		return cc
	}
	original := exportTestGLB(t, [2]string{"Guard", "Coat"}, [2]string{"Vault", "Door"})
	first := refresh(original)
	if err := cache.CheckConversions(); err != nil {
		t.Fatal(err)
	}
	first.Config.Mesh.Submeshes[0].Material = "custom.material"
	if err := WriteConfig(file, first.Config, root); err != nil {
		t.Fatal(err)
	}
	lastGood, err := root.ReadFile(first.Product)
	if err != nil {
		t.Fatal(err)
	}
	// A partially written Blender export can be observed during a scan.
	bad := refresh(original[:20])
	if err := cache.CheckConversions(); err == nil || !strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), "glb length") {
		t.Fatalf("expected path and importer error, got %v", err)
	}
	if !bad.Missing || first.Id() != bad.Id() {
		t.Fatal("failed import lost the manifest identity")
	}
	if got, err := root.ReadFile(first.Product); err != nil || !bytes.Equal(lastGood, got) {
		t.Fatal("failed import clobbered last good product", err)
	}
	next := refresh(exportTestGLB(t, [2]string{"Gem", "Diamond"}, [2]string{"Officer", "Coat"}))
	if err := cache.CheckConversions(); err != nil {
		t.Fatal(err)
	}
	subs := next.Config.Mesh.Submeshes
	if next.Missing || next.Id() != first.Id() || len(subs) != 3 ||
		subs[1].Key != first.Config.Mesh.Submeshes[0].Key || subs[1].Material != "custom.material" ||
		subs[2].Key != first.Config.Mesh.Submeshes[1].Key || !subs[2].Missing {
		t.Fatalf("lost identity on re-export: %+v", subs)
	}
	// A manual reimport after a failed refresh must also clear the failure.
	refresh(original[:20])
	writeFile(t, dir, file, original)
	if _, err := Reimport(first.Id(), root, &cache); err != nil {
		t.Fatal(err)
	}
	if err := cache.CheckConversions(); err != nil {
		t.Fatal(err)
	}
	repaired, err := cache.Read(first.Id())
	if err != nil || repaired.Missing || repaired.Config.Mesh.Submeshes[1].Missing {
		t.Fatalf("reimport did not restore the deleted part: %+v %v", repaired, err)
	}
	writeFile(t, dir, file, original[:20])
	if _, err := Reimport(first.Id(), root, &cache); err == nil || cache.CheckConversions() == nil {
		t.Fatal("manual reimport failure was not reported")
	}
	if err := root.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := cache.Build(root); err != nil {
		t.Fatal(err)
	}
	if err := cache.CheckConversions(); err != nil {
		t.Fatal("deleted source was treated as a failed conversion", err)
	}
}

func TestGLBReexportReorderedCollidingNames(t *testing.T) {
	root, dir := newConfigFS(t)
	cache := New()
	const path = "Content/Guards.glb"
	first := [2]string{"Guard", "Body"}
	second := [2]string{"Guard 2", "Body"}
	third := [2]string{"Guard!", "Body"}
	before := map[string]MeshSubmeshConfig{}
	for i, names := range [][][2]string{{first, second, third}, {third, first, second}} {
		writeFile(t, dir, path, exportTestGLB(t, names...))
		if err := cache.Build(root); err != nil {
			t.Fatal(err)
		}
		if err := cache.CheckConversions(); err != nil {
			t.Fatal(err)
		}
		cc, err := cache.Resolve(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(cc.Config.Mesh.Submeshes) != 3 {
			t.Fatal(cc.Config.Mesh.Submeshes)
		}
		seen := map[string]bool{}
		for j := range cc.Config.Mesh.Submeshes {
			sub := &cc.Config.Mesh.Submeshes[j]
			if sub.NodeName != names[j][0] {
				t.Fatalf("stale export at %d: got %s, want %s", j, sub.NodeName, names[j][0])
			}
			if seen[sub.Key] || sub.Missing {
				t.Fatal("duplicate or missing key", sub)
			}
			seen[sub.Key] = true
			if i == 0 {
				sub.Material = sub.NodeName + ".material"
				before[sub.NodeName] = *sub
			} else if want := before[sub.NodeName]; sub.Key != want.Key || sub.Material != want.Material {
				t.Fatalf("node %q changed binding: %+v, want %+v", sub.NodeName, *sub, want)
			}
		}
		if i == 0 {
			if err := WriteConfig(path, cc.Config, root); err != nil {
				t.Fatal(err)
			}
		}
	}
}
