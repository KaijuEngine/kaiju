// Copyright (c) 2015-present Brent Farris. MIT License.
package main

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

type trialPoint struct {
	q      probe
	eye    vec
	l      lamp
	c      coating
	tick   int
	finish string
	ref    estimate
}

type guideScore struct {
	totals
	sumY, estimated, panelY, panelError float64
	rejected, unlit                     int
}

type guideComparison struct {
	points                []trialPoint
	original, fixed, held [2]guideScore
	partition             partitionComparison
}

func (g *glossyWorld) evaluate(t trialPoint, arm int, work *workload) samples {
	if arm == 0 {
		return g.integrate(t.q, t.eye, t.l, t.c, proposalCount, true, work)
	}
	return g.guided(t, work)
}

func (s *guideScore) accumulate(ref estimate, vals samples, w workload) {
	s.work.proposals += w.proposals
	s.work.nearest += w.nearest
	s.work.shadows += w.shadows
	s.work.lit += w.lit
	s.work.panel += w.panel
	s.rejected += w.proposals - w.nearest
	s.unlit += w.nearest - w.lit
	s.sumY += Y(ref.rgb)
	s.panelY += ref.panel
	var mae float64
	for _, v := range vals {
		y := Y(v.rgb)
		must(y >= 0 && !math.IsInf(y, 0), "invalid estimate")
		if ref.rgb == (vec{}) {
			must(v.rgb == (vec{}), "nonzero sealed or dark guide")
		}
		s.estimated += y / batches
		e := math.Abs(y - Y(ref.rgb))
		s.maxError = max(s.maxError, e)
		mae += e / batches
		s.panelError += math.Abs(v.panel-ref.panel) / batches
		if ref.panel > 0 {
			s.observed++
			if v.panel == 0 {
				s.missing++
			}
		}
	}
	s.sumError += mae
}

func (s *guideComparison) add(g *glossyWorld, t trialPoint, held bool) {
	if t.l.power > 0 {
		s.points = append(s.points, t)
	}
	fmt.Printf("MIS %-9s %3d %-9s", t.q.name, t.tick, t.finish)
	var whole samples
	for arm := range 2 {
		var work workload
		values := g.evaluate(t, arm, &work)
		if arm == 1 && g.Partition {
			whole = values
		}
		must(values == g.evaluate(t, arm, &workload{}), "non-deterministic trial")
		if t.l.power > 0 {
			must(work.proposals == proposalCount*batches, "path count mismatch")
		}
		var point guideScore
		point.accumulate(t.ref, values, work)
		if held {
			s.held[arm].accumulate(t.ref, values, work)
		} else {
			s.original[arm].accumulate(t.ref, values, work)
			if t.q.name == "fixed" {
				s.fixed[arm].accumulate(t.ref, values, work)
			}
		}
		mean, _ := values.stats()
		fmt.Printf(" %s meanY=%.8g MAE=%.8g panelY=%.8g panelMAE=%.8g missing=%d/%d",
			armNames[arm], point.estimated, point.sumError, mean.panel, point.panelError, point.missing, point.observed)
	}
	fmt.Println()
	if g.Partition {
		s.partition.add(g, t, held, whole)
	}
}

func (s *guideComparison) holdout(g *glossyWorld) {
	// Existing horizontal floor holdouts from truth/main.go. Never rank,
	// fit, or change proposals using any measured result.
	for _, q := range []probe{
		{name: "Tile-near", object: "Atrium", frame: 64, face: 2, point: vec{.2, 0, -1.3}},
		{name: "Tile-step", object: "Atrium", frame: 110, face: 2, point: vec{.1, 0, -2}},
	} {
		g.Gallery.validate(&q)
		a := float64(q.frame-1) * math.Pi / 180
		eye := vec{.8 * math.Sin(a), 1.55, 3.5 - .8*(1-math.Cos(a))}.Subtract(q.point).Normal()
		l := q.lamp()
		for _, finish := range []string{"polished", "authored", "gunmetal"} {
			c := g.surface(q.id, q.face, q.point)
			switch finish {
			case "polished":
				c.rough = .18
			case "gunmetal":
				m := g.Gallery.Materials["Gunmetal"]
				c = coating{m.Tint, g.Roughness["Gunmetal"], m.Metal}
			}
			ref, se := g.integrate(q, eye, l, c, g.N, false, &workload{}).stats()
			low, _ := g.integrate(q, eye, l, c, g.N/2, false, &workload{}).stats()
			fmt.Printf("holdout %s %d %s RGB=%s Y=%.8g panelY=%.8g panelLow=%.8g drift=%+.4g SE=%.4g\n",
				q.name, q.frame, finish, rgb(ref.rgb), Y(ref.rgb), ref.panel, low.panel, Y(ref.rgb)-Y(low.rgb), se)
			s.add(g, trialPoint{q, eye, l, c, q.frame, finish, ref}, true)
		}
	}
}

var armNames = [2]string{"GGX", "guided"}

func reportGroup(name string, arms [2]guideScore) {
	for arm, a := range arms {
		fmt.Printf("%s %s %+v belowHorizon=%d noLitDonor=%d sumY=%.8g meanRatio=%.5f normalizedMAE=%.5f%% worstAbsY=%.8g panelY=%.8g panelAbsError=%.8g missingPanel=%d/%d\n",
			name, armNames[arm], a.work, a.rejected, a.unlit, a.sumY, a.estimated/a.sumY, 100*a.sumError/a.sumY, a.maxError, a.panelY, a.panelError, a.missing, a.observed)
	}
}

const rounds, repeats = 12, 4

func (s *guideComparison) block(g *glossyWorld, arm int) (float64, time.Duration) {
	var checksum float64
	var w workload
	start := time.Now()
	for range repeats {
		for _, t := range s.points {
			for _, v := range g.evaluate(t, arm, &w) {
				checksum += Y(v.rgb)
			}
		}
	}
	elapsed := time.Since(start)
	must(w.proposals == len(s.points)*batches*proposalCount*repeats, "incomplete timing block")
	return checksum, elapsed
}

func (s *guideComparison) report(g *glossyWorld, baseline totals) {
	raw := s.original[0]
	must(raw.work == baseline.work && raw.sumError == baseline.sumError && raw.maxError == baseline.maxError &&
		s.fixed[0].missing == baseline.missing && s.fixed[0].observed == baseline.observed, "32-path control changed")
	reportGroup("original", s.original)
	reportGroup("fixed", s.fixed)
	reportGroup("held", s.held)
	if g.Partition {
		s.partition.report(s)
		return
	}
	fmt.Printf("sharedBVHHeader=%d vertexBytes=%d BVHArrays=%d guideBytes=%d persistentGuideBytes=0\n",
		unsafe.Sizeof(*g.bvh), uintptr(len(g.Gallery.Parts)*36)*unsafe.Sizeof(matrix.Vec3{}), g.bvh.StorageBytes(), unsafe.Sizeof(donorGuide{}))
	updates := len(s.points) * batches * repeats
	fmt.Printf("%s/%s GOMAXPROCS=%d, %d lamp-on points including sealed, updates/block=%d, alternating AB/BA\n",
		runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0), len(s.points), updates)
	var warm [2]float64
	for arm := range 2 {
		s.block(g, arm)
		var a, b runtime.MemStats
		runtime.ReadMemStats(&a)
		warm[arm], _ = s.block(g, arm)
		runtime.ReadMemStats(&b)
		fmt.Printf("%s warm checksum=%.12g processHeapBytes/block=%d mallocs/block=%d\n",
			armNames[arm], warm[arm], b.TotalAlloc-a.TotalAlloc, b.Mallocs-a.Mallocs)
	}
	var timings [2][rounds]float64
	for r := range rounds {
		for i := range 2 {
			arm := (r + i) % 2
			checksum, elapsed := s.block(g, arm)
			must(warm[arm] == checksum, "timing block changed estimate")
			timings[arm][r] = float64(elapsed.Nanoseconds()) / float64(updates)
		}
	}
	for arm, x := range timings {
		fmt.Printf("%s blockMeanNs/update=%0.1f", armNames[arm], x)
		slices.Sort(x[:])
		fmt.Printf(" median=%.1f min=%.1f max=%.1f\n", (x[rounds/2-1]+x[rounds/2])/2, x[0], x[rounds-1])
	}
}
