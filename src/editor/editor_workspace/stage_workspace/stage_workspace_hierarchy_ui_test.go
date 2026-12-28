/******************************************************************************/
/* stage_workspace_hierarchy_ui_test.go                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"runtime"
	"slices"
	"testing"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui/markup"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func newStagePanelWorkspace(t *testing.T) (*StageWorkspace, *propertyEditor) {
	t.Helper()
	db, err := assets.NewFileDatabase("../../editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	host := engine.NewHost("Hierarchy", nil, db)
	*host.TextureCache() = rendering.NewTextureCache(nil, db)
	host.Window = windowing.NewHeadless(1280, 720)
	host.UIUpdater, host.UILateUpdater = engine.NewUpdater(), engine.NewUpdater()
	host.UIThreads().Start()
	host.Threads().Start()
	t.Cleanup(host.UIThreads().Stop)
	t.Cleanup(host.Threads().Stop)
	t.Cleanup(func() { windowing.SetDragData(nil) })
	editor := &propertyEditor{}
	editor.history.Initialize(20)
	w := &StageWorkspace{ed: editor, stageView: &editor_stage_view.StageView{}}
	t.Cleanup(func() { runtime.KeepAlive(w) })
	w.Host = host
	w.UiMan.Init(host)
	man := w.stageView.Manager()
	man.Initialize(host, editor.History(), nil)
	return w, editor
}

func newHierarchyWorkspace(t *testing.T) (*StageWorkspace, *propertyEditor) {
	t.Helper()
	w, editor := newStagePanelWorkspace(t)
	hui := &w.hierarchyUI
	var err error
	w.hierarchyDoc, err = markup.DocumentFromHTMLAssetWithCSS(&w.UiMan,
		"editor/ui/workspace/stage_workspace_hierarchy.go.html",
		":root { --ed-menu-bar-height: 0px; --ed-status-bar-height: 0px; }", nil, hui.setupFuncs(), nil)
	if err != nil {
		t.Fatal(err)
	}
	hui.setup(w)
	hui.open()
	return w, editor
}

func TestHierarchyCombinedFiltersAndCount(t *testing.T) {
	w, _ := newHierarchyWorkspace(t)
	m, h := w.stageView.Manager(), &w.hierarchyUI
	camera := m.AddEntity("Front Lens", matrix.Vec3Zero())
	other := m.AddEntity("Other Lens", matrix.Vec3Zero())
	data := engine_entity_data_camera.NewCameraDataBinding()
	entry := entity_data_binding.ToDataBinding("", &data)
	entry.Gen.RegisterKey = engine_entity_data_camera.BindingKey()
	camera.AddDataBinding(&entry)
	m.SelectEntity(other)
	h.update()
	if got := h.counts.InnerLabel().Text(); got != "1/2" {
		t.Fatal(got)
	}
	input, _ := h.doc.GetElementById("hierarchySearch")
	input.UI.ToInput().SetTextWithoutEvent("Lens component:CAMERA locked:false hidden:false")
	h.hierarchySearch(input)
	a, _ := h.entityRow(camera)
	b, _ := h.entityRow(other)
	if !a.UI.IsActive() || b.UI.IsActive() {
		t.Fatal("expected just the camera")
	}
	m.SetEntityLocked(camera, true)
	h.update()
	if a.UI.IsActive() {
		t.Fatal("locked camera still visible")
	}
	camera.Deactivate()
	input.UI.ToInput().SetTextWithoutEvent("locked:true hidden:true")
	h.hierarchySearch(input)
	if !a.UI.IsActive() || b.UI.IsActive() {
		t.Fatal("missing hidden camera")
	}
	h.setupFuncs()["clearHierarchySearch"](nil)
	if h.isSearching() || !a.UI.IsActive() || !b.UI.IsActive() || input.UI.ToInput().Text() != "" {
		t.Fatal("clear did not restore rows")
	}
}

func TestHierarchyBulkRowsRespectUndoSearchAndSelection(t *testing.T) {
	w, editor := newHierarchyWorkspace(t)
	man, hui := w.stageView.Manager(), &w.hierarchyUI
	editor.history.BeginTransaction()
	parent := man.AddEntity("group", matrix.Vec3Zero())
	var last *editor_stage_manager.StageEntity
	for range hierarchyRowsPerFrame * 3 {
		last = man.AddEntity("child", matrix.Vec3Zero())
		man.SetEntityParent(last, parent)
	}
	editor.history.CommitTransaction()
	if got := w.HierarchyRowCount(); got != hierarchyRowsPerFrame {
		t.Fatalf("created %d rows in one frame", got)
	}
	editor.history.Undo()
	hui.flushRows()
	if w.HierarchyRowCount() != 0 {
		t.Fatal("a cancelled batch left hierarchy rows")
	}
	editor.history.Redo()
	last.SetName("selected")
	man.SelectEntity(last)
	for range 5 {
		hui.flushRows()
	}
	root, _ := hui.entityRow(parent)
	row, ok := hui.entityRow(last)
	if !ok || row.Parent.Value() != root || root.Children[len(root.Children)-1] != row ||
		entryNameLabel(row).Text() != "selected" || !row.UI.IsActive() || w.HierarchyRowCount() != len(man.List()) {
		t.Fatal("deferred selection lost a row, order, updated name, or visibility")
	}
	hui.setHierarchyCollapsed(root, true)
	hui.searchQuery = "selected"
	hui.refreshRowVisibility()
	if !row.UI.IsActive() || root.Children[1].UI.IsActive() {
		t.Fatal("search did not reveal just the matching descendant")
	}
	hui.searchQuery = normalizeHierarchySearch("  " + last.StageData.Description.Id + "  ")
	hui.refreshRowVisibility()
	if hui.searchQuery == "" || !row.UI.IsActive() || root.Children[1].UI.IsActive() {
		t.Fatal("ID search did not reveal just the matching descendant")
	}
	hui.searchQuery = ""
	hui.refreshRowVisibility()
	if row.UI.IsActive() {
		t.Fatal("clearing search lost the collapsed state")
	}
}

func TestHierarchyKeyboardLeftRightNavigation(t *testing.T) {
	w, _ := newHierarchyWorkspace(t)
	man, hui, host := w.stageView.Manager(), &w.hierarchyUI, w.Host
	root := man.AddEntity("root", matrix.Vec3Zero())
	parent := man.AddEntity("parent", matrix.Vec3Zero())
	man.SetEntityParent(parent, root)
	first := man.AddEntity("first", matrix.Vec3Zero())
	man.SetEntityParent(first, parent)
	second := man.AddEntity("second", matrix.Vec3Zero())
	man.SetEntityParent(second, parent)
	leaf := man.AddEntity("leaf", matrix.Vec3Zero())
	rootRow, _ := hui.entityRow(root)
	parentRow, _ := hui.entityRow(parent)
	firstRow, _ := hui.entityRow(first)
	leafRow, _ := hui.entityRow(leaf)
	if rootRow == nil || parentRow == nil || firstRow == nil || leafRow == nil {
		t.Fatal("hierarchy rows were not created")
	}
	press := func(key hid.KeyboardKey) bool {
		host.Window.Keyboard.SetKeyDown(key)
		host.Window.Keyboard.SetKeyUp(key)
		handled := hui.updateKeyboardSelection()
		host.Window.Keyboard.EndUpdate()
		return handled
	}
	expectSelected := func(want *editor_stage_manager.StageEntity) {
		t.Helper()
		if man.LastSelected() != want {
			t.Fatalf("selected %v, want %v", man.LastSelected(), want)
		}
	}

	// Left from a child goes to its parent, then collapses that parent,
	// then goes to the parent's parent.
	man.SelectEntity(first)
	kb := &host.Window.Keyboard
	kb.SetKeyDown(hid.KeyboardKeyLeftShift)
	kb.SetKeyDown(hid.KeyboardKeyLeft)
	kb.SetKeyUp(hid.KeyboardKeyLeft)
	kb.SetKeyUp(hid.KeyboardKeyLeftShift)
	if hui.updateKeyboardSelection() {
		t.Fatal("modified tap navigated the hierarchy")
	}
	kb.EndUpdate()
	expectSelected(first)
	if !press(hid.KeyboardKeyLeft) {
		t.Fatal("left from child was not handled")
	}
	expectSelected(parent)
	if !press(hid.KeyboardKeyLeft) {
		t.Fatal("left on expanded parent was not handled")
	}
	expectSelected(parent)
	if parentRow.Attribute("data-collapsed") != "true" || firstRow.UI.IsActive() {
		t.Fatal("left on expanded parent did not collapse it")
	}
	if !press(hid.KeyboardKeyLeft) {
		t.Fatal("left on collapsed parent was not handled")
	}
	expectSelected(root)

	// Right expands a collapsed row in place, then descends to its first
	// child, and keeps descending through expanded parents.
	if !press(hid.KeyboardKeyLeft) {
		t.Fatal("left on expanded root was not handled")
	}
	if rootRow.Attribute("data-collapsed") != "true" {
		t.Fatal("left on expanded root did not collapse it")
	}
	if !press(hid.KeyboardKeyRight) {
		t.Fatal("right on collapsed root was not handled")
	}
	expectSelected(root)
	if rootRow.Attribute("data-collapsed") == "true" {
		t.Fatal("right on collapsed root did not expand it")
	}
	if !press(hid.KeyboardKeyRight) {
		t.Fatal("right on expanded root was not handled")
	}
	expectSelected(parent)
	// Parent was collapsed earlier, so the first right expands it in
	// place; the next right descends to its first child.
	if !press(hid.KeyboardKeyRight) {
		t.Fatal("right on collapsed parent was not handled")
	}
	expectSelected(parent)
	if parentRow.Attribute("data-collapsed") == "true" {
		t.Fatal("right on collapsed parent did not expand it")
	}
	if !press(hid.KeyboardKeyRight) {
		t.Fatal("right on expanded parent was not handled")
	}
	expectSelected(first)

	// Leaves have no children or, at the stage root, no parent.
	if press(hid.KeyboardKeyRight) {
		t.Fatal("right on a leaf was handled")
	}
	expectSelected(first)
	man.SelectEntity(leaf)
	if press(hid.KeyboardKeyLeft) || press(hid.KeyboardKeyRight) {
		t.Fatal("arrow keys on a top-level leaf were handled")
	}
	expectSelected(leaf)
}

func TestHierarchyRedoKeepsSelectedGroupHeaderVisible(t *testing.T) {
	w, editor := newHierarchyWorkspace(t)
	man, hui, host := w.stageView.Manager(), &w.hierarchyUI, w.Host
	editor.history.BeginTransaction()
	parent := man.AddEntity("Terrain", matrix.Vec3Zero())
	for range hierarchyRowsPerFrame * 2 {
		man.SetEntityParent(man.AddEntity("Section", matrix.Vec3Zero()), parent)
	}
	man.SelectEntity(parent)
	editor.history.CommitTransaction()
	for range 5 {
		host.Update(1.0 / 60)
	}
	editor.history.Undo()
	host.Update(1.0 / 60)
	editor.history.Redo()
	// At the first clean the selected root is expanded. It folds once
	// the next batch of section rows arrives.
	host.UIUpdater.Update(1.0 / 60)
	host.UILateUpdater.Update(1.0 / 60)
	list := hui.entityList.UI.ToPanel()
	row, ok := hui.entityRow(parent)
	if !ok || !man.IsSelected(parent) || row.UI.Layout().PixelSize().Y() <= hui.entityList.UI.Layout().PixelSize().Y() {
		t.Fatalf("expected a selected group taller than the hierarchy, got %v rows", w.HierarchyRowCount())
	}
	for range 5 {
		host.Update(1.0 / 60)
	}
	if row.Attribute("data-collapsed") != "true" || list.ScrollY() > 0.01 {
		t.Fatalf("redo scrolled the group out of view: collapsed=%s scroll=%v max=%v", row.Attribute("data-collapsed"), list.ScrollY(), list.MaxScroll().Y())
	}
}

func TestHierarchyPointerDrag(t *testing.T) {
	w, editor := newHierarchyWorkspace(t)
	man, hui, host := w.stageView.Manager(), &w.hierarchyUI, w.Host
	a := man.AddEntity("A", matrix.Vec3Zero())
	b := man.AddEntity("B", matrix.Vec3Zero())
	c := man.AddEntity("C", matrix.Vec3Zero())
	ra, _ := hui.entityRow(a)
	rb, _ := hui.entityRow(b)
	rc, _ := hui.entityRow(c)
	mouse := &host.Window.Mouse
	frame := func() {
		host.Window.Cursor.Poll()
		host.UIUpdater.Update(1.0 / 60)
		host.UILateUpdater.Update(1.0 / 60)
		host.WorkGroup().Execute(matrix.TransformWorkGroup, host.Threads())
		host.WorkGroup().Execute(matrix.TransformResetWorkGroup, host.Threads())
		mouse.EndUpdate()
	}
	for range 4 {
		frame()
	}
	above := func(first, second *document.Element) bool {
		return entryHeader(first).UI.Entity().Transform.WorldPosition().Y() >
			entryHeader(second).UI.Entity().Transform.WorldPosition().Y()
	}
	drag := func(from, to *document.Element, rowOffset matrix.Float) {
		t.Helper()
		start := entryName(from).UI.Entity().Transform.WorldPosition()
		target := hui.entityList
		if to != nil {
			target = entryHeader(to)
		}
		end := target.UI.Entity().Transform.WorldPosition()
		mouse.SetPosition(float32(640+start.X()), float32(360-start.Y()), 1280, 720)
		frame()
		mouse.SetDown(hid.MouseButtonLeft)
		frame()
		mouse.SetPosition(float32(646+start.X()), float32(360-start.Y()), 1280, 720)
		frame()
		data, ok := windowing.DragData().(HierarchyEntityDragData)
		if !ok || !slices.Contains(data.ids, from.Attribute("id")) {
			t.Fatalf("drag from %s did not start at %v", entryNameLabel(from).Text(), start)
		}
		// Target the center of the top or bottom 20% regardless of row density.
		dy := target.UI.Layout().PixelSize().Y() * rowOffset
		mouse.SetPosition(float32(640+end.X()), float32(360-end.Y()+dy), 1280, 720)
		data.DragUpdate()
		frame()
		mouse.SetUp(hid.MouseButtonLeft)
		frame()
		frame()
		if windowing.HasDragData() || hui.hierarchyDragPreview.UI.IsActive() || hui.dragHover != nil {
			t.Fatal("drop did not finish the drag")
		}
	}
	drag(rc, ra, 0)
	if c.Parent != &a.Entity || rc.Parent.Value() != ra {
		t.Fatal("center drop did not parent C to A")
	}
	drag(rb, ra, -0.4)
	if b.Parent != nil || hui.entityList.Children[1] != rb || !above(rb, ra) || man.Snapshot().Entities[0].Name != "B" {
		t.Fatal("top edge drop did not move B before A")
	}
	drag(rb, rc, 0.4)
	if b.Parent != &a.Entity || ra.Children[2] != rb || a.Children[1] != &b.Entity {
		t.Fatal("bottom edge drop did not move B after C under A")
	}
	drag(rb, rc, -0.4)
	if ra.Children[1] != rb || a.Children[0] != &b.Entity || !above(rb, rc) || man.Snapshot().Entities[0].Children[0].Name != "B" {
		t.Fatal("nested sibling order differs between the hierarchy and stage")
	}
	editor.history.Undo()
	if ra.Children[1] != rc || a.Children[0] != &c.Entity {
		t.Fatal("undo did not restore nested order")
	}
	editor.history.Undo()
	if b.Parent != nil || hui.entityList.Children[1] != rb {
		t.Fatal("undo did not restore the original root position")
	}
	editor.history.Redo()
	frame()
	drag(rc, nil, 0)
	if c.Parent != nil || rc.Parent.Value() != hui.entityList || ra.Children[1] != rb {
		t.Fatal("drop in empty space did not return C to the root")
	}
	editor.history.Undo()
	if ra.Children[1] != rc || a.Children[0] != &c.Entity {
		t.Fatal("undo did not restore C before B")
	}
	man.SelectEntity(b)
	man.SelectEntity(c)
	frame()
	drag(rb, ra, -0.4)
	if !slices.Equal(hui.hierarchyRows(), []*document.Element{rc, rb, ra}) || b.Parent != nil || c.Parent != nil {
		t.Fatal("multi-selection did not move in tree order")
	}
	editor.history.Undo()
	if !slices.Equal(ra.Children[1:], []*document.Element{rc, rb}) || len(a.Children) != 2 {
		t.Fatal("one undo did not restore both children")
	}
	frame()
	drag(ra, rb, 0)
	if a.Parent != nil || b.Parent != &a.Entity || c.Parent != &a.Entity {
		t.Fatal("dropping an unselected parent onto its descendant changed the tree")
	}
}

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
		got := hierarchyReparentTargets(tc.dragged, tc.parent, false)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %d targets %v, want %d %v",
				tc.name, len(got), got, len(tc.want), tc.want)
		}
	}
}

func TestAlignWithViewCameraPose(t *testing.T) {
	w, editor := newHierarchyWorkspace(t)
	man := w.stageView.Manager()
	parent := man.AddEntity("Rig", matrix.Vec3{1, 2, 3})
	parent.Transform.SetRotation(matrix.Vec3{10, 25, -15})
	entity := man.AddEntity("Lens", matrix.Vec3Zero())
	man.SetEntityParent(entity, parent)
	data := engine_entity_data_camera.NewCameraDataBinding()
	entry := entity_data_binding.ToDataBinding("", &data)
	entry.Gen.RegisterKey = engine_entity_data_camera.BindingKey()
	entity.AddDataBinding(&entry)
	view := cameras.ToTurntable(cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3Zero()))
	w.Host.Cameras.Primary.ChangeCamera(view)
	for _, angles := range []matrix.Vec2{{0, 0}, {35, -20}, {-90, 0}, {170, 45}, {0, -90}} {
		view.SetYawPitchZoom(angles.X(), angles.Y(), 6)
		view.SetLookAt(matrix.Vec3{2, 1, -4})
		before := entity.Transform.WorldMatrix()
		if !w.AlignEntityWithView(entity) {
			t.Fatal("camera alignment failed")
		}
		editor.history.Undo()
		if !matrix.Mat4ApproxTo(entity.Transform.WorldMatrix(), before, .0001) {
			t.Fatal("undo did not restore the original pose")
		}
		editor.history.Redo()
		for _, typ := range []engine_entity_data_camera.CameraType{
			engine_entity_data_camera.CameraTypePerspective,
			engine_entity_data_camera.CameraTypeOrthographic,
			engine_entity_data_camera.CameraTypeTurntable,
		} {
			data.Type = typ
			for source, cam := range map[string]cameras.Camera{
				"preview": data.NewPreviewCamera(&entity.Transform, 800, 600),
				"game":    data.NewCamera(&entity.Transform, 800, 600),
			} {
				if !matrix.Mat4ApproxTo(cam.View(), view.View(), .0001) {
					t.Errorf("%s type %d at %v: view %v, want %v", source, typ, angles, cam.View(), view.View())
				}
			}
		}
	}
}

func TestViewAlignedRotationPreservesObjectPositiveZ(t *testing.T) {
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
