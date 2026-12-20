//go:build !F64

package rendering

// Single-precision vertices already have the Vulkan layout.
type gpuVertex = Vertex

func cpuVertices(v []gpuVertex) []Vertex { return v }

func copyGPUVertices(dst []gpuVertex, src []Vertex) { copy(dst, src) }

func (q *deformUploadQueue) packVertices(v []Vertex) []gpuVertex { return v }
