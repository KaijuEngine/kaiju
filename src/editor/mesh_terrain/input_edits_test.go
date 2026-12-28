package mesh_terrain

import (
	"reflect"
	"testing"

	"kaijuengine.com/matrix"
)

func TestEditOperationInputsIsolated(t *testing.T) {
	m, err := Grid(2, 2, 1, 1)
	requireEdit(t, err)
	m.Weights = map[string][]matrix.Float{"paint": {1, .5, 0, 1}}
	op := Operation{Source: &m, Raster: &Raster{Width: 2, Height: 1, Values: []matrix.Float{.5, 1}}}
	original := m.Clone()
	zero := matrix.Float(0)
	vertex := InputEdit{Kind: "vertex", Index: 1, Channel: "paint", Value: &zero, Position: &matrix.Vec3{1, 1, 1}}
	sample := InputEdit{Kind: "sample", Index: 2, Value: &zero}
	for _, invalid := range []InputEdit{
		{Kind: "vertex", Index: 1},
		{Kind: "vertex", Index: 1, Position: &matrix.Vec3{}, Section: new(int)},
		{Kind: "removeVertex", Index: 1},
		{Kind: "face", Index: 1, Corners: &[3]int{1, 2, 2}},
		{Kind: "face", Index: 1, Section: new(-1)},
		{Kind: "sample", Index: 0, Value: &zero},
		{Kind: "sample", Index: 3, Value: &zero},
		{Kind: "sample", Index: 1},
		{Kind: "removeChannel", Channel: "absent"},
	} {
		got, err := EditOperationInputs(op, []InputEdit{vertex, sample, invalid})
		if err == nil || got.Source != op.Source || got.Raster != op.Raster || !reflect.DeepEqual(m, original) || op.Raster.Values[1] != 1 {
			t.Fatalf("failed to roll back %+v", invalid)
		}
	}
	mesh, err := EditOperationInputs(op, []InputEdit{vertex})
	requireEdit(t, err)
	raster, err := EditOperationInputs(op, []InputEdit{sample})
	requireEdit(t, err)
	if mesh.Raster != op.Raster || raster.Source != op.Source || mesh.Source.Weights["paint"][0] != 0 || raster.Raster.Values[1] != 0 ||
		!reflect.DeepEqual(m, original) || op.Raster.Values[1] != 1 {
		t.Fatal("editing one input changed another snapshot")
	}
}
