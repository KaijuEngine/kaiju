// Copyright (c) 2015-present Brent Farris. MIT License.

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"os"
	"reflect"
	"runtime"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// Freeze the inputs before measuring. The open wall uses the same 10 m
// translation as the Stage control. No previous snapshot is available.
func galleryColdBuild(t testing.TB, open, verify bool) func() *incident.Field {
	t.Helper()
	path := os.Getenv("KAIJU_GALLERY_INPUT")
	if path == "" {
		t.Skip("set KAIJU_GALLERY_INPUT to the JSON returned by truth.py scene()")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s scene
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	tile, err := png.Decode(bytes.NewReader(s.Stone))
	if err != nil || tile.Bounds().Dx() != 128 || tile.Bounds().Dy() != 128 {
		t.Fatal("bad Gallery tile", err)
	}
	for i := range s.texels {
		v, _, _, _ := tile.At(i%128, i/128).RGBA()
		s.texels[i] = float64(v) / 65535
	}
	s.prepare(open)
	faces, materialAt, err := s.inputs(verify && !open)
	if err != nil {
		t.Fatal(err)
	}
	levels, err := incident.AdaptiveLevels(faces)
	if err != nil {
		t.Fatal(err)
	}
	return func() *incident.Field {
		f, err := incident.NewGuidedPropagation(faces, levels, 168, materialAt, .35, 16)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
}

// Inspect private numerical data in this test without adding an engine API.
// DeepEqual on the entire Field also compares the BVH worker configuration,
// which intentionally differs between the two runs.
func sameColdData(a, b reflect.Value) bool {
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Pointer:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return sameColdData(a.Elem(), b.Elem())
	case reflect.Struct:
		for i := range a.NumField() {
			if !sameColdData(a.Field(i), b.Field(i)) {
				return false
			}
		}
	case reflect.Array, reflect.Slice:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !sameColdData(a.Index(i), b.Index(i)) {
				return false
			}
		}
	case reflect.Float32, reflect.Float64:
		return math.Float64bits(a.Float()) == math.Float64bits(b.Float())
	default:
		return a.Equal(b)
	}
	return true
}

func TestGalleryColdConstruction(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	for _, open := range []bool{false, true} {
		build := galleryColdBuild(t, open, true)
		runtime.GOMAXPROCS(1)
		control := build()
		runtime.GOMAXPROCS(4)
		parallel := build()
		if control.Bytes() != parallel.Bytes() {
			t.Fatalf("storage mismatch open=%t", open)
		}
		for _, name := range []string{"cache", "surfaces", "seams", "padding"} {
			a := reflect.ValueOf(control).Elem().FieldByName(name)
			b := reflect.ValueOf(parallel).Elem().FieldByName(name)
			if !a.IsValid() || !b.IsValid() || !sameColdData(a, b) {
				t.Fatalf("%s mismatch open=%t", name, open)
			}
		}
		t.Logf("open=%t donors=%d retained=%d", open, control.Donors(), control.Bytes())
		for i := range 16 {
			point := incident.Point{Position: matrix.Vec3{-3, 2.35, 2.1 + matrix.Float(i)*.06},
				Radiance: matrix.Vec3One().Scale(12), Constant: 1, Linear: .05, Quadratic: .45}
			if i == 15 {
				point.Radiance = matrix.Vec3{}
			}
			a, ac, ae := control.Update([]incident.Point{point})
			b, bc, be := parallel.Update([]incident.Point{point})
			if ae != nil || be != nil || ac != bc || len(a) != 6228 || len(a) != len(b) {
				t.Fatal("update mismatch", ae, be)
			}
			for site := range a {
				for k := range 3 {
					if math.Float64bits(float64(a[site][k])) != math.Float64bits(float64(b[site][k])) {
						t.Fatalf("lighting mismatch open=%t pose=%d site=%d channel=%d", open, i, site, k)
					}
				}
			}
		}
	}
}

func BenchmarkGalleryColdConstruction(b *testing.B) {
	for _, open := range []bool{false, true} {
		b.Run(fmt.Sprintf("open=%t", open), func(b *testing.B) {
			build := galleryColdBuild(b, open, false)
			var field *incident.Field
			b.ReportAllocs()
			for b.Loop() {
				field = build()
			}
			b.ReportMetric(float64(field.Bytes()), "retained-B")
		})
	}
}
