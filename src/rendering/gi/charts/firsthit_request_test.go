// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/tinybvh"
)

const (
	requestPrivate = uint32(1 << 31)
	requestClear   = ^uint32(0)
)

func requestPoint(words []uint32) matrix.Vec3 {
	var p matrix.Vec3
	for k := range p {
		p[k] = matrix.Float(math.Float32frombits(words[k]))
	}
	return p
}

// Emulate only the input to firsthit_assign. The independent CPU raster
// chooses depth winners. Recompute the request metric on the FP32 camera
// rays, including the 12-bit quantization *before* the row-major tie break.
// This does not exercise fragment atomics or hardware depth/stencil ties.
func requestInput(t *testing.T, r *visibleRaster, v *firsthit.Requests, prefix []uint32) []uint32 {
	data := make([]uint32, v.Size)
	copy(data, prefix)
	copy(data, v.Header[:])
	copy(data[v.CameraOffset:], v.Camera[:])
	scores := data[v.Nearest:][:v.Bins]
	for i := range scores {
		scores[i] = requestClear
	}
	axes := make([]primitiveAddress, len(r.faces))
	base := make([]int, len(r.faces))
	var total int
	for i, face := range r.faces {
		a := newPrimitiveAddress(face)
		row := data[int(v.Camera[7])+12*i:]
		if requestPoint(row) != a.o || requestPoint(row[4:]) != a.u.Scale(4) || requestPoint(row[8:]) != a.v.Scale(4) ||
			int(row[3]) != v.Nearest+total || int(row[7]) != a.cols || int(row[11]) != a.rows {
			t.Fatal("wrong request transform", i)
		}
		axes[i], base[i] = a, total
		total += a.cols * a.rows
	}
	if total != v.Bins || int(v.Camera[19]) != total || int(v.Camera[15]) != v.Nearest {
		t.Fatal("wrong request extents", total, v.Bins)
	}
	eye, first := requestPoint(v.Camera[4:]), requestPoint(v.Camera[8:])
	dx, dy := requestPoint(v.Camera[12:]), requestPoint(v.Camera[16:])
	for j, id := range r.owner {
		if id == 0 {
			continue
		}
		face := id - 1
		tri := r.faces[face].p
		n := tri[1].Subtract(tri[0]).Cross(tri[2].Subtract(tri[0]))
		ray := first.Add(dx.Scale(matrix.Float(j % visibleWidth))).Add(dy.Scale(matrix.Float(j / visibleWidth)))
		z := n.Dot(tri[0].Subtract(eye)) / n.Dot(ray)
		cell, d2 := axes[face].bin(eye.Add(ray.Scale(z)))
		if !(z > 0 && z <= math.MaxFloat32 && d2 >= 0 && d2 <= math.MaxFloat32) {
			t.Fatal("invalid ray/plane intersection", j, face)
		}
		bin := base[face] + cell
		if data[int(v.Camera[11])+bin] != face {
			t.Fatal("wrong bin owner", bin, face)
		}
		score := uint32(min(4094, d2*8188))
		scores[bin] = min(scores[bin], score<<20|uint32(j))
		data[v.Owners+j] = uint32(bin + 1)
	}
	return data
}

func requestDispatch(t *testing.T, pass offscreen.Pass, input []uint32) []uint32 {
	t.Helper()
	out := slices.Clone(input)
	if err := offscreen.RunResidentSequence([]offscreen.Pass{pass}, out, nil, 0); err != nil {
		t.Fatal(err)
	}
	return out
}

func requestFaults(t *testing.T, pass offscreen.Pass, v *firsthit.Requests, input []uint32, count uint32) {
	// Even overflow must report total attempted sites without writing a
	// second query or touching result memory.
	bad := slices.Clone(input)
	bad[15] = 1
	out := requestDispatch(t, pass, bad)
	if count < 2 || out[6] != count || out[14] != 8 || !slices.Equal(out[v.Queries+4:v.Nearest], bad[v.Queries+4:v.Nearest]) {
		t.Fatal("overflow", out[6], out[14], count)
	}
	// Isolate one covered pixel. A stale private ID and a missing nearest
	// score must both reject, without publishing a site.
	bad[15] = input[15]
	clear(bad[v.Owners:v.Queries])
	for j, key := range input[v.Owners : v.Owners+v.Width*v.Height] {
		if key == 0 {
			continue
		}
		for _, k := range []uint32{requestPrivate | 1, key} {
			bad[v.Owners+j] = k
			bad[v.Nearest+int(key)-1] = requestClear
			out = requestDispatch(t, pass, bad)
			if out[6] != 0 || out[14] != 2 || !slices.Equal(out[v.Owners:], bad[v.Owners:]) {
				t.Fatal("invalid request", k, out[6], out[14])
			}
		}
		return
	}
	t.Fatal("empty fault control")
}

// Check even the inactive entries. An invalid high half can appear on the
// next camera turn. Decode in FP64 directly from the three original corners,
// independently of the axis/strip calculation used by AnchorRequests.
func checkAnchorTable(t *testing.T, r *visibleRaster, v *firsthit.Requests, ordinary, anchored []uint32) {
	t.Helper()
	base := int(v.Camera[11])
	if !slices.Equal(ordinary[:base], anchored[:base]) || !slices.Equal(ordinary[base+v.Bins:], anchored[base+v.Bins:]) {
		t.Fatal("anchor packing changed data outside the inverse face table")
	}
	fixed := 0
	for bin, entry := range anchored[base : base+v.Bins] {
		face := entry & 65535
		if face != ordinary[base+bin] || int(face) >= len(r.faces) {
			t.Fatal("changed anchor face", bin, entry)
		}
		if entry>>16 == 0 {
			continue
		}
		u, w := entry>>16&255, entry>>24
		if u == 0 || w == 0 || u+w >= 255 {
			t.Fatal("non-interior anchor", bin, u, w)
		}
		fixed++
		f := r.faces[face]
		a := newPrimitiveAddress(f)
		b, _ := a.bin(anchorExpected(f, entry))
		first := int(ordinary[int(v.Camera[7])+12*int(face)+3]) - v.Nearest
		if first+b != bin {
			t.Fatal("anchor outside its original bin", bin, first+b, face)
		}
	}
	if fixed == 0 {
		t.Fatal("empty anchor table")
	}
	t.Logf("fixed anchors %d/%d", fixed, v.Bins)
}

func anchorExpected(f contactFace, entry uint32) matrix.Vec3 {
	u, w := float64(entry>>16&255), float64(entry>>24)
	a := exteriorFace(f)
	q := a[0].Scale(255 - u - w).Add(a[1].Scale(u)).Add(a[2].Scale(w)).Scale(1. / 255)
	return matrix.NewVec3(q[0], q[1], q[2])
}

// Compare accepted links with the original uncompressed contact report.
// A GPU guard can conservatively decline more sharing than the CPU test.
func anchorCrosses(s *visibleSupport, face uint32, a, b matrix.Vec3) bool {
	for _, prism := range s.detail.rows[face] {
		if prism.intersects(visibleWorld(a), visibleWorld(b)) {
			return true
		}
	}
	if len(s.cuts[face]) == 0 {
		return false
	}
	c := s.layout.Charts[s.layout.FaceChart[face]]
	x, y := c.Texel(a), c.Texel(b)
	p, q := patchPoint{float64(x[0]), float64(x[1])}, patchPoint{float64(y[0]), float64(y[1])}
	for _, line := range s.cuts[face] {
		if min(line.a[0], line.b[0]) > max(p[0], q[0])+spanEpsilon || max(line.a[0], line.b[0]) < min(p[0], q[0])-spanEpsilon ||
			min(line.a[1], line.b[1]) > max(p[1], q[1])+spanEpsilon || max(line.a[1], line.b[1]) < min(p[1], q[1])-spanEpsilon {
			continue
		}
		if cross, near := spanBarrier(p, q, line); cross || near {
			return true
		}
	}
	return false
}

func anchorFaults(t *testing.T, pass offscreen.Pass, v *firsthit.Requests, input []uint32) {
	t.Helper()
	bad := slices.Clone(input)
	clear(bad[v.Owners:v.Queries])
	for bin, score := range input[v.Nearest : v.Nearest+v.Bins] {
		if score == requestClear {
			continue
		}
		bad[v.Owners+int(score&0xfffff)] = uint32(bin + 1)
		at := int(v.Camera[11]) + bin
		// Each zero weight separately and a sum exactly on the far edge.
		for _, pair := range []uint32{0x0100, 0x0001, 0x01fe, 0xffff} {
			bad[at] = input[at]&65535 | pair<<16
			out := requestDispatch(t, pass, bad)
			if out[6] != 0 || out[14] != 2 || !slices.Equal(bad[v.Owners:], out[v.Owners:]) {
				t.Fatal("malformed anchor accepted", pair, out[6], out[14])
			}
		}
		return
	}
	t.Fatal("no occupied anchor fault control")
}

func checkRequestOutput(t *testing.T, tick int, r *visibleRaster, s *visibleSupport, v *firsthit.Requests, input, out, ordinary []uint32) {
	if out[14] != 0 || out[15] != firsthit.MaxQueries || out[6] == 0 || out[6] > out[15] {
		t.Fatal("assignment", tick, "status", out[14], "sites", out[6], "limit", out[15])
	}
	scores := input[v.Nearest:][:v.Bins]
	ids := out[v.Nearest+v.Bins:][:v.Bins]
	if !slices.Equal(scores, out[v.Nearest:][:v.Bins]) || !slices.Equal(input[v.Queries+4*int(out[6]):v.Nearest], out[v.Queries+4*int(out[6]):v.Nearest]) {
		t.Fatal("overwrote scores or query tail")
	}
	var regular, private, shared, blocked, far int
	var moved, retained, unsafeLinks, audited int
	if !slices.Equal(input[v.CameraOffset:v.Owners], out[v.CameraOffset:v.Owners]) ||
		!slices.Equal(input[v.Owners+len(r.owner):v.Queries], out[v.Owners+len(r.owner):v.Queries]) {
		t.Fatal("modified immutable request data or second plane")
	}
	for bin, score := range scores {
		if score == requestClear {
			if ids[bin] != 0 {
				t.Fatal("empty bin assigned", bin)
			}
			continue
		}
		regular++
		winner := int(score & 0xfffff)
		if winner >= len(r.owner) || int(input[v.Owners+winner]) != bin+1 || ids[bin] == 0 {
			t.Fatal("unresolved winner", bin, winner, ids[bin])
		}
	}
	seen := make([]bool, out[6])
	var maxError, maxPixels float64
	var longest matrix.Float
	for j, owner := range r.owner {
		key, got := input[v.Owners+j], out[v.Owners+j]
		if owner == 0 {
			if got != 0 {
				t.Fatal("sky assigned", j)
			}
			continue
		}
		winner := int(scores[key-1] & 0xfffff)
		id := ids[key-1]
		if got&requestPrivate != 0 {
			if winner == j {
				t.Fatal("private winner", j)
			}
			private++
			winner, id = j, got&^requestPrivate
		} else if got != key {
			t.Fatal("changed bin", j, key, got)
		}
		if id == 0 || id > out[6] {
			t.Fatal("missing site", j, id)
		}
		row := out[v.Queries+4*int(id-1):]
		if row[3] != owner-1 || r.owner[winner] != owner {
			t.Fatal("crossed original triangle", j, winner, owner, row[3])
		}
		src := requestPoint(row)
		ray := r.x[j%visibleWidth].Add(r.y[j/visibleWidth])
		p := r.view.origin.Add(ray.Scale(r.depth[j]))
		if winner == j {
			// Each ID must have exactly one producer. An ordinary or
			// private producer must reproduce the independent raster.
			if seen[id-1] {
				t.Fatal("duplicate site", j, id)
			}
			seen[id-1] = true
			if ordinary != nil && got == key {
				// Compare by bin, never by atomic allocation order. A
				// winner moving to a fixed point is itself a guarded link.
				ref := ordinary[v.Nearest+v.Bins+int(key)-1]
				old := requestPoint(ordinary[v.Queries+4*int(ref-1):])
				entry := input[v.Camera[11]+key-1]
				if src != old {
					expected := anchorExpected(r.faces[owner-1], entry)
					scale := 1.
					for _, corner := range r.faces[owner-1].p {
						scale = max(scale, visibleWorld(corner).Length())
					}
					if entry>>16 == 0 || !(visibleWorld(src).Subtract(visibleWorld(expected)).Length() <= 8*float64(matrix.FloatEpsilon)*scale) {
						t.Fatal("unexpected fixed point", tick, j, owner, src, expected)
					}
					moved++
				} else if entry>>16 != 0 {
					retained++
				}
				if src == old {
					continue
				}
			} else {
				q := visibleWorld(src)
				err := q.Subtract(p).Length()
				pixels := q.Subtract(r.view.origin).Cross(ray).Length() * r.view.focal / r.depth[j]
				if !(err <= .001 && pixels <= .1) {
					t.Fatal("wrong producing point", tick, j, owner, "metres", err, "pixels", pixels)
				}
				maxError, maxPixels = max(maxError, err), max(maxPixels, pixels)
				continue
			}
		} else {
			shared++
		}
		dst := matrix.NewVec3(p[0], p[1], p[2])
		delta := dst.Subtract(src)
		length := delta.Length()
		longest = max(longest, length)
		if !(length <= .2501) {
			far++
		}
		if ordinary != nil {
			audited++
			if anchorCrosses(s, owner-1, src, dst) {
				unsafeLinks++
			}
		}
		if (ordinary != nil || length >= 1e-5) && s.tree.IsOccluded(tinybvh.Ray{Origin: src.Add(s.normals[owner-1].Scale(1e-5)), Direction: delta, Limit: 1}) {
			blocked++
		}
	}
	if ordinary != nil {
		t.Logf("tick %d moved winners %d retained with anchor %d audited links %d unsafe contacts %d", tick, moved, retained, audited, unsafeLinks)
		if moved == 0 || audited != moved+shared || unsafeLinks != 0 {
			t.Error("invalid anchor assignment or guarded links")
		}
	}
	t.Logf("tick %d bins %d occupied %d private %d total %d shared %d blocked %d far %d radius %.7g max position error %.7g m, %.7g px SSBO %d bytes",
		tick, v.Bins, regular, private, out[6], shared, blocked, far, longest, maxError, maxPixels, v.Size*4)
	if slices.Contains(seen, false) || regular+private != len(seen) || shared == 0 || blocked+far != 0 {
		t.Error("failed site accounting or support")
	}
}

func TestRequestGPU(t *testing.T)       { testRequestGPU(t, false) }
func TestAnchorRequestGPU(t *testing.T) { testRequestGPU(t, true) }

func testRequestGPU(t *testing.T, anchor bool) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || os.Getenv("KAIJU_TEST_VULKAN") != "1" || matrix.FloatBits != 32 {
		t.Skip("requires chartcheck and Vulkan")
	}
	pass := offscreen.Pass{SPIRV: siteShader(t, "firsthit_assign"), GroupsX: (visibleWidth + 7) / 8, GroupsY: (visibleHeight + 7) / 8}
	// Peaks from TestVisiblePrimitiveDemand, before score quantization.
	for _, f := range []struct {
		name string
		peak int
	}{{"gallery", 123}, {"textured", 123}, {"nocturne", 61}} {
		t.Run(f.name, func(t *testing.T) {
			parts := visibleParts(t, dir, f.name)
			faces, donors := visibleDonors(t, dir, f.name, parts)
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			guards, err := PackGuards(parts, layout)
			if err != nil {
				t.Fatal(err)
			}
			v, prefix, err := firsthit.PrepareRequests(faces, firstMaterials(donors), guards, visibleWidth, visibleHeight, 256)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, layout)
			s := newVisibleSupport(t, parts, layout)
			if anchor {
				s.detail = newVisibleDetail(t, parts, layout)
			}
			for _, tick := range []int{12, f.peak} {
				r.project(t, visibleTourView(f.name, tick))
				_, view, proj := visibleCamera(f.name, tick)
				if err = v.Update(view, proj, nil, 8); err != nil {
					t.Fatal(err)
				}
				input := requestInput(t, r, v, prefix)
				out := requestDispatch(t, pass, input)
				checkRequestOutput(t, tick, r, s, v, input, out, nil)
				if anchor {
					// Enable anchors only after preserving the original CPU
					// coverage, bin scores, pixel tie-breaks and GPU winners.
					plain := slices.Clone(input[:v.Owners])
					if err := v.AnchorRequests(faces, input[:v.Owners]); err != nil {
						t.Fatal(err)
					}
					checkAnchorTable(t, r, v, plain, input[:v.Owners])
					original := out
					out = requestDispatch(t, pass, input)
					checkRequestOutput(t, tick, r, s, v, input, out, original)
					if tick == 12 && f.name == "gallery" {
						anchorFaults(t, pass, v, input)
					}
				}
				if tick == 12 && f.name == "gallery" {
					requestFaults(t, pass, v, input, out[6])
				}
			}
		})
	}
}
