/******************************************************************************/
/* editor_stage_manager.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_manager

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"uuid"
	"weak"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// StageManager represents the current stage in the editor. It contains all of
// the entities on the stage.
type StageManager struct {
	CameraViewport        [2]int
	OnEntitySpawn         events.EventWithArg[*StageEntity]
	OnEntityDestroy       events.EventWithArg[*StageEntity]
	OnEntitySelected      events.EventWithArg[*StageEntity]
	OnEntityDeselected    events.EventWithArg[*StageEntity]
	OnEntityChangedParent events.EventWithArg[*StageEntity]
	OnEntityLockChanged   events.EventWithArg[*StageEntity]
	OnBindingsReplaced    events.EventWithArg[BindingReplacement]
	OnTransformsChanged   events.Event // Discrete edits, including undo and redo.
	stageId               string
	stageName             string
	savedContent          [sha256.Size]byte
	host                  *engine.Host
	editorUI              EditorUserInterface
	history               *memento.History
	entities              []*StageEntity
	selected              []*StageEntity
	nextPickID            uint32
	pickIDToEntity        map[uint32]*StageEntity
	worldBVH              *geometry.BVH
	bulkLoading           bool
	// Published before a mesh or its spatial proxy is assigned. Keep
	// these queryable during placement without scanning indexed objects.
	unindexed    map[*StageEntity]struct{}
	markers      stageMarkers
	spritePicks  map[*StageEntity]spritePick
	bindingLoad  *BindingLoad
	stageLoadErr error
	probeView    *rendering.RenderView
	probeSpacing matrix.Float
}

// StageEntityEditorData is the structure holding all the uniquely identifiable
// and linking data about the entity on this stage. That will include things
// like content linkage, data bindings, etc.
type StageEntityEditorData struct {
	Bvh                   *geometry.BVH
	WorldBvh              *geometry.BVH
	Mesh                  *rendering.Mesh
	SnapVertices          []matrix.Vec3
	ShaderData            rendering.DrawInstance
	PickingShaderData     rendering.DrawInstance
	Description           stages.EntityDescription
	PendingMaterialChange bool
}

func (m *StageManager) Initialize(host *engine.Host, history *memento.History, editorUI EditorUserInterface) {
	m.host = host
	m.history = history
	m.editorUI = editorUI
	m.OnTransformsChanged.Add(m.refreshProbeReceivers)
	m.SetMarkerDisplay(rendering.DefaultViewportDisplay())
}

func (m *StageManager) NewStage() {
	defer tracing.NewRegion("StageManager.NewStage").End()
	if m.stageImportLocked() {
		return
	}
	m.Clear()
	m.stageLoadErr = nil
	m.history.Clear()
	m.stageId = ""
	m.savedContent = [sha256.Size]byte{}
}

func (m *StageManager) StageName() string {
	if m.IsNew() {
		return ""
	}
	return m.stageName
}

func (m *StageManager) IsNew() bool     { return m.stageId == "" }
func (m *StageManager) StageId() string { return m.stageId }

// VisitContentIDs visits the live values SaveStage uses. Data bindings are
// rebuilt from the bound instances during save, not from the description.
func (m *StageManager) VisitContentIDs(visit func(string) string) {
	apply := func(id *string) {
		if next := visit(*id); next != *id {
			*id = next
		}
	}
	apply(&m.stageId)
	for _, entity := range m.entities {
		desc := &entity.StageData.Description
		apply(&desc.Mesh)
		apply(&desc.TemplateId)
		apply(&desc.Material)
		for i := range desc.Textures {
			apply(&desc.Textures[i])
		}
		for _, binding := range entity.dataBindings {
			for _, field := range binding.Fields {
				if field.IsContentId() {
					id := binding.FieldString(field.Idx)
					if next := visit(id); next != id {
						binding.SetFieldByName(field.Name, next)
					}
				}
			}
		}
	}
}

func (m *StageManager) Entities() []*StageEntity {
	return slices.Clone(m.entities)
}

func (m *StageManager) SetStageId(name string, cache *content_database.Cache) error {
	defer tracing.NewRegion("StageManager.SetStageId").End()
	if err := m.CheckStageReady(); err != nil {
		return err
	}
	newId := uuid.NewV4().String()
	if _, err := cache.Read(newId); err == nil {
		return StageAlreadyExistsError{newId}
	}
	m.stageId = newId
	m.stageName = name
	return nil
}

// List will return all of the internally held entities for the stage
func (m *StageManager) List() []*StageEntity {
	out := make([]*StageEntity, 0, len(m.entities))
	for _, e := range m.entities {
		if e.isDeleted {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (m *StageManager) Selection() []*StageEntity { return m.selected }

func (m *StageManager) SetEntityLocked(e *StageEntity, locked bool) {
	defer tracing.NewRegion("StageManager.SetEntityLocked").End()
	if e == nil || e.IsDeleted() || e.IsLocked() == locked {
		return
	}
	if locked && m.IsSelected(e) {
		m.DeselectEntity(e)
	}
	e.SetLocked(locked)
	for _, icon := range m.markers.byEntity[e] {
		icon.SetPickID(markerPickID(e))
	}
	m.OnEntityLockChanged.Execute(e)
}

// AddEntity will generate a new entity for the stage with a new random Id. It
// will internally just call [StageManager.AddEntityWithId].
func (m *StageManager) AddEntity(name string, point matrix.Vec3) *StageEntity {
	defer tracing.NewRegion("StageManager.AddEntity").End()
	e := m.AddEntityWithId(uuid.NewV4().String(), name, point)
	return e
}

func (m *StageManager) AttachEntityData(e *StageEntity, g codegen.GeneratedType) *entity_data_binding.EntityDataEntry {
	defer tracing.NewRegion("StageManager.AttachEntityData").End()
	de := &entity_data_binding.EntityDataEntry{}
	e.AddDataBinding(de.ReadEntityDataBindingType(g))
	return de
}

// AddEntityWithId will create an entity for the stage with a specified Id
// rather than generating one. This entity will have a #StageEntityData
// automatically added to it as named data named "stage".
func (m *StageManager) AddEntityWithId(id, name string, point matrix.Vec3) *StageEntity {
	defer tracing.NewRegion("StageManager.AddEntityWithId").End()
	e := m.newStageEntity(id, name, point)
	m.publishEntity(e)
	return e
}

// A detached entity has no host ID, picking entry, BVH membership or undo
// record. It is safe to discard before it reaches publishEntity.
func (m *StageManager) newStageEntity(id, name string, point matrix.Vec3) *StageEntity {
	e := &StageEntity{}
	e.Init(m.host.WorkGroup())
	e.SetChildrenOrdered()
	e.SetName(name)
	e.StageData.Description.Id = id
	e.Transform.SetPosition(point)
	e.AddNamedData("stage", e.StageData)
	wm := weak.Make(m)
	we := weak.Make(e)
	e.OnActivate.Add(func() {
		if e.StageData.ShaderData != nil {
			e.StageData.ShaderData.Activate()
		}
		if e.StageData.PickingShaderData != nil {
			e.StageData.PickingShaderData.Activate()
		}
	})
	e.OnDeactivate.Add(func() {
		if e.StageData.ShaderData != nil {
			e.StageData.ShaderData.Deactivate()
		}
		if e.StageData.PickingShaderData != nil {
			e.StageData.PickingShaderData.Deactivate()
		}
	})
	e.OnDestroy.Add(func() {
		sm := wm.Value()
		if sm == nil {
			return
		}
		if e.StageData.ShaderData != nil {
			e.StageData.ShaderData.Destroy()
		}
		if e.StageData.PickingShaderData != nil {
			e.StageData.PickingShaderData.Destroy()
		}
		se := we.Value()
		sm.RemoveEntityBVH(se)
		delete(sm.unindexed, se)
		sm.unregisterPickID(se)
		for i := range sm.entities {
			if sm.entities[i] == se {
				sm.entities = slices.Delete(sm.entities, i, i+1)
				return
			}
		}
	})
	return e
}

func (m *StageManager) publishEntity(e *StageEntity) {
	m.host.SetEntityId(&e.Entity, engine.EntityId(e.StageData.Description.Id))
	m.entities = append(m.entities, e)
	if m.unindexed == nil {
		m.unindexed = make(map[*StageEntity]struct{})
	}
	m.unindexed[e] = struct{}{}
	m.AssignPickID(e)
	m.history.Add(&objectSpawnHistory{
		m: m,
		e: e,
	})
	m.OnEntitySpawn.Execute(e)
}

func (m *StageManager) DestroySelected() error {
	defer tracing.NewRegion("StageManager.DestroySelected").End()
	if len(m.selected) == 0 {
		return nil
	}
	sel := []*StageEntity{}
	for _, e := range m.selected {
		sel = klib.AppendUnique(sel, explodeEntityHierarchy(e)...)
	}
	h := &objectDeleteHistory{
		m:        m,
		entities: sel,
	}
	if err := h.planSilhouettes(); err != nil {
		return err
	}
	m.history.BeginTransaction()
	defer m.history.CommitTransaction()
	m.ClearSelection()
	m.history.Add(h)
	// Being lazy (smart?), just calling Redo here to do the action
	h.Redo()
	return nil
}

func (m *StageManager) DuplicateSelected(proj *project.Project) {
	defer tracing.NewRegion("StageManager.DuplicateSelected").End()
	if m.CheckStageReady() != nil {
		return
	}
	entries := m.selectionEntries()
	m.history.BeginNamedTransaction("Duplicate")
	defer m.history.CommitTransaction()
	m.ClearSelection()
	for _, dup := range m.importSelection(entries, proj) {
		m.SelectEntity(dup)
	}
}

func (m *StageManager) DuplicateSelectionInPlace(proj *project.Project) []*StageEntity {
	defer tracing.NewRegion("StageManager.DuplicateSelectionInPlace").End()
	if proj == nil || m.CheckStageReady() != nil {
		return nil
	}
	return m.importSelection(m.selectionEntries(), proj)
}

func (m *StageManager) LastSelected() *StageEntity {
	return m.selected[len(m.selected)-1]
}

func (m *StageManager) HierarchyRespectiveSelection() []*StageEntity {
	defer tracing.NewRegion("StageManager.HierarchyRespectiveSelection").End()
	sel := slices.Clone(m.Selection())
	for i := 0; i < len(sel); i++ {
		for j := i + 1; j < len(sel); j++ {
			if sel[j].HasParent(&sel[i].Entity) {
				sel = klib.RemoveUnordered(sel, j)
				j--
				continue
			}
			if sel[i].HasParent(&sel[j].Entity) {
				sel = klib.RemoveUnordered(sel, i)
				i--
				break
			}
		}
	}
	return sel
}

func (m *StageManager) EntityById(id string) (*StageEntity, bool) {
	defer tracing.NewRegion("StageManager.EntityById").End()
	if id == "" {
		return nil, false
	}
	for i := range m.entities {
		if m.entities[i].StageData.Description.Id == id {
			return m.entities[i], true
		}
	}
	return nil, false
}

func (m *StageManager) SetEntityParent(child, parent *StageEntity) {
	defer tracing.NewRegion("StageManager.SetEntityParent").End()
	if child != nil && EntityToStageEntity(child.Parent) != parent {
		m.PlaceEntityBefore(child, parent, nil)
	}
}

// NextSibling follows the same order as the saved stage, including at the root.
func (m *StageManager) NextSibling(child *StageEntity) *StageEntity {
	if child == nil {
		return nil
	}
	// Scan backwards so newly imported entities at the end cost one visit.
	var next *StageEntity
	for _, e := range slices.Backward(m.entities) {
		if e == child {
			return next
		}
		if e.Parent == child.Parent && !e.isDeleted {
			next = e
		}
	}
	return nil
}

// PlaceEntityBefore moves a subtree to a sibling slot. A nil parent means
// the stage root and a nil sibling means the end of that parent's children.
func (m *StageManager) PlaceEntityBefore(child, parent, before *StageEntity) {
	if child == nil || child == before || child == parent ||
		(parent != nil && parent.HasParent(&child.Entity)) ||
		(before != nil && EntityToStageEntity(before.Parent) != parent) {
		return
	}
	lastParent := EntityToStageEntity(child.Parent)
	lastBefore := m.NextSibling(child)
	if lastParent == parent && lastBefore == before {
		return
	}
	if parent != nil {
		child.SetParent(&parent.Entity)
		var sibling *engine.Entity
		if before != nil {
			sibling = &before.Entity
		}
		moveBefore(parent.Children, &child.Entity, sibling)
	} else {
		child.SetParent(nil)
	}
	moveBefore(m.entities, child, before)
	m.RefitBVH(child)
	m.OnEntityChangedParent.Execute(child)
	m.history.Add(&changeParentHistory{
		m:          m,
		e:          child,
		prevParent: lastParent,
		nextParent: parent,
		prevBefore: lastBefore,
		nextBefore: before,
	})
}

func moveBefore[T any](items []*T, child, before *T) {
	if before == nil && len(items) > 0 && items[len(items)-1] == child {
		return
	}
	from, to := slices.Index(items, child), len(items)
	if before != nil {
		to = slices.Index(items, before)
	}
	if from < 0 || to < 0 {
		return
	}
	if from < to {
		to--
	}
	klib.SliceMove(items, from, to)
}

// Clear will destroy all entities that are managed by this stage manager.
func (m *StageManager) Clear() {
	defer tracing.NewRegion("StageManager.Clear").End()
	if m.stageImportLocked() {
		return
	}
	for i := len(m.entities) - 1; i >= 0; i-- {
		m.OnEntityDestroy.Execute(m.entities[i])
		m.host.DestroyEntity(&m.entities[i].Entity)
		// Deleted entities are not in the host and need to be cleaned up manually
		if m.entities[i].isDeleted {
			m.entities[i].ForceCleanup()
		}
	}
	// Even though we will remove the entity from the m.entities slice when the
	// destroy event is called on it, we need to manually wipe the slice. This
	// function is used right before a map load, so having a dirty entity list
	// at that point is not good.
	m.entities = klib.WipeSlice(m.entities)
	m.markers.clear()
	clear(m.spritePicks)
	clear(m.pickIDToEntity)
	m.nextPickID = 0
	m.worldBVH = nil
	clear(m.unindexed)
}

func (m *StageManager) RefitWorldBVH() {
	defer tracing.NewRegion("StageManager.RefitWorldBVH").End()
	for _, e := range m.entities {
		if e.isDeleted || e.StageData.Bvh == nil {
			continue
		}
		e.StageData.Bvh.Refit()
	}
	m.worldBVH = m.worldBVH.Rebuild()
}

// Stage files often list instances in spatial order. Inserting them
// individually can create a chain, with quadratic import time. Assemble
// the proxy hierarchy once while retaining the handles used for edits.
func (m *StageManager) finishWorldLoad() {
	m.bulkLoading = false
	leaves := make([]*geometry.BVH, 0, len(m.entities))
	for _, e := range m.entities {
		if e.isDeleted || e.StageData.Bvh == nil {
			continue
		}
		var proxy *geometry.BVH
		e.StageData.WorldBvh = geometry.AddSubBVH(&proxy, e.StageData.Bvh, &e.Transform)
		leaves = append(leaves, proxy)
		delete(m.unindexed, e)
	}
	m.worldBVH = geometry.BuildBVHFromLeaves(leaves)
	if m.worldBVH == nil && len(leaves) > 0 {
		// An invalid bound must not remove every other object's proxy.
		for _, e := range m.entities {
			if e.StageData.WorldBvh != nil {
				e.StageData.WorldBvh = nil
				m.AddBVH(e)
			}
		}
	}
}

func (m *StageManager) AddBVH(e *StageEntity) {
	defer tracing.NewRegion("StageManager.AddBVH").End()
	if e == nil || e.StageData.Bvh == nil || m.bulkLoading {
		return
	}
	if e.StageData.WorldBvh != nil {
		m.RemoveEntityBVH(e)
	}
	e.StageData.WorldBvh = geometry.AddSubBVH(&m.worldBVH,
		e.StageData.Bvh, &e.Transform)
	delete(m.unindexed, e)
}

func (m *StageManager) RemoveEntityBVH(e *StageEntity) {
	defer tracing.NewRegion("StageManager.RemoveBVH").End()
	if e == nil {
		return
	}
	if e.StageData.WorldBvh != nil {
		geometry.RemoveBVHNode(&m.worldBVH, e.StageData.WorldBvh)
		e.StageData.WorldBvh = nil
		return
	}
	geometry.RemoveAllLeavesMatchingTransform(&m.worldBVH, &e.Transform)
}

// entityToTemplate is a wrapper around [entityToDescription] so that the
// function name is clear when called
func (m *StageManager) entityToTemplate(target *StageEntity) stages.EntityDescription {
	desc := m.entityToDescription(target)
	// We don't store the template id in the template itself
	desc.TemplateId = ""
	return desc
}

// Index children in stage order once per snapshot. Walking every entity
// again for each parent made even flat stage reads quadratic.
type stageHierarchy map[*engine.Entity][]*StageEntity

func (m *StageManager) hierarchy() stageHierarchy {
	h := make(stageHierarchy)
	for _, e := range m.entities {
		if !e.isDeleted {
			h[e.Parent] = append(h[e.Parent], e)
		}
	}
	return h
}

func (m *StageManager) entityToDescription(parent *StageEntity) stages.EntityDescription {
	return m.hierarchy().describe(parent)
}

func (h stageHierarchy) describe(parent *StageEntity) stages.EntityDescription {
	return h.description(parent, false)
}

func (h stageHierarchy) description(parent *StageEntity, compare bool) stages.EntityDescription {
	desc := &parent.StageData.Description
	if compare {
		// A close check must not replace live descriptions or include
		// runtime pointers that aren't part of the saved document.
		snapshot := *desc
		desc = &snapshot
	}
	desc.Name = parent.Name()
	desc.Locked = parent.IsLocked()
	desc.Position = parent.Transform.Position()
	desc.Rotation = parent.Transform.Rotation()
	desc.Scale = parent.Transform.Scale()
	desc.DataBinding = make([]stages.EntityDataBinding, 0, len(parent.dataBindings))
	desc.ShaderData = stages.DescribeShaderData(parent.StageData.ShaderData)
	desc.RawDataBinding = make([]any, 0, len(parent.dataBindings))
	if parent.pendingBindings != nil {
		desc.DataBinding = slices.Clone(parent.pendingBindings)
	}
	desc.Children = make([]stages.EntityDescription, 0, len(h[&parent.Entity]))
	for _, d := range parent.dataBindings {
		if d.BoundData == nil {
			desc.DataBinding = append(desc.DataBinding, stages.EntityDataBinding{
				RegistraionKey: d.UnresolvedKey,
				Version:        d.Version,
				Fields:         d.SavedFields(),
			})
			continue
		}
		db := stages.EntityDataBinding{
			RegistraionKey: d.Gen.RegisterKey,
			Version:        d.Version,
			Fields:         d.SavedFields(),
		}
		desc.DataBinding = append(desc.DataBinding, db)
		if !compare {
			desc.RawDataBinding = append(desc.RawDataBinding, d.BoundData)
		}
	}
	for _, e := range h[&parent.Entity] {
		desc.Children = append(desc.Children, h.description(e, compare))
	}
	return *desc
}

// Compare authored data directly. Undo positions include navigation and
// selection, and ToMinimized assigns resource indices in map iteration order.
func (m *StageManager) contentDigest() ([sha256.Size]byte, error) {
	h := m.hierarchy()
	if len(h[nil]) == 0 {
		return [sha256.Size]byte{}, nil
	}
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	for _, root := range h[nil] {
		if err := enc.Encode(h.description(root, true)); err != nil {
			return [sha256.Size]byte{}, err
		}
	}
	return [sha256.Size]byte(hash.Sum(nil)), nil
}

func (m *StageManager) MarkContentSaved() {
	m.savedContent, _ = m.contentDigest()
}

func (m *StageManager) HasUnsavedContent() bool {
	if m.CheckStageReady() != nil {
		return false // The initial import is still read-only.
	}
	current, err := m.contentDigest()
	return err != nil || current != m.savedContent
}

func (m *StageManager) toStage() stages.Stage {
	defer tracing.NewRegion("StageManager.toStage").End()
	h := m.hierarchy()
	s := stages.Stage{Id: m.stageId, Entities: make([]stages.EntityDescription, 0, len(h[nil]))}
	for _, root := range h[nil] {
		s.Entities = append(s.Entities, h.describe(root))
	}
	return s
}

func (m *StageManager) SaveStage(cache *content_database.Cache, fs *project_file_system.FileSystem) error {
	crashreport.Breadcrumb("Saving stage")
	defer tracing.NewRegion("StageManager.SaveStage").End()
	if err := m.CheckStageReady(); err != nil {
		return err
	}
	s := m.toStage()
	data, err := json.Marshal(s.ToMinimized())
	if err != nil {
		return err
	}
	if _, err = content_database.SaveDocument(m.stageName, m.stageId, data, content_database.Stage{}, fs, cache); err != nil {
		return err
	}
	message := "Stage saved successfully"
	if m.host != nil {
		message = m.host.Messages.Label("editor.saved", message)
	}
	slog.Info(message)
	m.MarkContentSaved()
	return nil
}

func (m *StageManager) LoadStage(id string, host *engine.Host, cache *content_database.Cache, proj *project.Project) (err error) {
	crashreport.Breadcrumb("Opening stage")
	defer tracing.NewRegion("StageManager.LoadStage").End()
	if m.stageImportLocked() {
		return ErrStageLoading
	}
	previous := m.stageLoadErr
	replacing := false
	m.stageLoadErr = ErrStageLoading
	defer func() {
		m.stageLoadErr = err
		if m.bindingLoad != nil {
			m.bindingLoad.imported = err == nil
		} else if !replacing {
			// A failed file read left the current stage untouched.
			m.stageLoadErr = previous
		}
	}()
	fs := proj.FileSystem()
	cc, err := cache.Read(id)
	if err != nil {
		return err
	}
	raw, err := fs.ReadFile(cc.ContentPath())
	if err != nil {
		return err
	}
	s, err := authoring.DecodeStage(raw)
	if err != nil {
		return err
	}
	replacing = true
	m.Clear()
	m.bulkLoading = true
	var models StageImport
	models.loadStageMeshes(host, s.Entities)
	for i := range s.Entities {
		if _, err := m.importEntity(host, proj, nil, &s.Entities[i], &models); err != nil {
			m.finishWorldLoad()
			return err
		}
	}
	m.finishWorldLoad()
	m.stageId = id
	m.stageName = cc.Config.Name
	if m.bindingLoad == nil {
		m.MarkContentSaved()
	}
	return nil
}

func (m *StageManager) CreateTemplateFromSelected(edEvts *editor_events.EditorEvents, proj *project.Project) error {
	defer tracing.NewRegion("StageManager.CreateTemplateFromSelected").End()
	if err := m.CheckStageReady(); err != nil {
		return err
	}
	sel := m.Selection()
	switch len(sel) {
	case 0:
		const err = "can't create a template with nothing selected"
		var msg *localization.Messages
		if m.host != nil {
			msg = m.host.Messages
		}
		slog.Error(msg.Label("editor.stage.ui.emptySelection", "Select an entity to create a template."))
		return errors.New(err)
	case 1:
		// This is expected
	default:
		const err = "can't create a template with multiple entities selected"
		var msg *localization.Messages
		if m.host != nil {
			msg = m.host.Messages
		}
		slog.Error(msg.Label("editor.stage.ui.manySelected", "Select only one entity to create a template."))
		return errors.New(err)
	}
	cache := proj.CacheDatabase()
	fs := proj.FileSystem()
	target := sel[0]
	if target.StageData.Description.TemplateId != "" {
		m.editorUI.BlurInterface()
		confirm_prompt.Show(m.host, confirm_prompt.Config{
			Title:       m.host.Messages.Label("editor.stage.overwrite", "Overwrite template"),
			Description: m.host.Messages.Label("editor.stage.overwritePrompt", "The selected is already a template, would you like to overwrite the template? This will update all usages of this template in all stages. If this stage has other instances of this template, they will all be updated and you won't be able to undo beyond this point. Would you like to continue?"),
			ConfirmText: m.host.Messages.Label("editor.yes", "Yes"),
			CancelText:  m.host.Messages.Label("editor.cancel", "Cancel"),
			OnConfirm: func() {
				m.editorUI.FocusInterface()
				if err := m.overwriteTemplate(target, proj); err != nil {
					slog.Error("overwriting template", "error", err)
				}
			},
			OnCancel: m.editorUI.FocusInterface,
		})
	} else {
		tpl := m.entityToTemplate(target)
		data, err := json.Marshal(tpl)
		if err != nil {
			return err
		}
		cc, err := content_database.SaveDocument(target.Name(), "", data, content_database.Template{}, fs, cache)
		if err != nil {
			return err
		}
		target.StageData.Description.TemplateId = cc.Id()
		edEvts.OnContentAdded.Execute([]string{cc.Id()})
	}
	return nil
}

func (m *StageManager) SpawnTemplate(host *engine.Host, proj *project.Project, cc *content_database.CachedContent, point matrix.Vec3) (*StageEntity, error) {
	defer tracing.NewRegion("StageManager.SpawnTemplate").End()
	if err := m.CheckStageReady(); err != nil {
		return nil, err
	}
	m.history.BeginNamedTransaction("Place Template")
	defer m.history.CommitTransaction()
	f, err := proj.FileSystem().Open(cc.ContentPath())
	if err != nil {
		slog.Error("failed to load the template file", "path", cc.Path, "error", err)
		return nil, err
	}
	defer f.Close()
	var desc stages.EntityDescription
	if err = json.NewDecoder(f).Decode(&desc); err != nil {
		slog.Error("failed to decode the entity template file", "path", cc.Path, "error", err)
		return nil, err
	}
	desc.Position = point
	desc.TemplateId = cc.Id()
	regenerateEntityIdsAndRewriteReferences(&desc, proj)
	e, err := m.importEntityByDescription(host, proj, nil, &desc)
	if err != nil {
		slog.Error("failed to spawn the entity from entity template", "path", cc.Path, "error", err)
		return nil, err
	}
	m.ClearSelection()
	m.SelectEntity(e)
	return e, nil
}

func (m *StageManager) importEntityByDescription(host *engine.Host, proj *project.Project, parent *StageEntity, desc *stages.EntityDescription) (*StageEntity, error) {
	return m.importEntity(host, proj, parent, desc, new(StageImport))
}

func (m *StageManager) importEntity(host *engine.Host, proj *project.Project, parent *StageEntity, desc *stages.EntityDescription, models *StageImport) (*StageEntity, error) {
	defer tracing.NewRegion("StageManager.importEntityByDescription").End()
	e, prepared := models.entities[desc.Id]
	if prepared {
		// Asset hot reload can also run between preparation and publication.
		if desc.Mesh != "" {
			if _, err := models.load(desc.Mesh, host); err != nil {
				return nil, err
			}
		}
		delete(models.entities, desc.Id)
		m.publishEntity(e)
	} else {
		e = m.AddEntityWithId(desc.Id, desc.Name, matrix.Vec3Zero())
	}
	e.StageData.Description = *desc
	e.SetLocked(desc.Locked)
	if desc.Locked {
		m.OnEntityLockChanged.Execute(e)
	}
	if parent != nil {
		m.SetEntityParent(e, parent)
	}
	e.Transform.SetPosition(desc.Position)
	e.Transform.SetRotation(desc.Rotation)
	e.Transform.SetScale(desc.Scale)
	// TODO:  Setup all the other data for the entity
	if !prepared {
		if desc.Mesh != "" {
			if err := m.spawnLoadedEntity(e, host, models); err != nil {
				if m.bindingLoad != nil {
					return nil, err
				}
				desc.Mesh = ""
			}
		}
		if m.bindingLoad != nil {
			e.pendingBindings = desc.DataBinding
		} else {
			e.loadDataBindings(proj, desc.DataBinding)
		}
		if e.StageData.ShaderData != nil {
			if err := stages.ApplyShaderData(e.StageData.ShaderData, desc.ShaderData); err != nil {
				return e, err
			}
		}
	}
	m.AddBVH(e)
	for i := range desc.Children {
		if _, err := m.importEntity(host, proj, e, &desc.Children[i], models); err != nil {
			return e, err
		}
	}
	return e, nil
}

func (m *StageManager) spawnLoadedEntity(e *StageEntity, host *engine.Host, models *StageImport) error {
	defer tracing.NewRegion("StageManager.spawnLoadedEntity").End()
	desc := &e.StageData.Description
	meshId := desc.Mesh
	materialId := desc.Material
	textureIds := desc.Textures
	data, err := models.load(meshId, host)
	if err != nil {
		slog.Error("failed to load the mesh data", "id", meshId, "error", err)
		return err
	}
	mesh := data.mesh
	e.StageData.SnapVertices = data.snap
	if materialId == "" {
		slog.Warn("no material provided for SpawnMesh, will use fallback material")
		materialId = assets.MaterialDefinitionBasic
	}
	mat, err := host.MaterialCache().Material(materialId)
	if err != nil {
		slog.Error("failed to create the standard material", "error", err)
		return err
	}
	texs := make([]*rendering.Texture, 0, len(textureIds))
	for i := range textureIds {
		if def, err := mat.VirtualOverride(host.TextureCache(), i, textureIds[i]); err != nil {
			return err
		} else if def != nil {
			texs = append(texs, def)
			continue
		}
		tex, err := m.host.TextureCache().Texture(textureIds[i], textures.TextureFilterLinear)
		if err != nil {
			slog.Error("failed to create the texture from it's data", "id", textureIds[i], "error", err)
			return err
		}
		texs = append(texs, tex)
	}
	texs = stages.ResolveTextures(mat, texs)
	if len(texs) == 0 {
		tex, err := host.TextureCache().Texture(assets.TextureSquare,
			textures.TextureFilterLinear)
		if err != nil {
			slog.Error("failed to create the default texture", "error", err)
		}
		texs = append(texs, tex)
	}
	mat = mat.CreateInstance(texs)
	e.StageData.ShaderData = shader_data_registry.CreateForShader(mat.Shader)
	if e.StageData.ShaderData == nil {
		return errors.New("invalid material shader properties")
	}
	e.StageData.Mesh = host.MeshCache().Instantiate(mesh, e.StageData.ShaderData.SkinningHeader(), &e.Transform, host.WorkGroup())
	if len(data.snap) > 0 {
		e.StageData.Bvh = geometry.NewBVH([]geometry.HitObject{mesh.Bounds()}, &e.Transform, e)
	}
	shader := e.StageData.ShaderData
	models.queueDraw(host, func() {
		if e.StageData.ShaderData != shader || shader.IsDestroyed() {
			return
		}
		host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			for i := range texs {
				texs[i].DelayedCreate(device)
			}
		})
		draw := rendering.Drawing{
			Material:   e.StageMaterial(mat),
			Mesh:       m.probeMesh(e),
			ShaderData: e.StageData.ShaderData,
			Transform:  &e.Transform,
			ViewCuller: &host.Cameras.Primary,
		}
		host.Drawings.AddDrawing(draw)
		m.addPickingDrawing(e)
	})
	return nil
}

func (m *StageManager) updateExistingTemplateInstances(skip *StageEntity, host *engine.Host, proj *project.Project, templateId string, base *stages.EntityDescription) error {
	defer tracing.NewRegion("StageManager.updateExistingTemplateInstances").End()
	if templateId == "" {
		return nil
	}
	tpl, err := proj.ReadEntityTemplate(templateId)
	if err != nil {
		slog.Error("failed to read the template file", "error", err)
		return err
	}
	template := authoring.Document{Stage: stages.Stage{Entities: []stages.EntityDescription{tpl}}}
	m.ClearSelection()
	hierarchy := m.hierarchy()
	for _, instance := range m.List() {
		if instance == skip || instance.IsDestroyed() || instance.StageData.Description.TemplateId != templateId {
			continue
		}
		// Rewriting IDs mutates child descriptions and binding maps. Each
		// instance needs a fresh copy, retaining its root ID for external links.
		cpy := template.Clone().Stage.Entities[0]
		ids := stages.RegenerateEntityIds(&cpy)
		cpy.Id = instance.StageData.Description.Id
		if tpl.Id != "" {
			ids[engine.EntityId(tpl.Id)] = engine.EntityId(cpy.Id)
		}
		stages.RewriteEntityIdReferences(&cpy, ids)
		rewriteProjectEntityIdReferences(&cpy, proj, ids)
		if base != nil {
			local := hierarchy.description(instance, true)
			if err := mergeTemplateOverrides(base, &local, &cpy, proj); err != nil {
				return err
			}
		}
		parent := EntityToStageEntity(instance.Parent)
		cpy.Position, cpy.Rotation, cpy.Scale = instance.Transform.Position(), instance.Transform.Rotation(), instance.Transform.Scale()
		m.OnEntityDestroy.Execute(instance)
		m.host.DestroyEntity(&instance.Entity)
		_, err := m.importEntityByDescription(host, proj, parent, &cpy)
		if err != nil {
			return err
		}
	}
	// Host cleanup is deferred. Keep the replaced IDs out of snapshots now.
	m.entities = slices.DeleteFunc(m.entities, func(e *StageEntity) bool { return e.IsDestroyed() })
	m.RefitWorldBVH()
	m.history.Clear()
	return nil
}

func (m *StageManager) RefitBVH(entity *StageEntity) {
	defer tracing.NewRegion("StageManager.RefitBVH").End()
	if entity == nil {
		return
	}
	for _, e := range explodeEntityHierarchy(entity) {
		if e.isDeleted || e.StageData.Bvh == nil {
			continue
		}
		if e.StageData.WorldBvh == nil {
			m.AddBVH(e)
			continue
		}
		e.StageData.Bvh.Refit()
		e.StageData.WorldBvh.RefitUpwards()
	}
}

func explodeEntityHierarchy(e *StageEntity) []*StageEntity {
	defer tracing.NewRegion("editor_stage_manager.explodeEntityHierarchy").End()
	all := []*StageEntity{}
	var explode func(p *StageEntity)
	explode = func(p *StageEntity) {
		all = append(all, p)
		for _, c := range p.Children {
			explode(EntityToStageEntity(c))
		}
	}
	explode(e)
	return all
}
