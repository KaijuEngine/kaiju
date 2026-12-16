//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() { tests["mesh-upload-batch"] = testMeshUploadBatch }

// Read back the actual GPU buffers. Different lengths and index orders expose
// bad staging offsets even when every mesh happens to draw a plausible shape.
func testMeshUploadBatch(host *engine.Host) {
	cache := host.MeshCache()
	type sample struct {
		mesh    *rendering.Mesh
		verts   []rendering.Vertex
		indices []uint32
	}
	var samples []sample
	for i := range 32 {
		key := fmt.Sprintf("upload-%d", i)
		verts, indices := rendering.MeshQuadData()
		indices = slices.Clone(indices)
		if i%2 == 0 {
			verts, indices = verts[:3], []uint32{0, 1, 2}
		}
		if i%3 == 0 {
			slices.Reverse(indices)
		}
		if i == 16 {
			// Force a flush and a larger staging allocation between small meshes.
			verts = append(verts, make([]rendering.Vertex, 90_000)...)
			verts[len(verts)-1].Position = matrix.Vec3{1, 2, 3}
			indices[0] = uint32(len(verts) - 1)
		}
		verts[0].Position[2] = matrix.Float(i)
		create := cache.Mesh
		if i%5 == 0 {
			create = cache.DynamicMesh
		}
		samples = append(samples, sample{create(key, verts, indices), verts, indices})
	}
	checked := 0
	check := func(device *rendering.GPUDevice) {
		cache.ProcessPending()
		for _, s := range samples {
			verts, indices, err := device.MeshRead(s.mesh.MeshId)
			if err != nil {
				panic(err)
			}
			if !slices.Equal(verts, s.verts) || !slices.Equal(indices, s.indices) {
				panic("mesh upload mismatch for " + s.mesh.Key())
			}
			checked++
		}
	}
	host.RunOnRenderThread(check)
	for i := range samples {
		s := &samples[i]
		s.verts[0].Position[2] += 100
		cache.UpdateMeshVertices(s.mesh.Key(), s.verts)
	}
	host.RunOnRenderThread(check)
	if checked != 2*len(samples) {
		panic("mesh readback did not run")
	}
	fmt.Println("mesh-upload-batch passed")
	os.Exit(0)
}
