// Copyright (c) 2015-present Brent Farris. MIT License.

package chartref

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/incident"
)

// TestSavedGeometry checks face ownership and query validity at every covered
// center. The neutral donor material and synthetic lamp exercise the geometry
// only. These samples cannot be used to score a rendered scene.
func TestSavedGeometry(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to chartcheck.py outputs")
	}
	for _, name := range []string{"ceramic", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var scene struct {
				Objects []struct {
					charts.Placement
					Translation matrix.Vec3
				}
			}
			if err := json.Unmarshal(data, &scene); err != nil {
				t.Fatal(err)
			}
			var parts []charts.Placement
			var faces []incident.Triangle
			for _, obj := range scene.Objects {
				for j, p := range obj.Positions {
					obj.Positions[j] = p.Add(obj.Translation)
				}
				parts = append(parts, obj.Placement)
				for j := 0; j < len(obj.Indices); j += 3 {
					f := incident.Triangle{Albedo: matrix.Vec3{.5, .5, .5}}
					for k := range f.P {
						f.P[k] = obj.Positions[obj.Indices[j+k]]
					}
					faces = append(faces, f)
				}
			}
			layout, err := charts.BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			sites, err := charts.MapCenters(parts, layout, 512, 256, false)
			if err != nil {
				t.Fatal(err)
			}
			var queries []Query
			for _, s := range sites.Sites {
				if s.Valid {
					queries = append(queries, Query{int(s.Face), s.Position})
				}
			}
			lights := []incident.Source{{Position: matrix.Vec3{0, 1.5, 0}, Radiance: matrix.Vec3One(), Constant: 1, Quadratic: .05}}
			out, err := Evaluate(faces, lights, nil, queries, 16, 13)
			if err != nil {
				t.Fatal(err)
			}
			positive := 0
			for _, e := range out {
				const bound = .5 / math.Pi
				if !within(e.RGB, 0, bound) || !within(e.StdErr, 0, bound) {
					t.Fatal("neutral fixture outside radiant bound", e)
				}
				if e.RGB[0] > 0 {
					positive++
				}
			}
			t.Logf("%d faces, %d covered, %d positive at 16 rays", len(faces), len(queries), positive)
			if len(out) != len(queries) || positive == 0 {
				t.Fatal("missing covered center estimates")
			}
		})
	}
}
