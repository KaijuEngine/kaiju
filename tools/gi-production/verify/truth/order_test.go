// Copyright (c) 2015-present Brent Farris. MIT License.
package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestGalleryLinkOrder(t *testing.T) {
	out := os.Getenv("KAIJU_GALLERY_DUMP")
	if out == "" {
		t.Skip("set KAIJU_GALLERY_DUMP to an empty directory")
	}
	for _, open := range []bool{false, true} {
		f := galleryColdBuild(t, open, true)()
		c := reflect.ValueOf(f).Elem().FieldByName("cache").Elem()
		d := canonicalDigest{h: sha256.New()}
		d.value(c.FieldByName("donors"))
		d.value(c.FieldByName("propagation").Elem().FieldByName("taps"))
		d.value(c.FieldByName("propagation").Elem().FieldByName("contractive"))
		t.Logf("open=%t donors+taps=%s storage=%d", open, d.finish(), f.Bytes())
		file, err := os.OpenFile(filepath.Join(out, fmt.Sprintf("%t.bin", open)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		for tick := 0; tick < 363; tick++ {
			pos := matrix.Vec3{-3, 2.35, 2.1}
			pos[2] += 1.25 * matrix.Sin(4*matrix.Deg2Rad(180)*(matrix.Float(tick%360)/360))
			lamps := []incident.Point{{Position: pos, Radiance: matrix.Vec3One().Scale(12), Constant: 1, Linear: .05, Quadratic: .45}}
			if tick >= 324 && tick < 360 {
				lamps = nil
			}
			a, _, err := f.Advance(lamps)
			if err != nil || len(a) != 6228 {
				t.Fatal(err, len(a))
			}
			if err := binary.Write(file, binary.LittleEndian, uint32(f.FeedbackAge())); err != nil {
				t.Fatal(err)
			}
			if err := binary.Write(file, binary.LittleEndian, a); err != nil {
				t.Fatal(err)
			}
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
