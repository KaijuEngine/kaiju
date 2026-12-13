package visibility

import (
	"testing"

	"kaijuengine.com/matrix"
)

type sample struct {
	key             uint32
	depth           matrix.Float
	color           uint32
	numerator, area matrix.Float
}

// Direct triangle traversal with no bins or visibility lookups. Shade every
// covered fragment and apply a late depth test to get the reference image.
func (v view) forward() ([]sample, int) {
	frame := make([]sample, v.width*v.height)
	for i := range frame {
		frame[i].key = background
	}
	fragments := 0
	sun := matrix.Vec3{.7, 1, .45}.Normal()
	unorm := func(x matrix.Float) uint32 {
		return uint32(matrix.Round(max(0, min(1, x)) * 255))
	}
	for id, obj := range v.instances {
		for i := 0; i < len(obj.indices); i += 3 {
			a, b, c := obj.vertices[obj.indices[i]], obj.vertices[obj.indices[i+1]], obj.vertices[obj.indices[i+2]]
			area := (b.x-a.x)*(c.y-a.y) - (c.x-a.x)*(b.y-a.y)
			if area == 0 {
				continue
			}
			include := func(a, b vertex) bool {
				if area < 0 {
					a, b = b, a
				}
				return b.y < a.y || b.y == a.y && b.x > a.x
			}
			ab, bc, ca := include(a, b), include(b, c), include(c, a)
			for y := max(0, min(a.y, b.y, c.y)/16); y <= min(v.height-1, max(a.y, b.y, c.y)/16); y++ {
				for x := max(0, min(a.x, b.x, c.x)/16); x <= min(v.width-1, max(a.x, b.x, c.x)/16); x++ {
					px, py := 16*x+8-a.x, 16*y+8-a.y
					beta := px*(c.y-a.y) - py*(c.x-a.x)
					gamma := py*(b.x-a.x) - px*(b.y-a.y)
					alpha := area - beta - gamma
					if min(alpha, beta, gamma) < 0 && max(alpha, beta, gamma) > 0 {
						continue
					}
					if alpha == 0 && !bc || beta == 0 && !ca || gamma == 0 && !ab {
						continue
					}
					fragments++
					wa, wb, wc := matrix.Float(alpha)*a.invW, matrix.Float(beta)*b.invW, matrix.Float(gamma)*c.invW
					total := wa + wb + wc
					z := total / matrix.Float(area)
					wa, wb, wc = wa/total, wb/total, wc/total
					normal := a.normal.Scale(wa).Add(b.normal.Scale(wb)).Add(c.normal.Scale(wc))
					uv := a.uv.Scale(wa).Add(b.uv.Scale(wb)).Add(c.uv.Scale(wc))
					light := .2 + .8*max(0, normal.Dot(sun)/matrix.Sqrt(max(normal.LengthSquared(), 1e-10)))
					color := unorm(min(uv[0], 1)*light) | unorm(min(uv[1], 1)*light)<<8 | unorm(light)<<16 | 0xff000000
					p := &frame[y*v.width+x]
					num, size := matrix.Abs(total), matrix.Abs(matrix.Float(area))
					if p.key == background || num*p.area > p.numerator*size {
						*p = sample{uint32(id<<shift | i/3), z, color, num, size}
					}
				}
			}
		}
	}
	return frame, fragments
}

// Include a shared edge, a back-facing triangle, a degenerate triangle,
// duplicate depths, varying W and a partially occupied final workgroup.
func overlap() view {
	point := func(x, y int, w, u, v matrix.Float) vertex {
		return vertex{x * 16, y * 16, w, matrix.Vec3Up(), matrix.Vec2{u, v}}
	}
	return view{19, 17, []instance{
		{[]vertex{point(1, 1, .25, 0, 0), point(18, 1, .25, 1, 0), point(18, 16, .25, 1, 1), point(1, 16, .25, 0, 1)}, []uint32{0, 1, 2, 0, 2, 3}},
		{[]vertex{point(3, 3, .5, 0, 0), point(16, 3, 1, 1, 0), point(3, 14, .5, 0, 1)}, []uint32{0, 0, 1, 2, 1, 0, 0, 1, 2}},
	}}
}

func TestOverlappingInstances(t *testing.T) {
	v := overlap()
	frame, _ := v.forward()
	for _, check := range []struct {
		x, y int
		key  uint32
	}{
		{0, 0, background}, {15, 2, 0}, {2, 12, 1}, {5, 5, 1<<shift | 1},
	} {
		if got := frame[check.y*v.width+check.x].key; got != check.key {
			t.Fatalf("pixel %d,%d got key %#x want %#x", check.x, check.y, got, check.key)
		}
	}
	t.Run("Vulkan", v.checkGPU)
}
