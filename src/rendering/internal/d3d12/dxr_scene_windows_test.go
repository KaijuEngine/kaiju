//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"math"
	"testing"
	"unsafe"
)

// DXR's hit buffers can be exercised on WARP independently of traversal.
// Grow both buffers with their previous uploads still in flight, then patch
// one mesh. Verify the GPU retained the immutable prefixes and index order.
func TestWARPRaySceneBuffers(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	var geometry, atlas RayBuffer
	defer geometry.Close()
	defer atlas.Close()
	vertices := make([]Vertex, 3)
	vertices[0].UV[1] = .75
	a, err := d.NewMesh(vertices, []uint32{2, 0, 1})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := d.NewMesh(make([]Vertex, 1024), []uint32{0, 2, 1})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	const first, n = 3*27 + 3, 3*27 + 3 + 1024*27 + 3
	const count = 300000 // Exercise a dedicated upload for the appended suffix.
	buf, err := d.buffer((count+n)*4, heapReadback, resourceCopyDest)
	if err != nil {
		t.Fatal(err)
	}
	defer release(buf)
	words := make([]uint32, count)
	words[0], words[count-1] = 17, 25
	for frame := range 3 {
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		switch frame {
		case 0:
			if _, err := geometry.UploadMeshes(d, first, 0, []RayMeshCopy{{a, 0}}); err != nil {
				t.Fatal(err)
			}
			if _, err := atlas.Upload(d, words[:1], 0); err != nil {
				t.Fatal(err)
			}
		case 1:
			words[0] = 0
			if _, err := geometry.UploadMeshes(d, n, first, []RayMeshCopy{{b, first}}); err != nil {
				t.Fatal(err)
			}
			if _, err := atlas.Upload(d, words, 1); err != nil {
				t.Fatal(err)
			}
			if _, err := geometry.UploadMeshes(d, n, n, []RayMeshCopy{{b, first + 1}}); err == nil {
				t.Fatal("out of range copy")
			}
		case 2:
			vertices[0].Position[0] = 3
			if err := d.UpdateVertices(a, vertices); err != nil {
				t.Fatal(err)
			}
			if _, err := geometry.UploadMeshes(d, n, n, []RayMeshCopy{{a, 0}}); err != nil {
				t.Fatal(err)
			}
			d.transition(geometry.resource, computeRead, resourceCopySource)
			d.transition(atlas.resource, computeRead, resourceCopySource)
			scalarCall(d.list, 15, buf, 0, geometry.resource, 0, n*4)
			scalarCall(d.list, 15, buf, n*4, atlas.resource, 0, count*4)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.WaitIdle(); err != nil {
		t.Fatal(err)
	}
	raw, err := mapBuffer(buf, (n+count)*4, true)
	if err != nil {
		t.Fatal(err)
	}
	defer scalarCall(buf, 9, 0, 0)
	got := unsafe.Slice((*uint32)(unsafe.Pointer(&raw[0])), n+count)
	if math.Float32frombits(got[0]) != 3 || math.Float32frombits(got[4]) != .75 ||
		got[first-3] != 2 || got[n-2] != 2 || got[n] != 17 || got[n+count-1] != 25 {
		t.Fatal("incorrect scene data", got[0], got[4], got[first-3], got[n-2], got[n], got[n+count-1])
	}
}
