//go:build !surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

type cacheSuffixDevice struct{}
type cacheSuffixID struct{}

func (*surfaceVisible) validCacheSuffix(*DrawInstanceViewState, *Mesh) bool { return true }

func (*GPUDevice) EnableSurfaceCacheSuffix() {}
func (*GPUDevice) cacheVertexSuffix(*Mesh, []Vertex, []uint32) ([]uint32, bool) {
	return nil, false
}
func (*GPUDevice) publishCacheSuffix(*Mesh, []uint32, bool) {}
func (*Mesh) invalidateCacheSuffix()                        {}
func (*GPUDevice) releaseCacheSuffix(MeshId)                {}
