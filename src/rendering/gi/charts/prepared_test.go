// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

type preparedCounter struct {
	io.Writer
	size, peak int
}

type shortPreparedWriter struct{}

func (shortPreparedWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func (w *preparedCounter) Write(p []byte) (int, error) {
	w.peak = max(w.peak, len(p))
	w.size += len(p)
	return w.Writer.Write(p)
}

func TestPreparedAtlasPublic(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			a, err := BuildExposedPieceAtlas(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			r, w := io.Pipe()
			out := preparedCounter{Writer: w}
			done := make(chan error, 1)
			go func() { err := a.WritePrepared(&out); w.CloseWithError(err); done <- err }()
			got, err := ReadPrepared(r, len(l.FaceChart))
			r.CloseWithError(err)
			if write := <-done; write != nil || err != nil {
				t.Fatal("write", write, "read", err)
			}
			if out.peak > 65536 || !reflect.DeepEqual(a, got) {
				t.Fatal("changed exposed receiver atlas", out.peak)
			}
			t.Logf("faces=%d taps=%d atlas=%d bytes, maximum write=%d, guard backing=%d", len(l.FaceChart), len(got.Taps), out.size, out.peak, got.ExteriorBytes())
		})
	}
}

func TestPreparedAtlasCorruption(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	parts := []Placement{
		{Positions: []matrix.Vec3{{-.5, -.5, 0}, {.5, -.5, 0}, {0, .5, 0}}, Indices: []uint32{0, 1, 2}},
		exteriorBox(),
		{Positions: []matrix.Vec3{{0, 0, 3}, {1, 0, 3}, {.5, .75, 3}}, Indices: []uint32{0, 1, 2}},
		{Positions: []matrix.Vec3{{.375, -1, 2}, {.375, 1, 2}, {.375, 0, 5}}, Indices: []uint32{0, 1, 2}},
	}
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildExposedPieceAtlas(parts, l)
	if err != nil || len(a.volumes) != 1 || len(a.Regions.Nodes) == 0 {
		t.Fatal("fixture", err)
	}
	var buf bytes.Buffer
	if err := a.WritePrepared(&buf); err != nil {
		t.Fatal(err)
	}
	if err := a.WritePrepared(shortPreparedWriter{}); err != io.ErrShortWrite {
		t.Fatal("short write", err)
	}
	size := buf.Len()
	buf.WriteByte(9)
	r := bytes.NewReader(buf.Bytes())
	got, err := ReadPrepared(r, len(a.Axes))
	if err != nil || !reflect.DeepEqual(a, got) {
		t.Fatal("round trip", err)
	}
	if r.Len() != 1 {
		t.Fatal("lost next record")
	}
	raw := buf.Bytes()[:size]
	bad := func(data []byte, faces int) {
		t.Helper()
		if got, err := ReadPrepared(bytes.NewReader(data), faces); err == nil || len(got.Taps) != 0 {
			t.Fatal("invalid section accepted")
		}
	}
	bad(raw, len(a.Axes)+1)
	for _, n := range []int{0, 1, 43, 44, size / 2, size - 1} {
		bad(raw[:n], len(a.Axes))
	}
	faces, leaves := len(a.Axes), len(a.Rects)
	nodes := 44 + 4*faces
	anchors := nodes + 4*len(a.Regions.Nodes)
	axes := anchors + 16*leaves
	rects := axes + 44*faces
	taps := rects + 12*leaves
	queries := taps + 4*len(a.Taps)
	guards := queries + 12*len(a.Queries)
	for label, x := range map[string]struct {
		at int
		v  uint32
	}{
		"tag": {0, 0}, "width": {4, 1}, "count": {16, ^uint32(0)}, "leaves": {20, cacheMaxRegions + 1},
		"root": {44, cacheBranch | 2}, "plane": {nodes, 0x7fc00000}, "cycle": {nodes + 12, cacheBranch},
		"anchor": {anchors, 0x7f800000}, "axis": {axes, 0x7fc00000}, "empty": {rects + 4, 1},
		"tap": {taps, uint32(a.Width * a.Height)}, "duplicate": {taps + 4, a.Taps[0]},
		"face": {queries, uint32(faces)}, "barycentric": {queries + 4, math.Float32bits(1.5)},
		"volume": {guards, 0x7fc00000}, "normal": {guards + 32 + 24 + 4, 0x7ff80000},
	} {
		t.Run(label, func(t *testing.T) {
			b := bytes.Clone(raw)
			binary.LittleEndian.PutUint32(b[x.at:], x.v)
			bad(b, faces)
		})
	}
	a.Queries[0].U = -1
	if a.WritePrepared(io.Discard) == nil {
		t.Fatal("serialized invalid query")
	}
}
