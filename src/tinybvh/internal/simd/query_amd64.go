//go:build !purego

package simd

import "golang.org/x/sys/cpu"

var queryAVX2 = cpu.X86.HasAVX2

func Backend() string {
	if queryAVX2 {
		return "avx2"
	}
	return "sse2"
}

//go:noescape
func boxSSE2(b *Boxes, r *Ray, near *[8]Float) uint32

//go:noescape
func packetBoxSSE2(r *Rays, b *[2][3]Float, near *[8]Float) uint32

//go:noescape
func triangleSSE2(tri *Tris, r *Ray, h *Hits) uint32

//go:noescape
func packetTriangleSSE2(r *Rays, tri *[3][3]Float, h *Hits) uint32
