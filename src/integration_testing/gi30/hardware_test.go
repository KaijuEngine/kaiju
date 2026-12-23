// Copyright (c) 2015-present Brent Farris. MIT License.

package gi30

import (
	"os"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/integration_testing/gi29"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
	"kaijuengine.com/rendering/gi/trace"
	"kaijuengine.com/rendering/offscreen"
)

// Reuse the independent CPU reference and divider from 30. Each comparison
// uses the same poses and pixel IDs, independent of the sampling pattern.
func TestHardware(t *testing.T) {
	if os.Getenv("KAIJU_GI31_REFERENCE") != "1" {
		t.Skip("opt-in GPU quality curves")
	}
	tris, err := Gallery(os.Getenv("KAIJU_GI30_GALLERY"))
	if err != nil {
		t.Fatal(err)
	}
	type view struct {
		name                   string
		r                      *oracle
		probes                 []pathProbe
		shadow, split, lattice []uint32
	}
	var views []*view
	for _, shot := range gi29.Shots() {
		switch shot.Name {
		case "combined", "motion", "cut":
		default:
			continue
		}
		s := gi29.NewScene()
		s.Set(shot.Pose)
		eye, target := shot.Pose.Camera()
		views = append(views, &view{name: shot.Name, r: newOracle(t, s.Triangles, s.Lights, raster.Camera{Eye: eye, Target: target, FovY: gi29.FovY})})
	}
	l, cam := GalleryPose(0, 0, 0)
	views = append(views, &view{name: "gallery", r: newOracle(t, tris, l, cam)})
	for _, v := range views {
		n, dirs := gi29.N, gi29.Directions
		if v.name == "gallery" {
			n, dirs = 1, 24
		}
		v.lattice = v.r.lattice(t, n, dirs).shadow
		v.probes = v.r.reference()
		if len(v.probes) == 0 {
			t.Fatal("no reference", v.name)
		}
	}
	for _, variant := range []struct {
		name   string
		policy trace.Policy
	}{
		{"base", trace.Policy{}},
		{"staged", trace.Policy{Resident: true}},
		{"full", trace.Policy{Resident: true, Split: true}},
		{"mapped", trace.Policy{Split: true, Sparse: true}},
		{"fast", trace.Policy{Resident: true, Split: true, Sparse: true}},
	} {
		t.Run(variant.name, func(t *testing.T) {
			policy := variant.policy
			var cost trace.Cost
			var info offscreen.ResidentInfo
			policy.Report = func(c trace.Cost) { cost = c }
			policy.Info = &info
			err := trace.Execute(qW, qH, len(tris), policy, func(render trace.Render) error {
				t.Logf("backend=%s info=%+v", variant.name, info)
				for _, v := range views {
					r := v.r
					draw := func(mode int, l gi.Lighting, reset bool) []uint32 {
						img, err := render(r.cam, r.tris, l, mode, reset, trace.Options{})
						if err != nil {
							t.Fatal(err)
						}
						return img
					}
					// Geometry transition, including materialization and first dispatch.
					light := r.light
					light.Sky = qV{}
					direct := draw(1, light, false)
					t.Logf("transfer=%s view=%s nodes=%d upload=%d readback=%d prepare=%v dispatch=%v copy=%v", variant.name, v.name, cost.Nodes, cost.Upload, cost.Readback, cost.Prepare, cost.Dispatch, cost.Copy)
					if variant.name == "fast" || variant.name == "base" {
						r.compareShadows(t, variant.name+"-"+v.name, v.lattice, direct)
					}
					if policy.Split {
						if v.split == nil {
							v.split = slices.Clone(direct)
						} else if !slices.Equal(v.split, direct) {
							t.Errorf("sampling changed direct shadows %s", v.name)
						}
					}
					if v.shadow == nil {
						v.shadow = slices.Clone(direct)
					} else if !slices.Equal(direct, v.shadow) {
						var differing, peak, sum int
						for i, c := range direct {
							e := rgbError(v.shadow[i], c)
							if e > 0 {
								differing++
								peak = max(e, peak)
								sum += e
							}
						}
						t.Logf("point/sun difference from base %s count=%d peak=%d sum=%d", v.name, differing, peak, sum)
						// A change of buffer placement alone must preserve every byte.
						// Across distinct kernels measure rounding and verify geometry
						// against the independent shadow edges above.
						if !policy.Split || sum > len(direct)/1000 {
							t.Errorf("direct delta %s", v.name)
						}
					}
					for _, mode := range []int{0, 2} {
						var first []uint32
						var start qF
						var prep, gpu, out time.Duration
						for i := 1; i <= 32; i++ {
							img := draw(mode, r.light, false)
							prep += cost.Prepare
							gpu += cost.Dispatch
							out += cost.Copy
							if i == 1 {
								first = slices.Clone(img)
							}
							switch i {
							case 1, 4, 8, 16, 32:
								score := probeMAE(v.probes, img, mode == 0)
								if i == 1 {
									start = score
								}
								if i == 32 && mode == 2 && score >= start {
									t.Errorf("failed to settle %s", v.name)
								}
								if i == 1 || i == 32 {
									suffix := "-first"
									if i == 32 {
										suffix = "-held"
									}
									if mode == 2 {
										suffix += "-indirect"
									}
									saveQuality(t, variant.name+"-"+v.name+suffix, img)
								}
								t.Logf("curve=%s view=%s mode=%d n=%d mae=%.4f total_us=%d prep_us=%d dispatch_us=%d copy_us=%d upload=%d", variant.name, v.name, mode, i, score, (prep + gpu + out).Microseconds(), prep.Microseconds(), gpu.Microseconds(), out.Microseconds(), cost.Upload)
							}
						}
						if !slices.Equal(first, draw(mode, r.light, true)) {
							t.Errorf("reset mismatch %s", v.name)
						}
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if policy.Split && policy.Resident {
				checkDivider(t, func(w, h, n int, run func(trace.Draw) error) error {
					return trace.Execute(w, h, n, policy, func(render trace.Render) error {
						return run(func(c raster.Camera, t []gi.Triangle, l gi.Lighting, m int, reset bool) ([]uint32, error) {
							return render(c, t, l, m, reset, trace.Options{})
						})
					})
				})
			}
		})
	}
}
