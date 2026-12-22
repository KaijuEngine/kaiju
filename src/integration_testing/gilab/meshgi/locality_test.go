package meshgi

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Preserve the original Experiment 21 all-placement path as a control.
// It deliberately pays for the placement array and whole-tree refit.
func fullRefit(s *Scene, index int, m matrix.Mat4) error {
	if s.Instances[index].Transform == m {
		return nil
	}
	items := make([]tinybvh.Instance, len(s.Instances))
	for j := range items {
		items[j] = s.tree.InstanceAt(uint32(j))
	}
	items[index].Transform = m
	before := s.tree.StorageBytes()
	if err := s.tree.UpdateInstances(items); err != nil {
		return err
	}
	s.Bytes += s.tree.StorageBytes() - before
	s.Instances[index].Transform = m
	box, _ := s.tree.Bounds()
	s.Min, s.Max = box.Min, box.Max
	local, _ := items[index].BLAS.Bounds()
	s.changedMin = m.TransformPoint(local.Min)
	s.changedMax = s.changedMin
	for mask := 1; mask < 8; mask++ {
		p := local.Min
		for k := range 3 {
			if mask&(1<<k) != 0 {
				p[k] = local.Max[k]
			}
		}
		q := m.TransformPoint(p)
		s.changedMin = matrix.Vec3Min(s.changedMin, q)
		s.changedMax = matrix.Vec3Max(s.changedMax, q)
	}
	s.changed = index
	s.revision++
	return nil
}

func movePlacement() func(*Scene, int, matrix.Mat4) error {
	if persistentRun() || energyRun() || differentialRun() || selectiveRun() || indexedRun() {
		return (*Scene).SetTransform
	}
	return fullRefit
}

func wallHit(i int) Hit {
	return Hit{Position: vec{scalar(i%12)*.41 - 2.25, scalar(i/12)*.54 + .36, -2}, Normal: vec{0, 0, 1}, Albedo: vec{.64, .57, .53}}
}

// Reference the same physical wall across every zoom with 4096-path
// independent diffuse walks at eight evenly spaced lamp positions. The two
// halves give a measure of reference noise. No cached lighting is consulted.
func TestMeshWallReference(t *testing.T) {
	requireScale(t)
	scene, _ := roomGrid(t)
	s := NewSolver(scene, Config{Pages: 1})
	var samples [8 * 60][2]vec
	parallel(len(samples), func(k int) {
		i, j := k%60, (1+k/60)*8
		_, l := pose(0)
		l.Position[0] = 1.6 * matrix.Sin(scalar(j)*math.Pi/32)
		h := wallHit(i)
		rng := rand.New(rand.NewPCG(uint64(k), 22))
		for q := range 2 {
			for range 2048 {
				samples[k][q].AddAssign(walk(s, h, l, rng))
			}
			samples[k][q].ScaleAssign(1. / 2048)
		}
	})
	for k, halves := range samples {
		v := halves[0].Add(halves[1]).Scale(.5)
		if !(luminance(v) > 0) {
			t.Fatal("unlit reference", k, v)
		}
		t.Logf("WALLREF,%d,%d,%.9f,%.9f,%.9f,%.9f", (1+k/60)*8-1, k%60, v[0], v[1], v[2], difference(halves[0], halves[1])*.5)
	}
}

// Keep the same nearby room, moving lamp and diffuse panel. Increase the
// number of loaded rooms behind its walls. Rebuild a fresh cache for each
// trial. Reverse sweep order on alternating trials to expose clock drift.
func TestMeshLocality(t *testing.T) {
	requireScale(t)
	move := movePlacement()
	counts := []int{1, 16, 256, 1024}
	for trial := range 3 {
		for j := range counts {
			k := j
			if trial%2 != 0 {
				k = len(counts) - 1 - j
			}
			n := counts[k]
			w := room(10)
			panel := &Mesh{
				Positions: []vec{{-.7, .1, -.4}, {.7, .1, -.4}, {.7, 2, -.4}, {-.7, 2, -.4}},
				Indices:   []uint32{0, 1, 2, 0, 2, 3}, Albedo: vec{.71, .26, .18},
			}
			items := []Instance{placed(w, 0), placed(panel, 0)}
			for i := 1; i < n; i++ {
				items = append(items, placed(w, scalar(i)*10))
			}
			scene, err := NewScene(items)
			if err != nil {
				t.Fatal(err)
			}
			s := NewSolver(scene, workloadConfig(Config{Spacing: .2, Pages: 512}))
			geometryBytes := scene.Bytes
			c, l := pose(0)
			for range 32 {
				s.Update(c, l)
			}
			// Record the full update independently of internal solver timings.
			// Keep all validation and logging outside the measured interval.
			var samples []Sample
			for i := range 64 {
				l.Position[0] = 1.6 * matrix.Sin(scalar(i+1)*math.Pi/32)
				m := matrix.Mat4Identity()
				m.Translate(vec{scalar(i+1)/24 - 1.35, 0, 0})
				start := time.Now()
				err := move(scene, 1, m)
				if err != nil {
					t.Fatal(err)
				}
				after := time.Now()
				r := s.Update(c, l)
				elapsed := time.Since(start)
				if i == 0 {
					t.Logf("REFITINDEX,%d,%d,%d", n, trial, scene.Bytes-geometryBytes)
				}
				var energy scalar
				np := 0
				samples = s.Samples(samples)
				for _, p := range samples {
					if p.Instance == 1 {
						np++
						energy += reflectedIndirect(s, p)
					}
				}
				t.Logf("LOCAL,%d,%d,%d,%.6f,%.6f,%.6f,%d,%d,%d,%d,%d,%d,%d,%d,%.9f", n, trial, i, ms(after.Sub(start)), ms(r.Total), ms(elapsed), r.Bytes, r.Fresh, r.Replayed, r.Direct, r.Active, r.Invalidated, r.Misses, np, energy/scalar(max(np, 1)))
				if indexedRun() {
					t.Logf("LOCAL26,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", n, trial, i,
						r.TransferEdges, r.ChangedSources, r.Corrected, r.TransferRegions, r.Rebuilt, r.Unmapped, r.TransferDropped,
						r.RetainedLinks, r.InvalidatedLinks, r.Pruned, r.ScannedLinks, r.AffectedJobs,
						r.RayChecks, r.RaySlots, r.CameraChecks, r.IndexBytes, r.IndexFallbacks)
				} else if selectiveRun() {
					t.Logf("LOCSLOTS25,%d,%d,%d,%d,%d,%d", n, trial, i, r.RayChecks, r.RaySlots, r.CameraChecks)
					t.Logf("LOCAL25,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", n, trial, i,
						r.TransferEdges, r.ChangedSources, r.Corrected, r.TransferRegions, r.Rebuilt, r.Unmapped, r.TransferDropped,
						r.RetainedLinks, r.InvalidatedLinks, r.Pruned, r.ScannedLinks, r.AffectedJobs)
				} else if differentialRun() {
					t.Logf("LOCAL24,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", n, trial, i,
						r.TransferEdges, r.ChangedSources, r.Corrected, r.TransferRegions, r.Rebuilt, r.Unmapped, r.TransferDropped)
				}
			}
		}
	}
}
