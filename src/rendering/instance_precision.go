//go:build !F64

package rendering

import (
	"unsafe"

	"kaijuengine.com/matrix"
)

// In the default build the CPU representation already matches Vulkan.
type gpuMat4 = matrix.Mat4
type instancePacker struct{}
type skinUpload struct{}

func (*instancePacker) pointer(d DrawInstance, _ int) unsafe.Pointer { return d.DataPointer() }
func (*skinUpload) pointer(m []matrix.Mat4) unsafe.Pointer {
	return unsafe.Pointer(unsafe.SliceData(m))
}
func packMat4(m matrix.Mat4) gpuMat4                                { return m }
func packMatrices(dst []gpuMat4, src []matrix.Mat4) int             { return copy(dst, src) }
func appendMatrices(dst []matrix.Mat4, src []gpuMat4) []matrix.Mat4 { return append(dst, src...) }

func readMat4(src []byte) (m matrix.Mat4) {
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&m)), mat4Size), src)
	return
}
