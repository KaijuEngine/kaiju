// Copyright (c) 2015-present Brent Farris. MIT License.

package main

import (
	"fmt"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"log"
	"math"
	"slices"
)

func temporal(s *scene) {
	faces, sample, err := s.inputs(false)
	if err != nil {
		log.Fatal(err)
	}
	levels, err := incident.AdaptiveLevels(faces)
	if err != nil {
		log.Fatal(err)
	}
	build := func() *incident.Field {
		f, err := incident.NewGuidedPropagation(faces, levels, 168, sample, .35, 16)
		if err != nil {
			log.Fatal(err)
		}
		return f
	}
	exact, rolling := build(), build()
	worst := 0.
	peak := 0.
	rebases := 0
	minRatio, maxRatio := 1., 1.
	luminance := func(v matrix.Vec3) float64 { return .2126*float64(v[0]) + .7152*float64(v[1]) + .0722*float64(v[2]) }
	for tick := 0; tick < 363; tick++ {
		pos := matrix.Vec3{-3, 2.35, 2.1}
		pos[2] += 1.25 * matrix.Sin(4*matrix.Deg2Rad(180)*(matrix.Float(tick%360)/360))
		lamps := []incident.Point{{Position: pos, Radiance: matrix.Vec3One().Scale(12), Constant: 1, Linear: .05, Quadratic: .45}}
		if tick >= 324 && tick < 360 {
			lamps = nil
		}
		v, _, err := exact.Update(lamps)
		if err != nil {
			log.Fatal(err)
		}
		a, _, err := rolling.Advance(lamps)
		if len(lamps) != 0 && rolling.FeedbackAge() == 0 {
			rebases++
		}
		if err != nil {
			log.Fatal(err)
		}
		if _, changed, err := rolling.Confirm(lamps); err != nil || changed {
			log.Fatal("same-frame re-evaluation")
		}
		var sum, ref, absolute float64
		for i := range v {
			for k, x := range a[i] {
				if !(x >= 0 && x <= 65504) {
					log.Fatal("invalid light")
				}
				peak = max(peak, math.Abs(float64(v[i][k]-x)))
			}
			ref += luminance(v[i])
			sum += luminance(a[i])
			absolute += math.Abs(luminance(a[i]) - luminance(v[i]))
		}
		if lamps == nil {
			if ref != 0 || sum != 0 {
				log.Fatal("stale blackout")
			}
		} else {
			if !(ref > 0) {
				log.Fatal("missing positive control")
			}
			worst = max(worst, absolute/ref)
			minRatio, maxRatio = min(minRatio, sum/ref), max(maxRatio, sum/ref)
			if tick == 0 || tick == 360 || tick%60 == 0 {
				fmt.Printf("tick %d error %.6g brightness %.6g\n", tick, absolute/ref, sum/ref)
			}
		}
		if tick == 362 {
			b, _, err := rolling.Advance(lamps)
			if err != nil || !slices.Equal(b, v) {
				log.Fatal("first stationary call did not settle")
			}
			if _, changed, err := rolling.Advance(lamps); err != nil || changed {
				log.Fatal("stationary drift")
			}
		}
	}
	fmt.Printf("Lit full solutions %d\n", rebases)
	fmt.Printf("363 ticks sites=%d donors=%d worst relative absolute Y=%.6g brightness=%.6g..%.6g peak linear RGB delta=%.6g\n", lenSites(levels), rolling.Donors(), worst, minRatio, maxRatio, peak)
	if worst > .15 || minRatio < .95 || maxRatio > 1.05 {
		log.Fatal("temporal screen miss")
	}
}
func lenSites(levels []uint8) int {
	total := 0
	for _, level := range levels {
		n := int(level)
		total += (n + 1) * (n + 2) / 2
	}
	return total
}
