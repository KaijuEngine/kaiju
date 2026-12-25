//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
)

func TestCompressedRowsPreparation(t *testing.T) {
	t.Setenv("KAIJU_GI_EXPORT_PLACEMENTS", "")
	parts := []charts.Placement{
		{Positions: []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}, Indices: []uint32{0, 1, 2}},
		{Positions: []matrix.Vec3{{0, 0, 1}, {0, 1, 1}, {1, 0, 1}}, Indices: []uint32{0, 1, 2}},
	}
	path := filepath.Join(t.TempDir(), "geometry.gi")
	var cold []uint32
	build := func(save, load, digest string) error {
		p := piecePreparation{compressed: true}
		defer p.close()
		if err := p.open(parts, save, load, digest); err != nil {
			return err
		}
		if (p.reader != nil) != (load != "") {
			t.Fatal("wrong reuse decision")
		}
		a, l, err := p.atlas(parts, 2, true)
		if err != nil {
			return err
		}
		basis, err := p.basis(parts, l)
		if err != nil {
			return err
		}
		// Limit this CPU fixture to four actual atlas taps. The production
		// loader receives the complete count from the atlas.
		a.Taps, a.Queries = a.Taps[:4], a.Queries[:4]
		return p.compressedRows(parts, l, &a, basis, 4, func(n int, fill func([]uint32) error) error {
			if n == 0 {
				t.Fatal("missing positive exchange")
			}
			got := make([]uint32, 4+n)
			for _, s := range [][]uint32{got[:4], got[4:5], got[5:]} {
				if err := fill(s); err != nil {
					return err
				}
			}
			if cold == nil {
				cold = got
			} else if !slices.Equal(cold, got) {
				t.Fatal("geometry stream changed")
			}
			return nil
		})
	}
	if err := build(path, "", ""); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = build("", path, fmt.Sprintf("%x", sha256.Sum256(raw))); err != nil {
		t.Fatal(err)
	}
	if err = build("", "", ""); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{raw[:len(raw)-1], append(raw, 1)} {
		if err = os.WriteFile(path, bad, 0600); err != nil {
			t.Fatal(err)
		}
		if err = build("", path, fmt.Sprintf("%x", sha256.Sum256(bad))); err == nil {
			t.Fatal("accepted malformed payload")
		}
	}
}

func TestFluxPreparation(t *testing.T) {
	t.Setenv("KAIJU_GI_EXPORT_PLACEMENTS", "")
	parts := []charts.Placement{
		{Positions: []matrix.Vec3{{0, 0, 0}, {.125, 0, 0}, {0, .125, 0}}, Indices: []uint32{0, 1, 2}},
		{Positions: []matrix.Vec3{{0, 0, 1}, {0, .125, 1}, {.125, 0, 1}}, Indices: []uint32{0, 1, 2}},
	}
	path := filepath.Join(t.TempDir(), "swept.gi")
	run := func(save, read, digest string) ([]uint32, []uint32) {
		t.Helper()
		p := piecePreparation{flux: true, intervals: true}
		defer p.close()
		if err := p.open(parts, save, read, digest); err != nil || (p.reader != nil) != (read != "") {
			t.Fatal("unexpected flux identity", err)
		}
		a, l, err := p.atlas(parts, 2, true)
		if err != nil {
			t.Fatal(err)
		}
		basis, err := p.basis(parts, l)
		if err != nil {
			t.Fatal(err)
		}
		offsets, words, err := p.intervalRows(parts, l, &a, basis, len(a.Taps), true)
		if err != nil || len(words) == 0 {
			t.Fatal("missing positive path", err)
		}
		return offsets, words
	}
	o, w := run(path, "", "")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	a, b := run("", path, digest)
	if !slices.Equal(o, a) || !slices.Equal(w, b) {
		t.Fatal("flux geometry changed on reload")
	}
	old := piecePreparation{intervals: true}
	defer old.close()
	if err := old.open(parts, "", path, digest); err != nil || old.reader != nil || !old.intervals || old.flux {
		t.Fatal("control reused incompatible swept file", err)
	}
	parts[1].Positions[0][2] = 1.125
	moved := piecePreparation{intervals: true, flux: true}
	defer moved.close()
	if err := moved.open(parts, "", path, digest); err != nil || moved.reader != nil || !moved.intervals || !moved.flux {
		t.Fatal("lost swept mode on a geometry change", err)
	}
}

func TestPiecePreparationIdentity(t *testing.T) {
	a := charts.Placement{Positions: []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}, Indices: []uint32{0, 1, 2}}
	b := a
	b.Indices = []uint32{2, 0, 1}
	path := filepath.Join(t.TempDir(), "piece.gi")
	parts := []charts.Placement{a, b}
	var w piecePreparation
	if err := w.open(parts, path, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := w.writer.Flush(); err != nil {
		t.Fatal(err)
	}
	w.close()
	if err := w.open(parts, path, "", ""); err == nil {
		t.Fatal("overwrote existing geometry")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	test := func(s []charts.Placement, wantRead, wantError bool) {
		t.Helper()
		var p piecePreparation
		defer p.close()
		if err := p.open(s, "", path, digest); (err != nil) != wantError || (p.reader != nil) != wantRead {
			t.Fatal("wrong reuse decision", err)
		}
	}
	test(parts, true, false)
	test([]charts.Placement{b, a}, false, false)
	test([]charts.Placement{a}, false, false)
	a.Positions[0][0] = .000001
	test(parts, false, false)
	a.Positions[0][0] = 0
	test(parts, true, false)
	raw[2] ^= 1
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	test(parts, false, true)
}
