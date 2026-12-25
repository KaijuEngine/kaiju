// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"bytes"
	"testing"

	"kaijuengine.com/matrix"
)

func TestBandPartition(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{
		{[]matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .75, 0}}, []uint32{0, 1, 2}},
		{[]matrix.Vec3{{.4, .03, 0}, {.4, .23, 0}, {.45, .13, .05}}, []uint32{0, 1, 2}},
	}
	l, _ := contactFixture(t, parts)
	a, err := BuildBandPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	point := matrix.Vec3{.400005, .13, 0}
	key := a.owner(0, point, nil)
	if key == cacheUnknown || int(key) < len(a.Rects)-len(a.bands) {
		t.Fatal("missing interior constant", key, len(a.bands))
	}
	for _, x := range []matrix.Float{.4, .400001, .40001} {
		if k := a.owner(0, matrix.Vec3{x, .13, 0}, nil); k != cacheUnknown {
			t.Fatal("boundary inherited a neighbor", x, k)
		}
	}
	if a.PackBands(make([]uint32, a.BandWords()-1)) == nil {
		t.Fatal("accepted truncated destination")
	}
	var stream bytes.Buffer
	if err := a.WriteBandPrepared(&stream); err != nil {
		t.Fatal(err)
	}
	body := stream.Bytes()
	if _, err := ReadBandPrepared(bytes.NewReader(body[:len(body)-1]), len(l.FaceChart)); err == nil {
		t.Fatal("truncated extension accepted")
	}
	a.bands[0].samples[2].Face = 1
	if _, err := a.packetSamples([]contactFace{{}, {}}, len(a.Queries)-len(a.bands)); err == nil {
		t.Fatal("invalid sample accepted")
	}

	// Reject a crossing wall, even one which intercepts only a lifted
	// segment between the four integration points.
	parts = append(parts, Placement{[]matrix.Vec3{{.32, .13, 8e-6}, {.48, .13, 8e-6}, {.4, .13, .01}}, []uint32{0, 1, 2}})
	l, _ = contactFixture(t, parts)
	a, err = BuildBandPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range a.bands {
		if b.face == 0 && b.other == 1 {
			t.Fatal("band crossed concurrent blocker")
		}
	}
	if a.owner(0, point, nil) != cacheUnknown {
		t.Fatal("open address at crossing")
	}
}
