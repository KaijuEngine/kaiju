// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"fmt"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/offscreen"
	"os"
	"slices"
	"testing"
	"time"
)

func activeFirstQueries(t *testing.T, r *visibleRaster, s *visibleSupport) []chartref.Query {
	var q []chartref.Query
	v := r.view
	r.hits = r.measure(12).hits
	s.ramp = &visibleRamp{}
	r.count(t, 16, func(face uint32, pixels []int) int {
		var p [256]matrix.Vec3
		var owners [256]int
		for i, k := range pixels {
			a := v.origin.Add(v.ray(k%v.width, k/v.width).Scale(r.depth[k]))
			p[i] = matrix.NewVec3(a[0], a[1], a[2])
		}
		s.group(t, face, p[:len(pixels)], owners[:len(pixels)])
		var used [256]bool
		start := len(q)
		for _, b := range s.ramp.blend[:len(pixels)] {
			for _, id := range [2]int{b.a, b.b} {
				if !used[id] {
					used[id] = true
					q = append(q, chartref.Query{Face: int(face), Position: p[id]})
				}
			}
		}
		return len(q) - start
	})
	if len(q) != s.ramp.sites || s.validationBlocked > 0 || len(q) > firsthit.MaxQueries {
		t.Fatal("active set mismatch", len(q), s.ramp.sites)
	}
	return q
}

// The diagnostic waits for the queue and reads back at the end. It does
// not estimate whole-frame game time. The empty invocation uses identical
// command buffers and upload sizes, with the query count set to zero.
func TestActiveFirst(t *testing.T) {
	if os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("optional active-set cost check")
	}
	code := firstShader(t)
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("requires chartcheck")
	}
	name := "nocturne"
	parts := visibleParts(t, dir, name)
	faces, donors := visibleDonors(t, dir, name, parts)
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, parts, l)
	r.project(t, visibleTourView(name, 12))
	s := newVisibleSupport(t, parts, l)
	s.detail = newVisibleDetail(t, parts, l)
	q := activeFirstQueries(t, r, s)
	light, _ := visibleLamp(name, 12)
	materials := firstMaterials(donors)
	for _, rays := range []int{1, 128} {
		var elapsed, empty time.Duration
		var visits uint64
		var batches int
		for group := range slices.Chunk(q, min(firsthit.MaxQueries, (1<<21)/rays)) {
			batches++
			b := firstPrepare(t, faces, materials, group)
			src, err := b.Update([]incident.Source{light}, rays, firsthit.MaxVisits, 29)
			if err != nil {
				t.Fatal(err)
			}
			passes := []offscreen.Pass{{SPIRV: code, GroupsX: b.Groups(), GroupsY: 1}}
			err = offscreen.RunResidentSequence(passes, b.Words(), func(stage []uint32, submit func(int) error) error {
				var ctrl, actual []time.Duration
				for j := 0; j < 10; j++ {
					for arm := range 2 {
						copy(stage, src)
						disabled := (j+arm)%2 == 0
						if disabled {
							stage[6] = 0
						}
						var timer chrono.HighResolutionTimer
						timer.Start()
						err := submit(len(src))
						dt := time.Duration(timer.Stop() * 1e9)
						if err != nil {
							return err
						}
						if j == 0 {
							continue
						}
						if disabled {
							ctrl = append(ctrl, dt)
						} else {
							actual = append(actual, dt)
						}
					}
				}
				slices.Sort(ctrl)
				slices.Sort(actual)
				t.Logf("rays %d points %d empty %v work %v", rays, len(group), ctrl, actual)
				elapsed += actual[4]
				empty += ctrl[4]
				for k := range group {
					_, n, ok := firsthit.Decode(stage[b.ResultOffset()+4*k:])
					if !ok {
						return fmt.Errorf("unknown at %d", k)
					}
					visits += uint64(n)
				}
				return nil
			}, b.ResultOffset())
			if err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("queries %d, samples %d, batches %d, node visits %d, total %v, empty %v, delta %v", len(q), rays, batches, visits, elapsed, empty, elapsed-empty)
	}
}
