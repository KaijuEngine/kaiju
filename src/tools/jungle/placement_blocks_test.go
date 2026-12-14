package jungle

import (
	"fmt"
	"math/bits"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestPlacementBlockOrderAndBounds(t *testing.T) {
	// Interleave three widely separated patches. Within a patch every
	// model has the same XZ and a distinct height to verify stable ties.
	m := Mesh{Low: matrix.Vec3{-1, -1, -1}, High: matrix.Vec3{1, 1, 1}, Triangles: 100, Placements: 35, Sections: []Section{{Triangles: 100}}}
	models := make([]matrix.Mat4, m.Placements)
	for i := range models {
		a := matrix.Mat4Identity()
		a[12], a[13], a[14] = matrix.Float(i%3)*100, matrix.Float(i), -2
		models[i] = a
	}
	original := slices.Clone(models)
	idx := NewResidencyIndex([]Mesh{m, {}}, [][]matrix.Mat4{models, nil})
	ordered, blocks := idx.PlacementBlocks(0, 12)
	if !slices.Equal(original, models) || len(ordered) != 35 || len(blocks) != 3 {
		t.Fatal("changed source or placement count")
	}
	if empty, pages := idx.PlacementBlocks(1, 12); len(empty)+len(pages) != 0 {
		t.Fatal("empty emitter has placement pages")
	}
	var frustum geometry.Frustum
	frustum.Planes[0].Normal[0] = 1
	frustum.Planes[0].Dot = -50
	want := idx.VisibleSections(frustum)
	idx.RetainVisibilityOnly()
	if p := idx.prototypes[0]; p.models != nil || p.scratch != nil {
		t.Fatal("visibility index retained original matrices or scratch")
	}
	if got := idx.VisibleSections(frustum); got != want || got == 0 || got == len(ordered) {
		t.Fatalf("visibility count after release %d, expected %d", got, want)
	}
	for i, b := range blocks {
		n := min(12, len(models)-12*i)
		if len(b.Models) != n || cap(b.Models) != n || &b.Models[0] != &ordered[12*i] {
			t.Fatal("placement block does not slice the shared stream")
		}
		for j, a := range b.Models {
			if a != models[j*3+i] {
				t.Fatal("unstable spatial order")
			}
		}
		wantLow := matrix.Vec3{matrix.Float(100*i - 1), matrix.Float(i - 1), -3}
		wantHigh := matrix.Vec3{matrix.Float(100*i + 1), matrix.Float((n-1)*3 + i + 1), -1}
		if b.Low != wantLow || b.High != wantHigh {
			t.Fatalf("block %d got bounds %v .. %v, want %v .. %v", i, b.Low, b.High, wantLow, wantHigh)
		}
	}
}

func TestPlacementBlockIndependentShadowMasks(t *testing.T) {
	b := PlacementBounds{start: matrix.Vec3{40}, end: matrix.Vec3{40}, minRadius: 1, maxRadius: 1}
	var cameras uint8
	for _, height := range []int{720, 1080, 1440, 2160} {
		c := Camera{Width: height * 16 / 9, Height: height, Near: .1, Far: 300, VerticalFOV: 30}
		window := c.Residency(matrix.Vec3{}, 0, 192)
		camera, shadow := b.DetailMasks(window, 1024)
		old, caster := b.Tiers(window)
		if !caster || camera != old || shadow != 1<<1 {
			t.Fatalf("%dp camera mask %b shadow mask %b", height, camera, shadow)
		}
		cameras |= camera
		if _, mask := b.DetailMasks(c.Residency(matrix.Vec3{}, 0, 10), 1024); mask != 0 {
			t.Fatal("caster beyond shadow range")
		}
	}
	if cameras != 1<<1|1<<2 {
		t.Fatalf("expected camera detail to change with resolution, got %b", cameras)
	}
}

func TestPlacementBlockSelection(t *testing.T) {
	c := Camera{Width: 1280, Height: 720, Near: .1, Far: 90, VerticalFOV: 52}
	m := Mesh{Low: matrix.Vec3{-.25, -.5, -.8}, High: matrix.Vec3{1, 1, .4}, Triangles: 8000, Placements: 2049}
	models := make([]matrix.Mat4, m.Placements)
	for i := range models {
		a := matrix.Mat4Identity()
		s := matrix.Float(i%32+1) * .14
		a[0], a[4], a[5], a[10] = -s, .17*s, s*.85, s*2
		a[12], a[13], a[14] = matrix.Float(i%47-23)*11, matrix.Float(i%7), matrix.Float(i/47-22)*9
		models[i] = a
	}
	local := geometry.AABBFromMinMax(m.Low, m.High)
	idx := NewResidencyIndex([]Mesh{m}, [][]matrix.Mat4{models})
	_, blocks := idx.PlacementBlocks(0, 32)
	tiers := InstanceTiers(m)
	var seen uint8
	for _, casterDistance := range []matrix.Float{25, 192} {
		for i := range 19 {
			angle := matrix.Float(i) * .7
			pos := matrix.Vec3{matrix.Cos(angle) * 100, 7, matrix.Sin(angle) * 100}
			w := c.Residency(pos, 5, casterDistance)
			eye := pos.Add(matrix.Vec3{3, -4, 0})
			c.Path = []Pose{{Eye: eye, Forward: matrix.Vec3{-matrix.Cos(angle), 0, -matrix.Sin(angle)}, Up: matrix.Vec3Up()}}
			f := c.Frustum(0)
			for _, b := range blocks {
				mask, cast := b.Tiers(w)
				for _, a := range b.Models {
					box := local.Transform(a)
					d := box.Center.Distance(eye)
					r := box.Max().Subtract(box.Min()).Length() * .5
					if d <= casterDistance+r {
						if !cast {
							t.Fatal("missed offscreen caster")
						}
					} else if !box.IntersectsFrustum(f) {
						continue
					}
					for j, tier := range tiers {
						if r*w.scale < tier.MinPixels*d || (tier.MaxPixels > 0 && r*w.scale >= tier.MaxPixels*d) {
							continue
						}
						seen |= 1 << j
						if mask&(1<<j) == 0 {
							t.Fatalf("missing tier %d in mask %b at eye %v for %v", j, mask, eye, box)
						}
					}
				}
			}
		}
	}
	if seen != 1<<tierCount-1 {
		t.Fatalf("incomplete tier coverage %b", seen)
	}
	w := c.Residency(matrix.Vec3{9000, 0, 9000}, 8, 192)
	if allocs := testing.AllocsPerRun(100, func() {
		for i := range blocks {
			if mask, cast := blocks[i].Tiers(w); mask != 0 || cast {
				t.Fatal("selected distant block")
			}
		}
	}); allocs != 0 {
		t.Fatalf("allocated %g objects selecting blocks", allocs)
	}
}

// BenchmarkPlacementBlockSelection includes a complete translation and turn
// sequence. Build and sort the scene before starting the timer.
func BenchmarkPlacementBlockSelection(b *testing.B) {
	root := os.Getenv("KAIJU_JUNGLE")
	if root == "" {
		b.Skip("set KAIJU_JUNGLE to the Blender export")
	}
	s, err := OpenBenchmark(root)
	if err != nil {
		b.Fatal(err)
	}
	models, err := s.AllModels()
	if err != nil {
		b.Fatal(err)
	}
	idx := NewResidencyIndex(s.Meshes, models)
	c, _ := s.Camera.Traversal()
	c.Width, c.Height = 1280, 720
	for _, size := range []int{128, 256, 512} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			blocks := make([][]PlacementBlock, len(s.Meshes))
			n := 0
			for i := range s.Meshes {
				_, blocks[i] = idx.PlacementBlocks(i, size)
				n += len(blocks[i])
			}
			b.ReportAllocs()
			var visible, candidates, casters int64
			for b.Loop() {
				for _, pose := range c.Path {
					window := c.Residency(pose.Eye, 8, 192)
					for _, group := range blocks {
						for j := range group {
							block := &group[j]
							mask, cast := block.Tiers(window)
							if mask == 0 {
								continue
							}
							count := int64(len(block.Models))
							visible += count
							candidates += count * int64(bits.OnesCount8(mask))
							if cast {
								casters += count
							}
						}
					}
				}
			}
			frames := float64(b.N * len(c.Path))
			b.ReportMetric(float64(n), "blocks")
			b.ReportMetric(float64(visible)/frames, "resident/frame")
			b.ReportMetric(float64(candidates)/frames, "candidates/frame")
			b.ReportMetric(float64(casters)/frames, "casters/frame")
		})
	}
}
