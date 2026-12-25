//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
)

// Use exactly the TestTransferEnergy/nocturne development view and original
// foreground weights. Only the operator at the region anchor varies.
func TestNocturneVariableLoss(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires the saved FP32 Nocturne chart export")
	}
	t.Setenv("KAIJU_GI_REGION_TRUTH", "live")
	const name = "nocturne"
	parts := visibleParts(t, dir, name)
	faces, donors := visibleDonors(t, dir, name, parts)
	replay := newTransferReplay(t, parts)
	receivers := transferBarycentrics(faces, replay.taps)
	r := newVisibleRaster(t, parts, replay.layout)
	s := newVisibleSupport(t, parts, replay.layout)
	s.detail = newVisibleDetail(t, parts, replay.layout)
	r.project(t, visibleTourView(name, 12))
	pairs, weights, _ := r.samples(t, s)
	if len(weights) != 40 || len(receivers) != 227463 {
		t.Fatal("Nocturne development probes or regions changed", len(weights), len(receivers))
	}
	probes := make([]chartref.Query, len(weights))
	rows := make([]int, len(weights))
	for i := range probes {
		q := pairs[2*i]
		probes[i] = q
		rows[i] = -1
		replay.sample(q, func(row int) matrix.Vec3 {
			rows[i] = row
			return matrix.Vec3{}
		})
		if rows[i] < 0 {
			t.Fatalf("missing region at probe %d", i)
		}
	}
	materials := firstMaterials(donors)
	field, err := firsthit.NewVariableTransfer(faces, materials, receivers, 32)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("regions=%d donors=%d unsupported=%d links=%d bytes=%d", len(receivers), field.Donors(), field.Unsupported(), field.EdgeCount(), field.Bytes())
	lamp, _ := visibleLamp(name, 12)
	lights := []incident.Source{lamp}
	if _, _, err = field.Update(lights); err != nil {
		t.Fatal(err)
	}
	result, err := field.ReplayVariableRows(receivers, materials, rows)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := chartref.Evaluate(faces, lights, func(i int, u, v matrix.Float) matrix.Vec3 {
		return donors[i].reflectance(u, v)
	}, probes, 16384, 0xc5be3741)
	if err != nil {
		t.Fatal(err)
	}
	var scores [5]reflectorStats
	var front, noFace, noGuard, links int
	for i, row := range result {
		front += row.Front
		noFace += row.NoFace
		noGuard += row.NoGuard
		links += row.Links
		q := probes[i]
		rho := visibleAlbedo(q, faces[q.Face], &donors[q.Face])
		for k, value := range [...]matrix.Vec3{row.Exact, row.ExactAtFace, row.ExactAtGuard, row.Substituted, row.Compressed} {
			scores[k].add(ref[i], value, rho, weights[i], 0, 0)
		}
	}
	t.Logf("directions=%d front=%d noFace=%d noGuard=%d retainedMass=%d links=%d", len(rows)*1024, front, noFace, noGuard, front-noFace-noGuard, links)
	for i, method := range [...]string{"exact hit", "exact on represented faces", "exact on guarded paths", "guarded substitution", "variable compressed"} {
		e := scores[i]
		if !(e.err.truth > 0) || e.positive != 40 {
			t.Fatal("incomplete reference")
		}
		t.Logf("%s pixels=%d Y NMAE=%.3f%% brightness=%.3f%% ref SE=%.3f%% missing red=%d/%d", method, e.pixels, 100*e.err.absolute/e.err.truth, 100*e.err.estimate/e.err.truth, 100*e.err.noise/e.err.truth, e.lost, e.positive)
	}
}
