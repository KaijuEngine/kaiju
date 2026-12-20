package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestShadowRingAddressing(t *testing.T) {
	const n = lightDepthMapWidth / shadowPageSize
	var globals GlobalShaderData
	if n != 32 || lightDepthMapHeight != lightDepthMapWidth || MaxCascades != 3 ||
		packedOffset(globals, unsafe.Offsetof(globals.ShadowOrigins)) != 300 || packedOffset(globals, unsafe.Offsetof(globals.CascadePlaneDistances)) != 304 {
		t.Fatal("shadow origin packing disagrees with kaiju.glsl")
	}
	for i := range n * n {
		var word uint32
		for j := range MaxCascades {
			word |= (shadowOrigin{((i + j) % n) * shadowPageSize, ((i/n + j) % n) * shadowPageSize}).pack(j)
		}
		for j := range MaxCascades {
			base := word >> (10 * j)
			if int(base&31) != (i+j)%n || int((base>>5)&31) != (i/n+j)%n {
				t.Fatalf("incorrect shader offset %#x for origin %d cascade %d", word, i, j)
			}
		}
	}
}

func TestShadowRingCoverage(t *testing.T) {
	const n = lightDepthMapWidth / shadowPageSize
	var patches shadowPatches
	check := func(old shadowOrigin, u shadowUpdate) {
		next := old.shift(u)
		patches.prepare(u, next)
		var written [n][n]bool
		for _, p := range patches.patches[:patches.count] {
			r := p.area
			if r.x < 0 || r.y < 0 || r.w <= 0 || r.h <= 0 || r.x+r.w > lightDepthMapWidth || r.y+r.h > lightDepthMapHeight {
				t.Fatalf("out-of-bounds patch %+v", p)
			}
			for y := r.y; y < r.y+r.h; y += shadowPageSize {
				for x := r.x; x < r.x+r.w; x += shadowPageSize {
					lx, ly := x-p.vx, y-p.vy
					if lx < 0 || ly < 0 || lx >= lightDepthMapWidth || ly >= lightDepthMapHeight ||
						(lx+next.x)%lightDepthMapWidth != x || (ly+next.y)%lightDepthMapHeight != y || written[ly/shadowPageSize][lx/shadowPageSize] {
						t.Fatalf("bad viewport or overlapping patch %+v at %+v for %+v", p, next, u)
					}
					written[ly/shadowPageSize][lx/shadowPageSize] = true
				}
			}
		}
		for j := range n {
			for i := range n {
				x, y := i*shadowPageSize, j*shadowPageSize
				ox, oy := x-u.dx, y-u.dy
				changed := ox < 0 || oy < 0 || ox >= lightDepthMapWidth || oy >= lightDepthMapHeight
				if u.dx == 0 && u.dy == 0 {
					changed = x >= u.x && y >= u.y && x < u.x+u.w && y < u.y+u.h
				}
				if written[j][i] != changed || !changed && ((ox+old.x)%lightDepthMapWidth != (x+next.x)%lightDepthMapWidth ||
					(oy+old.y)%lightDepthMapHeight != (y+next.y)%lightDepthMapHeight) {
					t.Fatalf("lost or incorrectly refreshed page %d,%d for %+v from %+v", i, j, u, old)
				}
			}
		}
	}
	base := staticShadowKey{matrix: matrix.Mat4Identity()}
	for dx := 1 - n; dx < n; dx++ {
		for dy := 1 - n; dy < n; dy++ {
			key := base
			key.matrix[12], key.matrix[13] = matrix.Float(dx)*2/n, matrix.Float(dy)*2/n
			u := shadowStrip(base, key)
			check(shadowOrigin{}, u)
			check(shadowOrigin{13 * shadowPageSize, 29 * shadowPageSize}, u)
		}
	}
	local := shadowUpdate{x: shadowPageSize, y: shadowPageSize, w: 5 * shadowPageSize, h: 4 * shadowPageSize}
	origin := shadowOrigin{29 * shadowPageSize, 29 * shadowPageSize}
	check(origin, local)
	if patches.count != 4 {
		t.Fatal("local update did not cross both seams")
	}
	if n := testing.AllocsPerRun(100, func() { patches.prepare(local, origin) }); n != 0 {
		t.Fatalf("allocated %g times", n)
	}
}
