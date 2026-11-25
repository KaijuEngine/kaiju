/******************************************************************************/
/* stage_workspace_hierarchy_ui_test.go                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"slices"
	"testing"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/matrix"
)

func TestHierarchyNameMatchesIgnoresCaseAndPadding(t *testing.T) {
	cases := []struct {
		name   string
		search string
		want   bool
	}{
		{"Weapon Mount", "", true},
		{"Weapon Mount", "   ", true},
		{"Weapon Mount", "mount", true},
		{"Weapon Mount", "  WEAPON ", true},
		{"Weapon Mount", "pon mo", true},
		{"Weapon Mount", "camera", false},
	}
	for _, tc := range cases {
		got := hierarchyNameMatches(tc.name, normalizeHierarchySearch(tc.search))
		if got != tc.want {
			t.Errorf("hierarchyNameMatches(%q, %q) = %v, want %v",
				tc.name, tc.search, got, tc.want)
		}
	}
}

func newHierarchyTestEntity(parent *editor_stage_manager.StageEntity) *editor_stage_manager.StageEntity {
	e := &editor_stage_manager.StageEntity{}
	e.Init(nil)
	if parent != nil {
		e.SetParent(&parent.Entity)
	}
	return e
}

func TestHierarchyCanParentRejectsSelfAndDescendants(t *testing.T) {
	root := newHierarchyTestEntity(nil)
	child := newHierarchyTestEntity(root)
	grandchild := newHierarchyTestEntity(child)
	other := newHierarchyTestEntity(nil)
	cases := []struct {
		name          string
		child, parent *editor_stage_manager.StageEntity
		want          bool
	}{
		{"onto itself", root, root, false},
		{"onto its child", root, child, false},
		{"onto its grandchild", root, grandchild, false},
		{"onto an unrelated entity", root, other, true},
		{"onto its own ancestor", grandchild, root, true},
		{"child onto a different root", child, other, true},
		{"to the stage root", grandchild, nil, true},
		{"missing entity", nil, root, false},
	}
	for _, tc := range cases {
		if got := hierarchyCanParent(tc.child, tc.parent); got != tc.want {
			t.Errorf("%s: hierarchyCanParent = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestHierarchyReparentTargetsKeepsDraggedSubtreesTogether(t *testing.T) {
	root := newHierarchyTestEntity(nil)
	parent := newHierarchyTestEntity(root)
	child := newHierarchyTestEntity(parent)
	grandchild := newHierarchyTestEntity(child)
	sibling := newHierarchyTestEntity(parent)
	target := newHierarchyTestEntity(nil)
	cases := []struct {
		name    string
		dragged []*editor_stage_manager.StageEntity
		parent  *editor_stage_manager.StageEntity
		want    []*editor_stage_manager.StageEntity
	}{
		{
			name:    "parent and descendants only move the parent",
			dragged: []*editor_stage_manager.StageEntity{grandchild, parent, child},
			parent:  target,
			want:    []*editor_stage_manager.StageEntity{parent},
		},
		{
			name:    "unrelated entities all move",
			dragged: []*editor_stage_manager.StageEntity{child, sibling},
			parent:  target,
			want:    []*editor_stage_manager.StageEntity{child, sibling},
		},
		{
			name:    "invalid ancestor doesn't hold back its child",
			dragged: []*editor_stage_manager.StageEntity{parent, child},
			parent:  sibling,
			want:    []*editor_stage_manager.StageEntity{child},
		},
		{
			name:    "entities already under the parent stay put",
			dragged: []*editor_stage_manager.StageEntity{child, sibling},
			parent:  parent,
			want:    []*editor_stage_manager.StageEntity{},
		},
		{
			name:    "child of a no-op parent stays in its subtree",
			dragged: []*editor_stage_manager.StageEntity{child, grandchild},
			parent:  parent,
			want:    []*editor_stage_manager.StageEntity{},
		},
		{
			name:    "root entities dropped on the root stay put",
			dragged: []*editor_stage_manager.StageEntity{root, target},
			parent:  nil,
			want:    []*editor_stage_manager.StageEntity{},
		},
		{
			name:    "nested entity dropped on the root moves out",
			dragged: []*editor_stage_manager.StageEntity{target, child},
			parent:  nil,
			want:    []*editor_stage_manager.StageEntity{child},
		},
	}
	for _, tc := range cases {
		got := hierarchyReparentTargets(tc.dragged, tc.parent)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %d targets %v, want %d %v",
				tc.name, len(got), got, len(tc.want), tc.want)
		}
	}
}

func TestViewAlignedRotationMatchesCameraAxes(t *testing.T) {
	view := matrix.Mat4Identity()
	view.Rotate(matrix.NewVec3(20, 35, 10))
	up := view.Up().Normal()
	forward := view.Forward().Negative().Normal()

	var transform matrix.Transform
	transform.SetupRawTransform()
	transform.SetRotation(viewAlignedRotation(up, forward))

	const tolerance = matrix.Float(0.0001)
	if !matrix.Vec3ApproxTo(transform.Up(), up, tolerance) {
		t.Fatalf("expected up axis %v, got %v", up, transform.Up())
	}
	if !matrix.Vec3ApproxTo(transform.Forward(), forward, tolerance) {
		t.Fatalf("expected forward axis %v, got %v", forward, transform.Forward())
	}
	rightHandedForward := matrix.Vec3Cross(transform.Right(), transform.Up()).Normal()
	if !matrix.Vec3ApproxTo(rightHandedForward, transform.Forward(), tolerance) {
		t.Fatalf("expected right-handed transform basis, got %v from right/up and %v forward", rightHandedForward, transform.Forward())
	}
}
