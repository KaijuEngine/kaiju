/******************************************************************************/
/* stage_entity.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_manager

import (
	"log/slog"
	"maps"
	"slices"
	"unsafe"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

type StageEntity struct {
	engine.Entity
	StageData       StageEntityEditorData
	PickID          uint32
	dataBindings    []*entity_data_binding.EntityDataEntry
	pendingBindings []stages.EntityDataBinding
	isDeleted       bool
	isLocked        bool

	// Component previews share the mesh's selection flags, including the
	// group of a selected ancestor. Zero turns the outline off.
	OnSelectionOutline events.EventWithArg[uint32]
	// A Stage mesh may be replaced before or after its components load.
	OnSurfaceChanged               events.Event
	terrainSource, terrainReceiver *rendering.Material
}

// StageMaterial prepares the actual drawing. Keep the artist's bindings
// separate from the temporary textures of a TerrainVT receiver. The component
// can be attached later, without replacing the inspector's live draw record.
func (e *StageEntity) StageMaterial(mat *rendering.Material) *rendering.Material {
	e.terrainSource, e.terrainReceiver = mat, nil
	if mat.HasTexturePair("vt0Table", "vt1Atlas") {
		e.terrainReceiver = mat.DynamicInstance(mat.Textures)
		mat = e.terrainReceiver
	}
	if !e.OnSurfaceChanged.IsEmpty() {
		e.OnSurfaceChanged.Execute()
	}
	return mat
}

func (e *StageEntity) TerrainReceiver() *rendering.Material { return e.terrainReceiver }
func (e *StageEntity) TerrainSource() *rendering.Material   { return e.terrainSource }

func EntityToStageEntity(e *engine.Entity) *StageEntity {
	if e == nil {
		return nil
	}
	return (*StageEntity)(unsafe.Pointer(e))
}

func (e *StageEntity) DataBindings() []*entity_data_binding.EntityDataEntry { return e.dataBindings }

// Keep one entry per saved binding, including repeated and unavailable types.
// An unresolved entry has no generated type, so it cannot invoke a renderer.
func (e *StageEntity) loadDataBindings(p *project.Project, saved []stages.EntityDataBinding) {
	e.dataBindings = make([]*entity_data_binding.EntityDataEntry, 0, len(saved))
	for _, db := range saved {
		e.AddDataBinding(e.resolveBinding(p.EntityDataBinding, db))
	}
}

type bindingLookup func(string) (codegen.GeneratedType, bool)

func (e *StageEntity) resolveBinding(lookup bindingLookup, db stages.EntityDataBinding) *entity_data_binding.EntityDataEntry {
	entry := &entity_data_binding.EntityDataEntry{}
	g, ok := lookup(db.RegistraionKey)
	if ok {
		if err := entry.LoadSaved(g, db.Version, db.Fields, true); err != nil {
			slog.Warn("preserving unresolved entity binding", "entity", e.Name(), "key", db.RegistraionKey, "error", err)
			ok = false
		}
	} else {
		slog.Warn("preserving missing entity binding", "entity", e.Name(), "key", db.RegistraionKey)
	}
	if !ok {
		entry = &entity_data_binding.EntityDataEntry{
			Name:             "Unresolved " + db.RegistraionKey,
			Version:          db.Version,
			UnresolvedKey:    db.RegistraionKey,
			UnresolvedFields: maps.Clone(db.Fields),
		}
	}
	return entry
}

func (e *StageEntity) IsDeleted() bool { return e.isDeleted }
func (e *StageEntity) Lock()           { e.SetLocked(true) }
func (e *StageEntity) Unlock()         { e.SetLocked(false) }
func (e *StageEntity) IsLocked() bool  { return e.isLocked }
func (e *StageEntity) SetLocked(locked bool) {
	e.isLocked = locked
	e.StageData.Description.Locked = locked
}

func (e *StageEntity) DetachDataBinding(binding *entity_data_binding.EntityDataEntry) {
	for i, b := range e.dataBindings {
		if b == binding {
			e.dataBindings = append(e.dataBindings[:i], e.dataBindings[i+1:]...)
			return
		}
	}
}

func (e *StageEntity) AttachDataBinding(binding *entity_data_binding.EntityDataEntry) {
	e.InsertDataBinding(len(e.dataBindings), binding)
}

// InsertDataBinding lets undo restore the original initialization order.
func (e *StageEntity) InsertDataBinding(index int, binding *entity_data_binding.EntityDataEntry) {
	if index < 0 || slices.Contains(e.dataBindings, binding) {
		return
	}
	e.dataBindings = slices.Insert(e.dataBindings, min(index, len(e.dataBindings)), binding)
}

func (e *StageEntity) DataBindingsByKey(key string) []*entity_data_binding.EntityDataEntry {
	out := []*entity_data_binding.EntityDataEntry{}
	for _, d := range e.dataBindings {
		if d.Gen.RegisterKey == key {
			out = append(out, d)
		}
	}
	return out
}

func (e *StageEntity) AddDataBinding(binding *entity_data_binding.EntityDataEntry) {
	e.dataBindings = append(e.dataBindings, binding)
}

func (e *StageEntity) Depth() int {
	depth := 0
	p := e.Parent
	for p != nil {
		depth++
		p = p.Parent
	}
	return depth
}

func (e *StageEntity) SetMaterial(mat *rendering.Material, manager *StageManager) {
	next := NewMaterialDraw(mat.Shader)
	if next == nil {
		return
	}
	manager.history.Add(&attachMaterialHistory{
		m:          manager,
		e:          e,
		fromMatId:  e.StageData.Description.Material,
		fromShader: stages.DescribeShaderData(e.StageData.ShaderData),
		toMatId:    mat.Id,
	})
	e.StageData.ShaderData.Destroy()
	e.StageData.Description.Material = mat.Id
	e.StageData.Description.Textures = stageEntityMaterialTextureOverrides(mat)
	e.StageData.ShaderData = next
	draw := rendering.Drawing{
		Material:   e.StageMaterial(mat),
		Mesh:       manager.probeMesh(e),
		ShaderData: e.StageData.ShaderData,
		Transform:  &e.Transform,
		ViewCuller: &manager.host.Cameras.Primary,
	}
	manager.host.Drawings.AddDrawing(draw)
	manager.ClearPickingDrawing(e)
	manager.AddPickingDrawing(e)
}

// NewMaterialDraw applies Go field tags only to registered draw records.
// Custom draws receive their defaults directly from the shader schema.
func NewMaterialDraw(shader *rendering.Shader) rendering.DrawInstance {
	instance := shader_data_registry.CreateForShader(shader)
	if _, ok := instance.(*rendering.PropertyDrawInstance); ok || instance == nil {
		return instance
	}
	db := entity_data_binding.ToDataBinding("", instance)
	for i := range db.Fields {
		if db.RunTagParserOnField(i) {
			db.SetField(i, db.Fields[i].Value)
		}
	}
	return instance
}

// SyncMaterialBindings mirrors live slot migration into the Stage document.
// Texture overrides in a stage are positional, while material slots have IDs.
func (m *StageManager) SyncMaterialBindings(id string) {
	for _, e := range m.entities {
		desc := &e.StageData.Description
		if desc.Material != id {
			continue
		}
		draw, ok := e.StageData.ShaderData.(*rendering.PropertyDrawInstance)
		if !ok || draw.IsDestroyed() || draw.BoundMaterial() == nil {
			continue
		}
		mat := draw.BoundMaterial()
		if mat == e.terrainReceiver {
			mat = e.terrainSource
		}
		desc.Textures = stageEntityMaterialTextureOverrides(mat)
		desc.ShaderData = stages.DescribeShaderData(draw)
	}
}

func stageEntityMaterialTextureOverrides(mat *rendering.Material) []string {
	if mat == nil {
		return nil
	}
	root := mat.SelectRoot()
	if root == nil || materialTextureKeysEqual(mat.Textures, root.Textures) {
		return nil
	}
	return mat.PublicTextureIDs()
}

func materialTextureKeysEqual(a, b []*rendering.Texture) bool {
	if len(a) != len(b) {
		return false
	}
	return slices.EqualFunc(a, b, func(left, right *rendering.Texture) bool {
		if left == nil || right == nil {
			return left == right
		}
		return left.Key == right.Key
	})
}
