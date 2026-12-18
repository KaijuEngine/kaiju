package authoring

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestPlanSliceReimport(t *testing.T) {
	a := SliceIdentity{SourceID: "art", Key: "layer-7", Rect: matrix.Vec4i{1, 1, 20, 50}}
	b := SliceIdentity{SourceID: "art", Rect: matrix.Vec4i{0, 0, 10, 10}}
	previous := []SliceMatch{{"A", a}, {"B", b}, {"C", SliceIdentity{SourceID: "art", Key: "retired"}}}
	moved := a
	moved.Rect[0]++
	// A different texture at exactly the same rectangle is a new region.
	other := b
	other.SourceID = "another"
	incoming := []SliceIdentity{other, b, moved}
	plan, err := PlanSliceReimport(previous, incoming)
	if err != nil || !slices.Equal(plan.IDs, []string{"", "B", "A"}) ||
		!slices.Equal(plan.Removed, []string{"C"}) || len(plan.Conflicts) != 0 {
		t.Fatalf("unexpected plan %+v, %v", plan, err)
	}
	if previous[0].Source != a || incoming[2] != moved {
		t.Fatal("planning modified the input")
	}
}

func TestPlanSliceReimportConflicts(t *testing.T) {
	a := SliceIdentity{SourceID: "image", Key: "1"}
	b := SliceIdentity{SourceID: "image", Key: "2"}
	old := []SliceMatch{{"A", a}, {"B", b}, {"C", a}}
	plan, err := PlanSliceReimport(old, []SliceIdentity{b, a, b})
	if err != nil || !slices.Equal(plan.IDs, []string{"", "", ""}) || len(plan.Removed) != 0 || len(plan.Conflicts) != 2 {
		t.Fatalf("unexpected plan %+v, %v", plan, err)
	}
	if !slices.Equal(plan.Conflicts[0].Previous, []string{"A", "C"}) || !slices.Equal(plan.Conflicts[0].Incoming, []int{1}) ||
		!slices.Equal(plan.Conflicts[1].Previous, []string{"B"}) || !slices.Equal(plan.Conflicts[1].Incoming, []int{0, 2}) {
		t.Fatalf("incorrect ambiguity report %+v", plan.Conflicts)
	}
	old[0].ID = "B"
	if _, err := PlanSliceReimport(old, nil); err == nil {
		t.Error("accepted duplicate ID")
	}
	if _, err := PlanSliceReimport(nil, []SliceIdentity{{SourceID: "image"}}); err == nil {
		t.Error("accepted missing identity evidence")
	}
}
