package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"math"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// Serialize identical logical inputs in both binaries, independent of Go's
// padding, heap addresses, backing array grouping and private link layout.
type canonicalDigest struct {
	h    hash.Hash
	word [8]byte
}

func (d *canonicalDigest) put(x uint64) {
	binary.LittleEndian.PutUint64(d.word[:], x)
	d.h.Write(d.word[:])
}

func (d *canonicalDigest) value(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		d.value(v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			d.value(v.Field(i))
		}
	case reflect.Array, reflect.Slice:
		d.put(uint64(v.Len()))
		for i := range v.Len() {
			d.value(v.Index(i))
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		d.put(v.Uint())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		d.put(uint64(v.Int()))
	case reflect.Float32:
		d.put(uint64(math.Float32bits(float32(v.Float()))))
	case reflect.Float64:
		d.put(math.Float64bits(v.Float()))
	case reflect.Bool:
		if v.Bool() {
			d.put(1)
		} else {
			d.put(0)
		}
	default:
		panic(v.Kind().String())
	}
}

func (d *canonicalDigest) finish() string {
	s := fmt.Sprintf("%x", d.h.Sum(nil))
	d.h.Reset()
	return s
}

func packedLamp(step int) incident.Point {
	return incident.Point{Position: matrix.Vec3{-3, 2.35, 2.1 + matrix.Float(step)*.06},
		Radiance: matrix.Vec3One().Scale(12), Constant: 1, Linear: .05, Quadratic: .45}
}

func TestGalleryPackedDigest(t *testing.T) {
	for _, open := range []bool{false, true} {
		build := galleryColdBuild(t, open, true)
		f := build()
		t.Logf("storage open=%v bytes=%d", open, f.Bytes())
		v := reflect.ValueOf(f).Elem()
		c := v.FieldByName("cache").Elem()
		d := canonicalDigest{h: sha256.New()}
		d.value(c.FieldByName("donors"))
		donors := d.finish()
		rows := c.FieldByName("rows")
		if rows.Len() != 6228 {
			t.Fatalf("got %d rows", rows.Len())
		}
		count := 0
		for i := 0; i < rows.Len(); i++ {
			r := rows.Index(i)
			if r.Kind() == reflect.Slice {
				d.put(uint64(r.Len()))
				for j := 0; j < r.Len(); j++ {
					link := r.Index(j)
					d.put(link.FieldByName("index").Uint())
					d.value(link.FieldByName("reflectance"))
					count++
				}
			} else {
				indices, weights := r.FieldByName("indices"), r.FieldByName("reflectance")
				if indices.Len() != weights.Len() {
					t.Fatalf("row %d has inconsistent columns", i)
				}
				d.put(uint64(indices.Len()))
				for j := 0; j < indices.Len(); j++ {
					d.put(indices.Index(j).Uint())
					d.value(weights.Index(j))
					count++
				}
			}
		}
		if int(c.FieldByName("links").Int()) != count {
			t.Fatal("incorrect link ledger")
		}
		links := d.finish()
		d.value(c.FieldByName("propagation"))
		for _, name := range []string{"surfaces", "padding", "seams", "emitted"} {
			d.value(v.FieldByName(name))
		}
		meta := d.finish()
		t.Logf("canonical open=%v count=%d links=%d donors=%s rows=%s state=%s", open, f.Donors(), count, donors, links, meta)
		for _, temporal := range []bool{false, true} {
			if temporal {
				f = build()
			}
			solve := f.Update
			if temporal {
				solve = f.Advance
			}
			for i := range 16 {
				lamp := packedLamp(i)
				if i == 15 {
					lamp.Radiance = matrix.Vec3{}
				}
				values, changed, err := solve([]incident.Point{lamp})
				if err != nil || !changed || len(values) != 6228 {
					t.Fatalf("solve %d: %v, changed=%v, sites=%d", i, err, changed, len(values))
				}
				d.value(reflect.ValueOf(values))
				d.put(uint64(f.FeedbackAge()))
				if i == 15 {
					for _, x := range values {
						if x != (matrix.Vec3{}) {
							t.Fatal("blackout retained light")
						}
					}
				}
			}
			t.Logf("canonical open=%v temporal=%v radiance=%s", open, temporal, d.finish())
		}
	}
}

func BenchmarkGalleryPackedAdvance(b *testing.B) {
	for _, open := range []bool{false, true} {
		b.Run(fmt.Sprintf("open=%v", open), func(b *testing.B) {
			f := galleryColdBuild(b, open, false)()
			if _, _, err := f.Update([]incident.Point{packedLamp(0)}); err != nil {
				b.Fatal(err)
			}
			i := 0
			for b.Loop() {
				i = (i + 1) % 28
				if _, changed, err := f.Advance([]incident.Point{packedLamp(min(i, 28-i))}); err != nil || !changed {
					b.Fatal(err, changed)
				}
			}
		})
	}
}
