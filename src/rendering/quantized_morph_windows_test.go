// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering_test

import (
	"os"
	"runtime"
	"slices"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func TestQuantizedMorphVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to read back quantized morph vertices")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("KAIJU_RENDERER", rendering.BackendVulkan)
	db, err := assets.NewFileDatabase("../editor/editor_embedded_content/editor_content/renderer/passes")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	w, err := windowing.NewWithOptions("Quantized morph upload", 128, 128, 0, 0, db, nil, windowing.Options{Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	if err := w.InitializeGPU(db); err != nil {
		t.Fatal(err)
	}
	device := w.GpuInstance.PrimaryDevice()
	cache := rendering.NewMeshCache(device, db)
	defer cache.Destroy()

	fixtures, err := assets.NewFileDatabase("loaders/gltfcodec/testdata")
	if err != nil {
		t.Fatal(err)
	}
	defer fixtures.Close()
	res, err := loaders.GLTF("quantized_morph.gltf", fixtures)
	if err != nil {
		t.Fatal(err)
	}
	k := kaiju_mesh.LoadedResultToKaijuMesh(res)[0]
	source := k.CachedMesh(&cache, "quantized")
	instance := cache.Instantiate(source, nil, nil, nil)
	// Read back the actual dynamic vertex buffer after the UV-aware blend,
	// including the transition back to the unchanged base geometry.
	for _, w := range []matrix.Float{.5, 1, 0, .25} {
		if err := cache.SetMorphWeights(instance, []matrix.Float{w}); err != nil {
			t.Fatal(err)
		}
		cache.ProcessPending()
		verts, idx, err := device.MeshRead(instance.MeshId)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(idx, []uint32{0, 1, 2}) || len(verts) != 3 ||
			verts[1].Position != (matrix.Vec3{4 + 2*w, 0, 0}) ||
			verts[2].Position != (matrix.Vec3{0, 4, 2 * w}) ||
			verts[0].UV0 != (matrix.Vec2{0, -2 * w}) ||
			verts[1].UV1() != (matrix.Vec2{4 - 2*w, 4}) {
			t.Fatalf("weight %v: got vertices %v, indices %v", w, verts, idx)
		}
	}
}
