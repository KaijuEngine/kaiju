//go:build !purego && (amd64 || arm64)

package simd

// Pair tests a ray against adjacent binary nodes. Coordinates start at
// scalar offsets 0,4 and 8,12. Each set bit gives a valid near distance.
//
//go:noescape
func Pair(nodes *[16]Float, r *Ray, near *[2]Float) uint32

// Box4 and Triangle4 operate on only the first four lanes.
//
//go:noescape
func Box4(b *Boxes, r *Ray, near *[8]Float) uint32

//go:noescape
func Triangle4(tri *Tris, r *Ray, h *Hits) uint32

// Box tests one ray against eight closed boxes, returning entry times >= 0.
//
//go:noescape
func Box(b *Boxes, r *Ray, near *[8]Float) uint32

// PacketBox tests eight rays against one box (min, max).
//
//go:noescape
func PacketBox(r *Rays, b *[2][3]Float, near *[8]Float) uint32

// Triangle tests one ray against eight two-sided triangles, 0 <= t < Limit.
//
//go:noescape
func Triangle(tri *Tris, r *Ray, h *Hits) uint32

// PacketTriangle tests eight rays against one triangle (A, B-A, C-A).
//
//go:noescape
func PacketTriangle(r *Rays, tri *[3][3]Float, h *Hits) uint32
