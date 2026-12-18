/******************************************************************************/
/* editor_stage_manager_interact.go                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_manager

import (
	"slices"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

type SelectionMode int

const (
	SelectionModeReplace SelectionMode = iota
	SelectionModeAppend
	SelectionModeToggle
)

func (m *StageManager) HasSelection() bool { return len(m.selected) > 0 }

func (m *StageManager) IsSelected(e *StageEntity) bool {
	defer tracing.NewRegion("StageManager.IsSelected").End()
	for i := range m.selected {
		if m.selected[i] == e {
			return true
		}
	}
	return false
}

func (m *StageManager) IsSelectedById(id string) bool {
	defer tracing.NewRegion("StageManager.IsSelected").End()
	for i := range m.selected {
		if m.selected[i].StageData.Description.Id == id {
			return true
		}
	}
	return false
}

func (m *StageManager) ClearSelection() {
	defer tracing.NewRegion("StageManager.ClearSelection").End()
	if len(m.selected) == 0 {
		return
	}
	cpy := slices.Clone(m.selected)
	m.selected = klib.WipeSlice(m.selected)
	if m.history != nil {
		m.history.Add(&selectHistory{
			manager: m,
			from:    cpy,
		})
	}
	for i := range cpy {
		m.clearShaderDataFlag(cpy[i])
		m.OnEntityDeselected.Execute(cpy[i])
	}
}

func (m *StageManager) SelectEntity(e *StageEntity) {
	defer tracing.NewRegion("StageManager.SelectEntity").End()
	if e == nil || e.IsDeleted() || e.IsLocked() || e.IsIsolatedOut() {
		return
	}
	for i := range m.selected {
		if m.selected[i] == e {
			return
		}
	}
	history := &selectHistory{
		manager: m,
		from:    slices.Clone(m.selected),
	}
	m.selected = append(m.selected, e)
	history.to = slices.Clone(m.selected)
	if m.history != nil {
		m.history.Add(history)
	}
	m.setShaderDataFlag(e)
	m.OnEntitySelected.Execute(e)
}

func (m *StageManager) SelectEntityById(id string) {
	m.ClearSelection()
	m.SelectAppendEntityById(id)
}

func (m *StageManager) SelectWithChildrenOrSingleEntityById(id string) {
	if entity, ok := m.EntityById(id); ok {
		m.selectWithChildrenOrSingleEntityById(entity)
	}
}

func (m *StageManager) selectWithChildrenOrSingleEntityById(entity *StageEntity) {
	if entity.HasChildren() {
		for _, child := range entity.Children {
			m.selectWithChildrenOrSingleEntityById(EntityToStageEntity(child))
			m.SelectEntity(entity)
		}
	} else {
		m.SelectEntity(entity)
	}
}

func (m *StageManager) SelectAppendEntityById(id string) {
	if e, ok := m.EntityById(id); ok {
		m.SelectEntity(e)
	}
}

func (m *StageManager) SelectToggleEntityById(id string) {
	if e, ok := m.EntityById(id); ok {
		if m.IsSelected(e) {
			m.DeselectEntity(e)
		} else {
			m.SelectEntity(e)
		}
	}
}

func (m *StageManager) DeselectEntity(e *StageEntity) {
	defer tracing.NewRegion("StageManager.DeselectEntity").End()
	for i := range m.selected {
		if m.selected[i] == e {
			history := &selectHistory{
				manager: m,
				from:    slices.Clone(m.selected),
			}
			m.selected = slices.Delete(m.selected, i, i+1)
			history.to = slices.Clone(m.selected)
			m.clearShaderDataFlag(e)
			m.OnEntityDeselected.Execute(e)
			return
		}
	}
}

func (m *StageManager) TryHitEntity(ray geometry.Ray) (*StageEntity, matrix.Vec3, bool) {
	if target, pt, ok := m.worldBVH.RayIntersect(ray, 1000); ok {
		if target.(*StageEntity).IsIsolatedOut() {
			return nil, matrix.Vec3{}, false
		}
		return target.(*StageEntity), pt, ok
	}
	return nil, matrix.Vec3{}, false
}

func (m *StageManager) TrySelect(ray geometry.Ray) (*StageEntity, bool) {
	defer tracing.NewRegion("StageManager.TrySelect").End()
	m.ClearSelection()
	return m.TryAppendSelect(ray)
}

func (m *StageManager) TryBoxSelect(screenBox matrix.Vec4) {
	m.TryBoxSelectWithMode(screenBox, SelectionModeReplace)
}

func (m *StageManager) TryBoxSelectWithMode(screenBox matrix.Vec4, mode SelectionMode) {
	defer tracing.NewRegion("StageManager.TryBoxSelect").End()
	cam := m.host.PrimaryCamera()
	f := cam.Frustum()
	v, p := cam.View(), cam.Projection()
	viewport := cam.Viewport()
	entities := make([]*StageEntity, 0)
	for _, e := range m.entities {
		if e.StageData.Bvh == nil || e.isDeleted || e.IsLocked() || e.IsIsolatedOut() {
			continue
		}
		b := e.StageData.Bvh.Bounds()
		if !b.IntersectsFrustum(f) {
			continue
		}
		ss, ok := matrix.Mat4ToScreenSpace(e.Transform.Position(), v, p, viewport)
		if !ok {
			continue
		}
		if screenBox.AreaContains(ss.X(), ss.Y()) {
			entities = append(entities, e)
		}
	}
	m.SelectEntities(entities, mode)
}

func (m *StageManager) SelectEntities(entities []*StageEntity, mode SelectionMode) {
	defer tracing.NewRegion("StageManager.SelectEntities").End()
	filtered := make([]*StageEntity, 0, len(entities))
	for i := range entities {
		e := entities[i]
		if e == nil || e.IsDeleted() || e.IsLocked() || e.IsIsolatedOut() || slices.Contains(filtered, e) {
			continue
		}
		filtered = append(filtered, e)
	}
	if len(filtered) == 0 && mode != SelectionModeReplace {
		return
	}
	if m.history != nil {
		m.history.BeginTransaction()
		defer m.history.CommitTransaction()
	}
	switch mode {
	case SelectionModeAppend:
		for i := range filtered {
			m.SelectEntity(filtered[i])
		}
	case SelectionModeToggle:
		for i := range filtered {
			if m.IsSelected(filtered[i]) {
				m.DeselectEntity(filtered[i])
			} else {
				m.SelectEntity(filtered[i])
			}
		}
	default:
		m.ClearSelection()
		for i := range filtered {
			m.SelectEntity(filtered[i])
		}
	}
}

func (m *StageManager) TryAppendSelect(ray geometry.Ray) (*StageEntity, bool) {
	defer tracing.NewRegion("StageManager.TryAppendSelect").End()
	if e, _, ok := m.TryHitEntity(ray); ok && !e.IsLocked() {
		m.SelectEntity(e)
		return e, true
	}
	return nil, false
}

func (m *StageManager) TryToggleSelect(ray geometry.Ray) (*StageEntity, bool) {
	defer tracing.NewRegion("StageManager.TryToggleSelect").End()
	if e, _, ok := m.TryHitEntity(ray); ok && !e.IsLocked() {
		if m.IsSelected(e) {
			m.DeselectEntity(e)
		} else {
			m.SelectEntity(e)
		}
		return e, true
	}
	return nil, false
}

func (m *StageManager) SelectionCenter() matrix.Vec3 {
	defer tracing.NewRegion("StageManager.SelectionCenter").End()
	center := matrix.Vec3Zero()
	for _, e := range m.selected {
		b := e.StageData.Bvh.Bounds()
		center.AddAssign(b.Center)
	}
	return center
}

func (m *StageManager) SelectionPivotCenter() matrix.Vec3 {
	defer tracing.NewRegion("StageManager.SelectionPivotCenter").End()
	center := matrix.Vec3Zero()
	for _, e := range m.selected {
		center.AddAssign(e.Transform.WorldPosition())
	}
	return center
}

func (m *StageManager) SelectionBounds() geometry.AABB { return m.bounds(m.selected) }
func (m *StageManager) StageBounds() geometry.AABB     { return m.bounds(m.entities) }
func (m *StageManager) bounds(entities []*StageEntity) geometry.AABB {
	defer tracing.NewRegion("StageManager.SelectionBounds").End()
	var bounds geometry.AABB
	hasBounds := false
	for _, e := range entities {
		if e == nil || e.IsDeleted() {
			continue
		}
		var b geometry.AABB
		if e.StageData.Bvh != nil {
			e.StageData.Bvh.Refit()
			b = e.StageData.Bvh.Bounds()
		} else {
			b = geometry.AABBFromTransform(&e.Transform)
		}
		if !hasBounds {
			bounds = b
			hasBounds = true
		} else {
			bounds = geometry.AABBUnion(bounds, b)
		}
	}
	if !hasBounds {
		return geometry.NullAABB
	}
	return bounds
}

// outlineGroupRoot finds the highest selected entity in the parent chain, so
// that a selected hierarchy is outlined as one object rather than outlining
// each of its parts against each other
func (m *StageManager) outlineGroupRoot(e *StageEntity) *StageEntity {
	root := e
	for p := EntityToStageEntity(e.Parent); p != nil; p = EntityToStageEntity(p.Parent) {
		if m.IsSelected(p) {
			root = p
		}
	}
	return root
}

// RefreshSelectionOutline restores the outline on a replacement mesh or
// material without changing selection or recording a selection history entry.
func (m *StageManager) RefreshSelectionOutline(e *StageEntity) {
	root := m.outlineGroupRoot(e)
	if m.IsSelected(root) {
		m.setOutlineGroup(e, m.AssignPickID(root))
	}
}

func (m *StageManager) setOutlineGroup(e *StageEntity, group uint32) {
	if surface, ok := e.StageData.ShaderData.(*rendering.PropertyDrawInstance); ok {
		flags := uint32(0)
		if group != 0 {
			flags = shader_data_registry.ShaderDataStandardFlagEnable | shader_data_registry.ShaderDataStandardFlagOutline |
				(group << shader_data_registry.ShaderDataStandardOutlineGroupShift & shader_data_registry.ShaderDataStandardOutlineGroupMask)
		}
		if mat, data := surface.SetSelectionOutline(flags); mat != nil {
			m.host.Drawings.AddDrawing(rendering.Drawing{
				Material: mat, Mesh: e.StageData.Mesh, ShaderData: data, Transform: &e.Transform,
				ViewCuller: &m.host.Cameras.Primary, Layer: rendering.RenderLayerEditor,
			})
		}
		return
	}
	if group == 0 {
		shader_data_registry.StandardShaderDataFlagsClear(e.StageData.ShaderData,
			shader_data_registry.ShaderDataStandardFlagOutline|shader_data_registry.ShaderDataStandardOutlineGroupMask)
		return
	}
	shader_data_registry.StandardShaderDataFlagsSet(
		e.StageData.ShaderData, shader_data_registry.ShaderDataStandardFlagOutline)
	shader_data_registry.StandardShaderDataOutlineGroupSet(e.StageData.ShaderData, group)
}

func (m *StageManager) setShaderDataFlag(root *StageEntity) {
	for _, icon := range m.markers.byEntity[root] {
		icon.SetSelected(true)
	}
	group := m.AssignPickID(m.outlineGroupRoot(root))
	var procChildren func(e *StageEntity)
	procChildren = func(e *StageEntity) {
		m.setOutlineGroup(e, group)
		for i := range e.Children {
			procChildren(EntityToStageEntity(e.Children[i]))
		}
	}
	procChildren(root)
}

func (m *StageManager) clearShaderDataFlag(root *StageEntity) {
	for _, icon := range m.markers.byEntity[root] {
		icon.SetSelected(false)
	}
	var procChildren func(e *StageEntity)
	procChildren = func(e *StageEntity) {
		if !m.IsSelected(e) {
			m.setOutlineGroup(e, 0)
		}
		for i := range e.Children {
			procChildren(EntityToStageEntity(e.Children[i]))
		}
	}
	procChildren(root)
}
