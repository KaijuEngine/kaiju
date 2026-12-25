// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestVariableTransferPacking(t *testing.T) {
	if unsafe.Sizeof(transferEdge{}) != 3 {
		t.Fatal("incorrect edge size")
	}
	for _, id := range []uint16{1, 255, 256, 8193, transferDonors} {
		for mass := uint16(1); mass <= weightedDirections; mass++ {
			i, m := packEdge(id, mass).unpack()
			if i != uint32(id) || m != uint32(mass) {
				t.Fatal("pack mismatch", i, m, id, mass)
			}
		}
	}
	f, m, q := transferRoom()
	if _, err := NewVariableTransfer(f, m, make([]Query, 1<<18+1), 32); err == nil {
		t.Fatal("unbounded receiver count")
	}
	if _, err := NewVariableTransfer(f, m, q, 0); err == nil {
		t.Fatal("unbounded width")
	}
}

func TestVariableTransferPartition(t *testing.T) {
	checkTransferPartition(t, transferVariable)
}

func TestVariableTransferMass(t *testing.T) {
	f, m, _ := transferRoom()
	for i := range f[1].P {
		f[1].P[i][0] /= 16
		f[1].P[i][1] /= 16
	}
	m[1] = ConstantFace(matrix.Vec3{}, matrix.Vec3{1, 0, 1})
	// Mix nearly full, sparse and empty rows across worker and batch
	// boundaries. With one uniform emitter, any change in signal vs the
	// uncompressed mass indicates a packing or offset error.
	q := make([]Query, 393)
	for i := range q {
		q[i] = Query{U: .25 + matrix.Float(i%17)/80, V: .5}
	}
	a, err := NewVariableTransfer(f, m, q, 32)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewWeightedTransfer(f, m, q, 32)
	if err != nil {
		t.Fatal(err)
	}
	want, _, err := b.Update(nil)
	if err != nil {
		t.Fatal(err)
	}
	got, changed, err := a.Update(nil)
	if err != nil || !changed || !slices.Equal(got, want) || a.Unsupported() != b.Unsupported() {
		t.Fatal("changed mass", err, changed)
	}
	if a.links != nil || a.weights != nil || 4*cap(a.offsets)+3*cap(a.edges) > variableBytes ||
		len(a.offsets) != len(q)+1 || a.offsets[0] != 0 || int(a.offsets[len(q)]) != a.EdgeCount() {
		t.Fatal("invalid storage")
	}
	lo, hi := variableWidth, 0
	for i := range q {
		row := a.edges[a.offsets[i]:a.offsets[i+1]]
		lo, hi = min(lo, len(row)), max(hi, len(row))
		sum := uint32(0)
		for _, e := range row {
			id, mass := e.unpack()
			if int(id) > a.Donors() || mass == 0 {
				t.Fatal("invalid link", id, mass)
			}
			sum += mass
		}
		if matrix.Float(sum)/weightedDirections != got[i][0] {
			t.Fatal("row mass", i, sum, got[i])
		}
	}
	if lo >= hi || hi != 96 {
		t.Fatal("expected variable widths", lo, hi)
	}
	m[1] = ConstantFace(matrix.Vec3{}, matrix.Vec3{})
	black, err := NewVariableTransfer(f, m, q, 32)
	if err != nil || !slices.Equal(black.edges, a.edges) || !slices.Equal(black.offsets, a.offsets) {
		t.Fatal("selection depends on tint", err)
	}
}

func TestVariableTransferPressure(t *testing.T) {
	// The smallest proportional share occurs at the maximum receiver count.
	const n = 1 << 18
	capacity := (variableBytes - 4*(n+1)) / 3
	rows := make([]variableRow, variableBatch)
	for i := range rows {
		rows[i].n, rows[i].donors, rows[i].faces = 1024, 1<<uint(i%10), 1
	}
	budget := capacity * variableBatch / n
	variableWidths(rows, variableWidth, budget)
	for i, row := range rows {
		if row.width < 1 || row.width > min(row.donors, variableWidth) {
			t.Fatal("invalid width", i, row.width)
		}
		budget -= row.width
	}
	if budget != 0 || rows[9].width <= rows[1].width {
		t.Fatal("incorrect distribution", budget)
	}

	b := transferBuilder{points: make([]transferPoint, 12)}
	for i := range b.points {
		b.points[i].query.Face = uint32(i)
	}
	// One common neutral triangle and eleven one-ray patches. At 12
	// links, even the smallest patch must retain its own response.
	row := &variableRow{n: 1024, donors: 12, faces: 12}
	for i := range row.ids {
		row.ids[i] = uint16(min(12, i+1))
	}
	for width := 1; width <= 12; width++ {
		out := make([]transferEdge, width)
		b.variableEncode(row, make([]transferStratum, 0, weightedDirections), out)
		total := uint32(0)
		for i, e := range out {
			id, mass := e.unpack()
			if id > 12 || width == 12 && (id != uint32(i+1) || i < 11 && mass != 1) {
				t.Fatal("lost small face", width, id, mass)
			}
			total += mass
		}
		if total != 1024 {
			t.Fatal("changed probability", width, total)
		}
		slices.Sort(row.ids[:]) // the oversubscribed tail is reordered in place
	}
}
