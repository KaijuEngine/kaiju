// Copyright (c) 2015-present Brent Farris. MIT License.

// Optional candidate adapter. None of these values enter the integrator.
package main

import (
	"fmt"
	"log"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func init() { measure = compareOrders }

func compareOrders(f fixture, target series, cell float64) bool {
	faces, sample, err := f.inputs(false)
	if err != nil {
		log.Fatal(err)
	}
	levels, err := incident.AdaptiveLevels(faces)
	if err != nil {
		log.Fatal(err)
	}
	l := f.light
	points := []incident.Point{{Position: fp(l.p), Radiance: matrix.Vec3One().Scale(matrix.Float(l.power)), Constant: matrix.Float(l.constant), Linear: matrix.Float(l.linear), Quadratic: matrix.Float(l.quadratic)}}
	long, _ := target.stats(depth)
	good := true
	var first vec
	for _, d := range []int{1, 2, 4, 8, 16} {
		field, err := incident.NewPropagation(faces, levels, 168, sample, matrix.Float(cell), d)
		if err != nil {
			log.Fatal(err)
		}
		update := func(lights []incident.Point, changed bool) []matrix.Vec3 {
			values, fresh, e := field.Update(lights)
			if e != nil || fresh != changed || len(values) == 0 {
				log.Fatal("update failed ", e)
			}
			for _, v := range values {
				if !finite(vec{float64(v[0]), float64(v[1]), float64(v[2])}) {
					log.Fatal("invalid field")
				}
			}
			return values
		}
		v := slices.Clone(update(points, true))
		if !slices.Equal(v, update(points, false)) {
			log.Fatal("stationary drift")
		}
		for _, x := range update(nil, true) {
			if x != (matrix.Vec3{}) {
				log.Fatal("source removal left energy")
			}
		}
		if !slices.Equal(v, update(points, true)) {
			log.Fatal("source return drift")
		}
		value, diagonal := f.bilinear(f.p, v, levels)
		tri := f.read(f.p, v, levels)
		if diagonal != 0 {
			log.Fatal("diagonal mismatch ", diagonal)
		}
		if d == 1 {
			first = value
		}
		ref, _ := target.stats(d)
		fmt.Printf("  production d=%02d RGB=(%s) Y=%.9g triY=%.9g laterY=%.9g donors=%d bytes=%d", d, rgb(value), Y(value), Y(tri), Y(value.Subtract(first)), field.Donors(), field.Bytes())
		pass := value == (vec{}) && tri == (vec{})
		if !f.p.sealed && !(f.hidden && d == 1) {
			bias := Y(value)/Y(ref) - 1
			settled := Y(value)/Y(long) - 1
			fmt.Printf(" depthBias=%+.2f%% longBias=%+.2f%%", 100*bias, 100*settled)
			pass = math.Abs(bias) <= .15 && (d != 16 || math.Abs(settled) <= .15 && Y(value) > Y(first))
		}
		if !pass {
			fmt.Print(" MISS")
			good = false
		}
		fmt.Println()
	}
	fmt.Printf("  cell=%g cold/idle/removal/return passed\n", cell)
	return good
}
