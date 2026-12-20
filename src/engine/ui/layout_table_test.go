package ui

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestFixedTableFirstRowSizesEachColumn(t *testing.T) {
	table := testLayoutUI(303, 100).ToPanel()
	table.SetCSSDisplay(CSSDisplayTable)
	table.SetTableFixed(true)
	table.SetTableSpacing(2, 2)
	group := testLayoutUI(1, 1).ToPanel()
	group.SetCSSDisplay(CSSDisplayTableRowGroup)
	table.AddChild(group.Base())
	var rows [2]*Panel
	var cells [2][3]*Panel
	for i := range rows {
		row := testLayoutUI(1, 1).ToPanel()
		rows[i] = row
		group.AddChild(row.Base())
		row.SetCSSDisplay(CSSDisplayTableRow)
		for j := range cells[i] {
			cell := testLayoutUI(1, 20).ToPanel()
			cells[i][j] = cell
			row.AddChild(cell.Base())
			cell.SetCSSDisplay(CSSDisplayTableCell)
			cell.FitContentWidth()
		}
	}
	// Percentage resolution can supply fractions finer than a CSS layout
	// unit. Each specified track is truncated before the auto track is sized.
	for cell, width := range map[*Panel]float32{cells[0][0]: 100.008, cells[0][2]: 50.008, cells[1][1]: 400} {
		cell.DontFitContentWidth()
		cell.SetCSSWidth(width)
	}
	for _, tableWidth := range []float32{303, 245} {
		table.SetCSSWidth(tableWidth)
		table.panelPostLayoutUpdate()
		// The later row's larger declared width cannot override the first
		// row's tracks, even when its CSS is reapplied after table layout.
		cells[1][1].SetCSSWidth(400)
		wantWidths := [3]float32{100, tableWidth - 158, 50}
		for _, rowCells := range cells {
			x := float32(0)
			for j, cell := range rowCells {
				if got := cell.layout.PixelSize().X(); !matrix.Approx(got, matrix.Float(wantWidths[j])) {
					t.Fatalf("table %g, column %d width %g, want %g", tableWidth, j, got, wantWidths[j])
				}
				if got := cell.layout.CalcOffset().X(); !matrix.Approx(got, matrix.Float(x)) {
					t.Fatalf("table %g, column %d x %g, want %g", tableWidth, j, got, x)
				}
				x += wantWidths[j] + 2
			}
		}
		if got := group.layout.CalcOffset(); !matrix.Vec2Approx(got, matrix.Vec2{2, 2}) {
			t.Fatalf("row group starts at %v", got)
		}
		if got := group.layout.PixelSize(); !matrix.Vec2Approx(got, matrix.NewVec2(tableWidth-4, 42)) {
			t.Fatalf("row group size %v includes outer border spacing", got)
		}
	}
}
