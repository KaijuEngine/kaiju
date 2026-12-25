// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

type replayVec = matrix.Vec3T[float32]

func replayXYZ(p []uint32) replayVec {
	return replayVec{math.Float32frombits(p[0]), math.Float32frombits(p[1]), math.Float32frombits(p[2])}
}

// Round the products before addition/subtraction, like TinyBVH's SIMD
// intersection. A fused operation can change the winner near a shared edge.
func replayCross(a, b replayVec) replayVec {
	return replayVec{
		float32(a[1]*b[2]) - float32(a[2]*b[1]),
		float32(a[2]*b[0]) - float32(a[0]*b[2]),
		float32(a[0]*b[1]) - float32(a[1]*b[0]),
	}
}

func replayDot(a, b replayVec) float32 {
	return float32(a[0]*b[0]) + float32(a[1]*b[1]) + float32(a[2]*b[2])
}

func replaySlabs(node []uint32, o, d replayVec, limit float32) bool {
	near, far := float32(0), limit
	for k, x := range d {
		lo := math.Float32frombits(node[k]) - o[k]
		hi := math.Float32frombits(node[k+4]) - o[k]
		if x == 0 {
			if lo > 0 || hi < 0 {
				return false
			}
			continue
		}
		a, b := lo/x, hi/x
		near, far = max(near, min(a, b)), min(far, max(a, b))
	}
	return near <= far
}

// Replay the GPU's forward-only traversal using the actual packed buffers.
// The ray segment excludes Limit. A tie inside the segment keeps the lowest
// original face ID, independent of the order in which leaves are visited.
func replayGeometry(g Geometry, ray tinybvh.Ray, shadow bool, budget int) (tinybvh.Hit, bool, int) {
	var o, d replayVec
	for k := range o {
		o[k], d[k] = float32(ray.Origin[k]), float32(ray.Direction[k])
	}
	best := float32(ray.Limit)
	var hit tinybvh.Hit
	found := false
	visits := 0
	for i := 0; i < len(g.Nodes)/8; {
		visits++
		if visits > budget {
			return tinybvh.Hit{}, false, visits // invalid, never a miss
		}
		node := g.Nodes[i*8:][:8]
		if !replaySlabs(node, o, d, best) {
			i = int(node[3])
			continue
		}
		i++
		if node[7] == 0 {
			continue
		}
		id := node[7] - 1
		f := g.Faces[id*12:][:12]
		p0 := replayXYZ(f)
		e1, e2 := replayXYZ(f[4:]).Subtract(p0), replayXYZ(f[8:]).Subtract(p0)
		p := replayCross(d, e2)
		det := replayDot(e1, p)
		if det == 0 {
			continue
		}
		inv := 1 / det
		r := o.Subtract(p0)
		q := replayCross(r, e1)
		u, v := replayDot(r, p)*inv, replayDot(d, q)*inv
		t := replayDot(e2, q) * inv
		if u >= 0 && v >= 0 && u+v <= 1 && t >= 0 && (t < best || found && t == best && id < hit.Prim) {
			hit = tinybvh.Hit{T: matrix.Float(t), U: matrix.Float(u), V: matrix.Float(v), Prim: id, Instance: tinybvh.NoInstance}
			best, found = t, true
			if shadow {
				return hit, true, visits
			}
		}
	}
	return hit, found, visits
}

func checkGeometry(t *testing.T, faces []incident.Triangle) Geometry {
	t.Helper()
	g, err := Build(faces)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) != 8*(2*len(faces)-1) || len(g.Faces) != 12*len(faces) ||
		cap(g.Nodes) != len(g.Nodes) || cap(g.Faces) != len(g.Faces) {
		t.Fatal("unexpected packed size")
	}
	seen := make([]bool, len(faces))
	var walk func(int, int) int
	walk = func(i, depth int) int {
		node := g.Nodes[8*i:][:8]
		lo, hi := replayXYZ(node), replayXYZ(node[4:])
		end := int(node[3])
		if end <= i || end > len(g.Nodes)/8 || depth > 48 {
			t.Fatalf("invalid escape %d or depth %d at %d", end, depth, i)
		}
		if node[7] == 0 {
			child := i + 1
			for range 2 {
				n := g.Nodes[8*child:]
				for k := range 3 {
					if !(lo[k] <= replayXYZ(n)[k] && hi[k] >= replayXYZ(n[4:])[k]) {
						t.Fatalf("child %d escapes parent %d bounds", child, i)
					}
				}
				child = walk(child, depth+1)
			}
			if child != end {
				t.Fatalf("escape %d at %d, expected %d", end, i, child)
			}
			return end
		}
		id := int(node[7] - 1)
		if id >= len(faces) || seen[id] || end != i+1 {
			t.Fatalf("invalid leaf %d at %d", id, i)
		}
		seen[id] = true
		p, f := faces[id].P, g.Faces[12*id:]
		for j, v := range p {
			for k, x := range v {
				if !(lo[k] < float32(x) && float32(x) < hi[k]) || f[j*4+k] != math.Float32bits(float32(x)) {
					t.Fatalf("bad bound or vertex face=%d vertex=%d axis=%d", id, j, k)
				}
			}
		}
		normal := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()
		scale := normal.Abs().Dot(matrix.Vec3Max(p[0].Abs(), p[1].Abs(), p[2].Abs()))
		if f[7] != 0 || f[11] != 0 || matrix.FloatBits == 32 && f[3] != math.Float32bits(float32(max(1e-6, 16*matrix.FloatEpsilon*scale))) {
			t.Fatalf("incorrect lift or face padding %d", id)
		}
		return end
	}
	if walk(0, 0) != len(g.Nodes)/8 || slices.Contains(seen, false) {
		t.Fatal("missing face or node")
	}
	return g
}

func geometryTree(t *testing.T, faces []incident.Triangle) *tinybvh.BVH {
	t.Helper()
	points := make([]matrix.Vec3, 0, 3*len(faces))
	for _, f := range faces {
		points = append(points, f.P[:]...)
	}
	b, err := tinybvh.New(points, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestGeometryRays(t *testing.T) {
	z := matrix.Float(math.Copysign(0, -1))
	f := incident.Triangle{P: [3]matrix.Vec3{{z, 0, 1}, {1, 0, 1}, {0, 1, 1}}}
	g := checkGeometry(t, []incident.Triangle{f})
	tree := geometryTree(t, []incident.Triangle{f})
	for _, tc := range []struct {
		name  string
		o, d  matrix.Vec3
		limit matrix.Float
		hit   bool
	}{
		{"signed zero", matrix.Vec3{}, matrix.Vec3{z, 0, 1}, 2, true},
		{"tiny axis", matrix.Vec3{.25, .25, 0}, matrix.Vec3{-1e-39, 1e-39, 1}, 2, true},
		{"tiny determinant", matrix.Vec3{.25, .25, 0}, matrix.Vec3{0, 0, 0x1p-64}, 0x1p65, true},
		{"outside parallel slab", matrix.Vec3{-1, 0, 0}, matrix.Vec3{z, 0, 1}, 2, false},
		{"parallel to face", matrix.Vec3{0, 0, 1}, matrix.Vec3{1, 0, z}, 2, false},
		{"backward", matrix.Vec3{.25, .25, 0}, matrix.Vec3{0, 0, -1}, 2, false},
		{"on face", matrix.Vec3{.25, .25, 1}, matrix.Vec3{0, 0, 1}, 1, true},
		{"unblocked endpoint", matrix.Vec3{.5, .5, 0}, matrix.Vec3{0, 0, 1}, 1, false},
		{"before lamp", matrix.Vec3{.25, .25, 0}, matrix.Vec3{0, 0, 2}, 1, true},
		{"past lamp", matrix.Vec3{.25, .25, 0}, matrix.Vec3{0, 0, .5}, 1, false},
		{"front hit", matrix.Vec3{.25, .25, 2}, matrix.Vec3{z, 0, -2}, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := tinybvh.Ray{Origin: tc.o, Direction: tc.d, Limit: tc.limit}
			h, ok, visits := replayGeometry(g, r, false, MaxVisits)
			want, found := tree.Intersect(r)
			_, shadow, checks := replayGeometry(g, r, true, MaxVisits)
			if visits != 1 || checks != 1 || found != tc.hit || ok != found || h != want || shadow != tc.hit || shadow != tree.IsOccluded(r) {
				t.Fatalf("hit=%+v %t shadow=%t TinyBVH=%+v %t expected=%t", h, ok, shadow, want, found, tc.hit)
			}
		})
	}
	// Deliberately visit the higher ID first. Equal depth is eligible for
	// a tie break only after a hit has shortened the original segment.
	g = checkGeometry(t, []incident.Triangle{f, f})
	g.Nodes[15], g.Nodes[23] = g.Nodes[23], g.Nodes[15]
	h, ok, visits := replayGeometry(g, tinybvh.Ray{Direction: matrix.Vec3{0, 0, 1}, Limit: 2}, false, MaxVisits)
	if !ok || visits != 3 || h.Prim != 0 || h.T != 1 {
		t.Fatal("tie depended on traversal order", h)
	}
}

func TestGeometryLimits(t *testing.T) {
	valid := incident.Triangle{P: [3]matrix.Vec3{{-1e6, -1e6, 1e6}, {0, 1e6, 1e6}, {1e6, -1e6, 1e6}}}
	for _, x := range []matrix.Float{1e6 + 1, -1e6 - 1, matrix.Float(math.NaN()), matrix.Float(math.Inf(-1))} {
		bad := valid
		bad.P[2][1] = x
		if g, err := Build([]incident.Triangle{valid, bad}); err == nil || g.Nodes != nil || g.Faces != nil {
			t.Fatal("accepted invalid position", x)
		}
	}
	faces := make([]incident.Triangle, 65537)
	for _, bad := range [][]incident.Triangle{nil, faces[:1], faces} {
		if _, err := Build(bad); err == nil {
			t.Fatal("accepted invalid input", len(bad))
		}
	}
	for i := range faces {
		faces[i] = valid
	}
	if _, err := Build(faces); err == nil {
		t.Fatal("exceeded face limit")
	}
	// Coincident centers force the balanced fallback at every level.
	g := checkGeometry(t, faces[:65536])
	if size := 4 * (len(g.Nodes) + len(g.Faces)); size != 7340000 {
		t.Fatal("unexpected maximum geometry size", size)
	}
	// A tree fitting the storage cap need not fit the traversal cap.
	ray := tinybvh.Ray{Direction: matrix.Vec3{0, 0, 1}, Limit: 4e6}
	if _, ok, n := replayGeometry(g, ray, false, MaxVisits); ok || n != MaxVisits+1 {
		t.Fatal("published a partial hit after traversal exhaustion")
	}
}

// At a shared contact plane TinyBVH's broad phase can prune a coincident
// surface after a previous hit. Inspect *both* primitives in isolation and
// exhaustively recompute the packed winner without any subtree rejection.
// These are still primitive and potentially lighting disagreements.
func checkGeometryContact(t *testing.T, faces []incident.Triangle, g Geometry, r tinybvh.Ray, got, want tinybvh.Hit) {
	t.Helper()
	a, b := faces[got.Prim].P, faces[want.Prim].P
	coplanar := false
	for k := range 3 {
		x := a[0][k]
		if x == a[1][k] && x == a[2][k] && x == b[0][k] && x == b[1][k] && x == b[2][k] {
			coplanar = true
		}
	}
	if !coplanar || got.T > want.T || got.T == want.T && got.Prim > want.Prim ||
		math.Float32bits(float32(want.T))-math.Float32bits(float32(got.T)) > 4 {
		t.Fatalf("non-contact mismatch: ray %+v packed %+v TinyBVH %+v", r, got, want)
	}
	for _, h := range []tinybvh.Hit{got, want} {
		isolated, ok := geometryTree(t, faces[h.Prim:h.Prim+1]).Intersect(r)
		isolated.Prim = h.Prim
		if !ok || isolated != h {
			t.Fatalf("isolated TinyBVH %+v %t disagrees with %+v", isolated, ok, h)
		}
	}
	// Give every node the common root bounds, so every leaf is visited.
	g.Nodes = slices.Clone(g.Nodes)
	for i := 8; i < len(g.Nodes); i += 8 {
		copy(g.Nodes[i:i+3], g.Nodes[:3])
		copy(g.Nodes[i+4:i+7], g.Nodes[4:7])
	}
	if best, ok, visits := replayGeometry(g, r, false, len(g.Nodes)/8); !ok || best != got || visits != len(g.Nodes)/8 {
		t.Fatal("packed winner differs from exhaustive traversal", got, best)
	}
}

func challengeGeometry(t *testing.T, faces []incident.Triangle) {
	t.Helper()
	g := checkGeometry(t, faces)
	tree := geometryTree(t, faces)
	again, err := Build(faces)
	if err != nil || !slices.Equal(g.Nodes, again.Nodes) || !slices.Equal(g.Faces, again.Faces) {
		t.Fatal("unstable build", err)
	}
	if matrix.FloatBits != 32 {
		t.Skip("bitwise challenge requires binary32 TinyBVH")
	}
	rng := rand.New(rand.NewPCG(0x1487, 0xa023))
	component := func() matrix.Float { return 6*matrix.Float(rng.Float32()) - 3 }
	hits, ties := 0, 0
	peak, peakShadow := 0, 0
	for i := range 4096 {
		origin := matrix.Vec3{component(), component(), component()}
		p := faces[rng.IntN(len(faces))].P
		point := p[0].Scale(.5).Add(p[1].Scale(.25)).Add(p[2].Scale(.25))
		r := tinybvh.Ray{Origin: origin, Direction: point.Subtract(origin), Limit: math.MaxFloat32}
		if i%2 == 1 {
			r.Direction = r.Direction.Scale(1.5)
			r.Limit = 1
		}
		want, found := tree.Intersect(r)
		got, ok, visits := replayGeometry(g, r, false, MaxVisits)
		_, shadow, checks := replayGeometry(g, r, true, MaxVisits)
		peak, peakShadow = max(peak, visits), max(peakShadow, checks)
		if visits > MaxVisits || checks > MaxVisits {
			t.Fatalf("ray %d exceeds traversal limit", i)
		}
		if found != ok || shadow != ok || shadow != tree.IsOccluded(r) || got.Prim == want.Prim && got != want {
			t.Fatalf("ray %d %+v packed %+v %t shadow=%t TinyBVH %+v %t", i, r, got, ok, shadow, want, found)
		}
		if ok {
			hits++
			if got.Prim != want.Prim {
				t.Logf("ray %d packed %+v TinyBVH %+v", i, got, want)
				checkGeometryContact(t, faces, g, r, got, want)
				ties++
			}
		}
	}
	if hits == 0 {
		t.Fatal("challenge missed all faces")
	}
	t.Logf("%d faces, %d bytes, %d/4096 hits, %d coplanar ID differences", len(faces), 4*(len(g.Nodes)+len(g.Faces)), hits, ties)
	t.Logf("peak visits: closest %d, any %d", peak, peakShadow)
}

func TestGeometryAgainstTinyBVH(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x89c4, 0x3012))
	faces := make([]incident.Triangle, 1024)
	for i := range faces {
		center := matrix.Vec3{matrix.Float(rng.Float32()*6) - 3, matrix.Float(rng.Float32()*6) - 3, matrix.Float(rng.Float32()*6) - 3}
		for j := range faces[i].P {
			faces[i].P[j] = center.Add(matrix.Vec3{matrix.Float(rng.Float32()), matrix.Float(rng.Float32()), matrix.Float(rng.Float32())})
		}
	}
	challengeGeometry(t, faces)
}

func TestGeometrySaved(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to chartcheck.py outputs")
	}
	for _, name := range []string{"ceramic", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var scene struct {
				Objects []struct {
					Positions   []matrix.Vec3
					Indices     []uint32
					Translation matrix.Vec3
				}
			}
			if err := json.Unmarshal(data, &scene); err != nil {
				t.Fatal(err)
			}
			var faces []incident.Triangle
			for _, obj := range scene.Objects {
				for j := 0; j < len(obj.Indices); j += 3 {
					var f incident.Triangle
					for k := range f.P {
						f.P[k] = obj.Positions[obj.Indices[j+k]].Add(obj.Translation)
					}
					faces = append(faces, f)
				}
			}
			challengeGeometry(t, faces)
		})
	}
}
