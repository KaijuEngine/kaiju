//go:build purego || (!amd64 && !arm64)

package simd

func Pair(nodes *[16]Float, r *Ray, near *[2]Float) uint32 { return pairScalar(nodes, r, near) }

func Box4(b *Boxes, r *Ray, near *[8]Float) uint32 { return boxLanes(b, r, near, 4) }
func Triangle4(tri *Tris, r *Ray, h *Hits) uint32  { return triangleLanes(tri, r, h, 4) }

func Backend() string                             { return "scalar" }
func Box(b *Boxes, r *Ray, near *[8]Float) uint32 { return boxScalar(b, r, near) }
func PacketBox(r *Rays, b *[2][3]Float, near *[8]Float) uint32 {
	return packetBoxScalar(r, b, near)
}
func Triangle(tri *Tris, r *Ray, h *Hits) uint32 { return triangleScalar(tri, r, h) }
func PacketTriangle(r *Rays, tri *[3][3]Float, h *Hits) uint32 {
	return packetTriangleScalar(r, tri, h)
}
