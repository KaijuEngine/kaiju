//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// StandardCamera.initializeValues, NewLight(Point), pointShadowSize and
// light_depth.shaderpipeline. The raster and sampler reflect world Y.
const (
	pointNear matrix.Float = .01
	pointFar  matrix.Float = 50
	pointSize              = 512
)

type pointCube struct {
	eye   matrix.Vec3
	tree  *tinybvh.BVH
	depth []uint32 // zero means not traced, D16 + 1 otherwise
	trace *[4]pointWitness
}

type pointWitness struct {
	ray                      matrix.Vec3
	projected, weight, depth matrix.Float
	clear                    bool
}

func pointZ(w matrix.Float) matrix.Float {
	return pointFar / (pointFar - pointNear) * (1 - pointNear/w)
}

// Work in the Vulkan cube sampler's signed S,T,major basis. Each signed
// one-based component picks an axis of the reflected world direction.
var pointSTW = [6][3]int{{-3, -2, 1}, {3, -2, -1}, {1, 3, 2}, {1, -3, -2}, {1, -2, 3}, {-1, -2, -3}}

func pointAxis(k int) (int, matrix.Float) {
	if k < 0 {
		return -k - 1, -1
	}
	return k - 1, 1
}

func pointFace(d matrix.Vec3) (face int, u, v, w matrix.Float) {
	a := d.Abs()
	i := 0
	if a[1] > a[i] {
		i = 1
	}
	if a[2] > a[i] {
		i = 2
	}
	face, w = i*2, a[i]
	if d[i] < 0 {
		face++
	}
	coord := func(k int) matrix.Float {
		j, s := pointAxis(k)
		return s*d[j]*(256/w) + 255.5
	}
	return face, coord(pointSTW[face][0]), coord(pointSTW[face][1]), w
}

func pointTexel(face, x, y int) (q matrix.Vec3) {
	for i, v := range [3]matrix.Float{(matrix.Float(x) - 255.5) / 256, (matrix.Float(y) - 255.5) / 256, 1} {
		j, s := pointAxis(pointSTW[face][i])
		q[j] = v * s
	}
	return q
}

func pointNearest(x matrix.Float) int { return min(511, max(0, int(x+.5))) }

func (c *pointCube) sample(face, x, y int) (matrix.Vec3, matrix.Float) {
	q := pointTexel(face, x, y)
	if x < 0 || y < 0 || x >= 512 || y >= 512 {
		// Cross one edge, then reselect the adjacent face's first row.
		f, u, v, _ := pointFace(q)
		face, x, y = f, pointNearest(u), pointNearest(v)
		q = pointTexel(face, x, y)
	}
	q[1] = -q[1]
	slot := &c.depth[(face*pointSize+y)*pointSize+x]
	if *slot == 0 {
		r := tinybvh.Ray{Origin: c.eye.Add(q.Scale(pointNear)), Direction: q, Limit: pointFar - pointNear}
		*slot = 65536
		if h, ok := c.tree.IntersectFront(r, false); ok {
			*slot = 1 + uint32(min(1, max(0, pointZ(pointNear+h.T)))*65535+.5)
		}
	}
	return q, matrix.Float(*slot-1) / 65535
}

// Four controls. Native nearest slope bias (smooth normals), nearest
// plane projection, and four projected taps with two D16 tolerances.
type pointVisibility [4]matrix.Float

func (c *pointCube) visibility(delta, n matrix.Vec3, facing matrix.Float) (vis pointVisibility, seams int) {
	d := delta
	d[1] = -d[1]
	face, u, v, w := pointFace(d)
	if w <= pointNear || w >= pointFar {
		return pointVisibility{1, 1, 1, 1}, 0
	}
	slope := matrix.Sqrt(max(0, 1-facing*facing)) / max(.15, facing)
	old := pointZ(w * (1 - (.35+slope)/512))
	i, j := int(matrix.Floor(u)), int(matrix.Floor(v))
	a, b := u-matrix.Float(i), v-matrix.Float(j)
	weights := [4]matrix.Float{(1 - a) * (1 - b), a * (1 - b), (1 - a) * b, a * b}
	if i < 0 || i >= 511 {
		seams++
	}
	if j < 0 || j >= 511 {
		seams++
	}
	if seams == 2 {
		// Three faces meet here. Split the nonexistent fourth tap.
		corner := 0
		if i == 511 {
			corner++
		}
		if j == 511 {
			corner += 2
		}
		add := weights[corner] / 3
		for k := range weights {
			weights[k] += add
		}
		weights[corner] = 0
	}
	h := n.Dot(delta)
	for k, beta := range weights {
		if beta == 0 {
			continue
		}
		x, y := i+k%2, j+k/2
		r, z := c.sample(face, x, y)
		dist := w
		if den := n.Dot(r); matrix.Abs(den) > 1e-5 {
			if d := h / den; d > pointNear && d < pointFar {
				dist = d
			}
		}
		zd := pointZ(dist)
		if c.trace != nil {
			c.trace[k] = pointWitness{r, dist, beta, z, zd-1.5/65535 <= z}
		}
		if x == pointNearest(u) && y == pointNearest(v) {
			if old-1.5/65535 <= z {
				vis[0] = 1
			}
			if zd-1.5/65535 <= z {
				vis[1] = 1
			}
		}
		if zd-1.5/65535 <= z {
			vis[2] += beta
		}
		if zd-.55/65535 <= z {
			vis[3] += beta
		}
	}
	for k := range vis {
		vis[k] = min(1, vis[k])
	}
	return vis, seams
}

// Interpolate vertex normals and material coordinates at the original
// sample. Keep the geometric plane independent of the shading normal.
func pointSurface(r *visibleRaster, k int, f [3]matrix.Vec3, ns [3]matrix.Vec3) (pos, n, smooth matrix.Vec3, u, v matrix.Float) {
	p := r.view.origin.Add(r.view.ray(k%visibleWidth, k/visibleWidth).Scale(r.depth[k]))
	a := visibleWorld(f[0])
	e, g := visibleWorld(f[1]).Subtract(a), visibleWorld(f[2]).Subtract(a)
	m, d := e.Cross(g), p.Subtract(a)
	u, v = matrix.Float(d.Cross(g).Dot(m)/m.LengthSquared()), matrix.Float(e.Cross(d).Dot(m)/m.LengthSquared())
	smooth = ns[0].Scale(1 - u - v).Add(ns[1].Scale(u)).Add(ns[2].Scale(v)).Normal()
	return bandVec(p), bandVec(m).Normal(), smooth, u, v
}

func (c *pointCube) segment(pos, n matrix.Vec3, f [3]matrix.Vec3) (tinybvh.Hit, bool) {
	lift := max(1e-6, 16*matrix.FloatEpsilon*n.Abs().Dot(matrix.Vec3Max(f[0].Abs(), f[1].Abs(), f[2].Abs())))
	o := pos.Add(n.Scale(lift))
	return c.tree.Intersect(tinybvh.Ray{Origin: o, Direction: c.eye.Subtract(o), Limit: 1})
}

// At the observed left-vase streak, recover the triangle actually sampled
// by each comparison. Classify every disagreement, not just dark PNG pixels.
// Compare local variation along the streak to the simulated PCF result
// within each continuous blue patch. PNG luma is a correlation witness,
// never a linear measurement of visibility.
func TestPointVisibilityVase(t *testing.T) {
	prefix := os.Getenv("KAIJU_GI_POINT_TOUR")
	if prefix == "" {
		t.Skip("requires point player capture")
	}
	x := newTexturedIntervalFixture(t)
	var tour texturedTour
	raw, err := os.ReadFile(prefix + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &tour); err != nil || tour.Scene != "textured" || len(tour.Launches) != 2 {
		t.Fatal("point tour", err)
	}
	const tick = 361
	img := tour.frame(t, prefix, tick, 0)
	normals := pointNormals(t, x)
	layout, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, x.parts, layout)
	r.project(t, visibleTourView("textured", tick))
	lamp, _ := visibleLamp("textured", tick)
	var taps [4]pointWitness
	c := pointCube{eye: lamp.Position, tree: x.e.tree, depth: make([]uint32, 6*pointSize*pointSize), trace: &taps}
	type stats struct {
		n, lit, back, unsampled, intended int
		minG, maxG, minS, maxS            matrix.Float
		dark, leak, oldDark, oldLeak      matrix.Float
		causes                            [6]matrix.Float
		edges                             int
		xx, xy, yy                        float64
	}
	var per [916]stats
	var count int
	var prevFace int
	var prevBlue bool
	var prevY, prevPCF float64
	for i := 380; i <= 430; i++ {
		prevFace = -1
		for j := 470; j <= 507; j++ {
			k := j*visibleWidth + i
			if r.owner[k] == 0 {
				t.Fatal("background in diagnostic")
			}
			pub := x.publicID[r.owner[k]-1]
			s := &per[pub]
			f := x.original[pub].P
			pos, n, smooth, _, _ := pointSurface(r, k, f, normals[pub])
			delta := pos.Subtract(lamp.Position)
			geom, facing := -n.Dot(delta)/delta.Length(), -smooth.Dot(delta)/delta.Length()
			if s.n == 0 {
				s.minG, s.maxG, s.minS, s.maxS = geom, geom, facing, facing
			}
			s.n++
			s.minG, s.maxG = min(s.minG, geom), max(s.maxG, geom)
			s.minS, s.maxS = min(s.minS, facing), max(s.maxS, facing)
			if geom <= 0 {
				s.back++
			}
			if facing <= 0 {
				s.unsampled++
				prevFace = -1
				continue
			}
			h, blocked := c.segment(pos, n, f)
			lit := geom > 0 && !blocked
			if blocked && x.publicID[h.Prim] == pub {
				s.intended++
			}
			clear(taps[:])
			vis, _ := c.visibility(delta, n, facing)
			if lit {
				s.lit++
				s.dark += 1 - vis[2]
				s.oldDark += 1 - vis[0]
			} else {
				s.leak += vis[2]
				s.oldLeak += vis[0]
			}
			for _, tap := range taps {
				witness := i == 400 && j >= 487 && j <= 493
				if tap.weight == 0 || tap.clear == lit && !witness {
					continue
				}
				caster := -1
				cause := 0
				if b, hit := c.tree.IntersectFront(tinybvh.Ray{Origin: c.eye.Add(tap.ray.Scale(pointNear)), Direction: tap.ray, Limit: pointFar - pointNear}, false); hit {
					caster = x.publicID[b.Prim]
					other := x.original[caster].P
					common := 0
					for _, vertex := range f {
						if slices.Contains(other[:], vertex) {
							common++
						}
					}
					switch {
					case caster == pub:
						cause = 1
					case common >= 2:
						cause = 2
					case common == 1:
						cause = 3
					case caster >= 276 && caster < 596:
						cause = 4
					default:
						cause = 5
					}
				}
				if tap.clear != lit {
					s.causes[cause] += tap.weight
				}
				if witness {
					t.Logf("pixel=%d,%d receiver=%d geom=%.5f smooth=%.5f lit=%t pcf=%.3f tap caster=%d weight=%.3f projected=%.5f zDeltaD16=%.3f", i, j, pub, geom, facing, lit, vis[2], caster, tap.weight, tap.projected, (pointZ(tap.projected)-tap.depth)*65535)
				}
			}
			rgb := img[3*k : 3*k+3]
			blue := rgb[2] > rgb[0]
			y := .2126*float64(rgb[0]) + .7152*float64(rgb[1]) + .0722*float64(rgb[2])
			dx, dy := float64(vis[2])-prevPCF, y-prevY
			if prevFace == pub && blue && prevBlue {
				s.edges++
				s.xx += dx * dx
				s.xy += dx * dy
				s.yy += dy * dy
			}
			prevFace, prevBlue, prevPCF, prevY = pub, blue, float64(vis[2]), y
			count++
		}
	}
	for pub, s := range per {
		if s.n == 0 {
			continue
		}
		corr := 0.
		if s.xx*s.yy > 0 {
			corr = s.xy / math.Sqrt(s.xx*s.yy)
		}
		t.Logf("public=%d player=%d n=%d geom=[%.5f %.5f] smooth=[%.5f %.5f] back=%d smoothUnlit=%d lit=%d exactHitsSelf=%d falseDark(native/pcf)=%.2f/%.2f falseLit=%.2f/%.2f mismatchWeights[miss self edge vertex stock other]=%.2f blueVerticalPairs=%d rmsDeltaY8=%.3f alignment=%.4f", pub, x.faceID[pub], s.n, s.minG, s.maxG, s.minS, s.maxS, s.back, s.unsampled, s.lit, s.intended, s.oldDark, s.dark, s.oldLeak, s.leak, s.causes, s.edges, math.Sqrt(s.yy/float64(max(1, s.edges))), corr)
	}
	if count == 0 {
		t.Fatal("no shaded vase pixels")
	}
}

type pointScore struct {
	n, lit                 int
	weight                 float64
	missed, leak, absolute [4]float64
	squared                [4]float64
	hardMiss, hardLeak     [4]int
}

func (s *pointScore) add(vis pointVisibility, lit bool, y float64) {
	s.n++
	if lit {
		s.lit++
		s.weight += y
	}
	for k, v := range vis {
		err := float64(v)
		if lit {
			err = 1 - err
			s.missed[k] += err
			if err >= .5 {
				s.hardMiss[k]++
			}
		} else {
			s.leak[k] += err
			if err >= .5 {
				s.hardLeak[k]++
			}
		}
		s.absolute[k] += err * y
		s.squared[k] += (err * y) * (err * y)
	}
}

func (s *pointScore) log(t *testing.T, name string, tick int) {
	if s.n == 0 {
		return
	}
	rmse := s.squared
	for k := range rmse {
		rmse[k] = math.Sqrt(rmse[k] / float64(s.n))
	}
	normalized := "undefined"
	if s.weight > 0 {
		percent := s.absolute
		for k := range percent {
			percent[k] *= 100 / s.weight
		}
		normalized = fmt.Sprintf("%.4f", percent)
	}
	t.Logf("tick=%d %s n=%d lit=%d truthY=%.3f falseDarkPx=%.2f falseLitPx=%.2f >=halfDark=%v >=halfLit=%v absY=%.4f NMAE%%=%s RMSE=%.6f",
		tick, name, s.n, s.lit, s.weight, s.missed, s.leak, s.hardMiss, s.hardLeak, s.absolute, normalized, rmse)
}

func pointNormals(t *testing.T, x *texturedIntervalFixture) [][3]matrix.Vec3 {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("KAIJU_GI_CHART_INPUT"), "textured.json"))
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Objects []struct{ Normals []matrix.Vec3 }
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	var out [][3]matrix.Vec3
	for i, p := range x.source {
		n := data.Objects[i].Normals
		if len(n) != len(p.Positions) {
			t.Fatal("normal count", i)
		}
		for k := 0; k < len(p.Indices); k += 3 {
			out = append(out, [3]matrix.Vec3{n[p.Indices[k]], n[p.Indices[k+1]], n[p.Indices[k+2]]})
		}
	}
	return out
}

// The ring off and live replay both include direct shadows. Authenticate
// those inputs, but compare visibility before tone mapping by tracing the
// original triangles. No inverse tone mapping or use of GI as a shadow mask.
func TestPointVisibilityReference(t *testing.T) {
	path, prefix := os.Getenv("KAIJU_GI_TEXTURED_INTERVAL"), os.Getenv("KAIJU_GI_TEXTURED_TOUR")
	if path == "" || prefix == "" || os.Getenv("KAIJU_GI_FLUX") != "6" {
		t.Skip("requires textured ring replay")
	}
	x := newTexturedIntervalFixture(t)
	x.read(t, path)
	var tour texturedTour
	tour.read(t, prefix, x)
	normals := pointNormals(t, x)
	layout, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, x.parts, layout)
	cube := pointCube{tree: x.e.tree, depth: make([]uint32, 6*pointSize*pointSize)}
	t.Log("native nearest, projected nearest, projected PCF, projected PCF .55. Error in equivalent pixels and a diffuse-only luminance proxy. tick=0 aggregates six frames.")
	const (
		all = iota
		interior
		boundary
		edge
		stock
		studio
		ceramicBlock
		otherBlock
		tangent
		floor
		seam
		corner
		stableCeramic
		stableOpaque
		stableBlocked
		stableLit
		count
	)
	names := [count]string{"all", "stable", "shadowBoundary", "triangleEdge", "stock", "studio", "ceramicBlock", "otherBlock", "backfacingSmoothLit", "floor", "seam", "corner", "stableCeramic", "stableNonCeramic", "stableFrontBlocked", "stableLit"}
	var total [count]pointScore
	type sample struct {
		vis                       pointVisibility
		y                         float64
		valid, lit, ceramic, back bool
		seams                     int
	}
	points := make([]sample, len(r.owner))
	for _, tick := range []int{13, 61, 124, 241, 361, 214} {
		tour.frame(t, prefix, tick, 0)
		tour.frame(t, prefix, tick, 1)
		r.project(t, visibleTourView("textured", tick))
		lamp, power := visibleLamp("textured", tick)
		cube.eye = lamp.Position
		clear(cube.depth)
		clear(points)
		for k, id := range r.owner {
			if id == 0 {
				continue
			}
			pub := x.publicID[id-1]
			f := x.original[pub].P
			pos, n, smooth, u, v := pointSurface(r, k, f, normals[pub])
			delta := pos.Subtract(lamp.Position)
			dist := delta.Length()
			facing := -smooth.Dot(delta) / dist
			if facing <= 0 {
				continue
			}
			s := &points[k]
			s.valid = true
			s.vis, s.seams = cube.visibility(delta, n, facing)
			s.back = n.Dot(delta) >= 0
			// A smooth normal can point at the lamp on a geometric
			// back face. It cannot make that opaque face transmit.
			if !s.back {
				h, hit := cube.segment(pos, n, f)
				s.lit = !hit
				s.ceramic = hit && x.publicID[h.Prim] >= 276
			}
			rho := x.donors[pub].reflectance(u, v)
			s.y = float64(rho.Dot(matrix.Vec3{.2126, .7152, .0722}) * power * facing / (math.Pi * (lamp.Constant + dist*(lamp.Linear+dist*lamp.Quadratic))))
		}
		var view [count]pointScore
		for k, s := range points {
			if !s.valid {
				continue
			}
			add := func(group int) { view[group].add(s.vis, s.lit, s.y); total[group].add(s.vis, s.lit, s.y) }
			add(all)
			state := interior
			if k%visibleWidth == 0 || k%visibleWidth == visibleWidth-1 || k < visibleWidth || k >= len(points)-visibleWidth {
				state = edge
			} else {
				for _, off := range [...]int{-visibleWidth - 1, -visibleWidth, -visibleWidth + 1, -1, 1, visibleWidth - 1, visibleWidth, visibleWidth + 1} {
					if r.owner[k+off] != r.owner[k] || !points[k+off].valid {
						state = edge
						break
					}
					if points[k+off].lit != s.lit {
						state = boundary
					}
				}
			}
			add(state)
			pub := x.publicID[r.owner[k]-1]
			if state == interior {
				if pub >= 276 {
					add(stableCeramic)
				} else {
					add(stableOpaque)
				}
				if s.lit {
					add(stableLit)
				} else if !s.back {
					add(stableBlocked)
				}
			}
			switch {
			case pub >= 596:
				add(studio)
			case pub >= 276:
				add(stock)
			case pub < 12:
				add(floor)
			}
			switch {
			case s.back:
				add(tangent)
			case s.ceramic:
				add(ceramicBlock)
			case !s.lit:
				add(otherBlock)
			}
			if s.seams == 1 {
				add(seam)
			} else if s.seams == 2 {
				add(corner)
			}
		}
		for i := range view {
			view[i].log(t, names[i], tick)
		}
	}
	for i := range total {
		total[i].log(t, names[i], 0)
	}
	if total[stock].lit == 0 || total[studio].lit == 0 || total[ceramicBlock].n == 0 || total[boundary].n == 0 {
		t.Fatal("missing witnesses")
	}
}
