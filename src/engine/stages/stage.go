/******************************************************************************/
/* stage.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stages

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"reflect"
	"sort"
	"strconv"

	"kaijuengine.com/build"
	"kaijuengine.com/debug"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

const EntryPointAssetKey = "entryPointStage"

type Stage struct {
	Id       string
	Entities []EntityDescription
}

type LoadResult struct {
	Roots        []*engine.Entity
	Entities     []*engine.Entity
	EntitiesById map[engine.EntityId]*engine.Entity
}

type StageJson struct {
	Id        string
	Meshes    []string                `json:",omitempty"`
	Materials []string                `json:",omitempty"`
	Textures  []string                `json:",omitempty"`
	Entities  []EntityDescriptionJson `json:",omitempty"`
}

type EntityDescriptionShaderDataField struct {
	Name  string
	Index int32
	Value any
}

type EntityDescription struct {
	Id             string
	TemplateId     string
	Name           string
	Locked         bool
	Mesh           string
	Material       string
	Textures       []string
	Position       matrix.Vec3
	Rotation       matrix.Vec3
	Scale          matrix.Vec3
	DataBinding    []EntityDataBinding
	Children       []EntityDescription
	ShaderData     []EntityDescriptionShaderDataField
	RawDataBinding []any
}

type EntityDescriptionJson struct {
	Id          string
	TemplateId  string
	Name        string
	Locked      bool `json:"omitempty"`
	Mesh        int
	Material    int                     `json:"Mat"`
	Textures    []int                   `json:"Tex,omitempty"`
	Position    matrix.Vec3             `json:"P"`
	Rotation    matrix.Vec3             `json:"R"`
	Scale       matrix.Vec3             `json:"S"`
	DataBinding []EntityDataBinding     `json:"Data,omitempty"`
	Children    []EntityDescriptionJson `json:"Kids,omitempty"`
	ShaderData  map[string]EntityDescriptionShaderDataField
}

type EntityDataBinding struct {
	RegistraionKey string
	Fields         map[string]any `json:",omitempty"`
}

// UnmarshalJSON keeps numbers that would lose precision in a float64 intact
// until the binding's field types are known. Missing scripts may leave them
// untyped across many editor saves.
func (b *EntityDataBinding) UnmarshalJSON(data []byte) error {
	type binding EntityDataBinding
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode((*binding)(b)); err != nil {
		return err
	}
	restoreBindingNumbers(b.Fields)
	return nil
}

// Preserve the usual float64 representation for round-trippable JSON values.
func restoreBindingNumbers(value any) any {
	switch v := value.(type) {
	case json.Number:
		if n, err := v.Float64(); err == nil && strconv.FormatFloat(n, 'f', -1, 64) == v.String() {
			return n
		}
	case []any:
		for i, item := range v {
			v[i] = restoreBindingNumbers(item)
		}
	case map[string]any:
		for key, item := range v {
			v[key] = restoreBindingNumbers(item)
		}
	}
	return value
}

func init() {
	pod.Register(Stage{})
	pod.Register(EntityDataBinding{})
	pod.Register(EntityDescription{})
	pod.Register(EntityDescriptionShaderDataField{})
}

func debugEnsureStructsMatch() {
	if build.Debug {
		ra := reflect.TypeFor[Stage]()
		rb := reflect.TypeFor[StageJson]()
		debug.Assert(ra.NumField() == rb.NumField()-3,
			"the Stage field has been modified but the matching StageSerialized was not updated")
		ea := reflect.TypeFor[EntityDescription]()
		eb := reflect.TypeFor[EntityDescriptionJson]()
		debug.Assert((ea.NumField()-1) == eb.NumField(), // -1 due to raw data field
			"the EntityDescription field has been modified but the matching EntityDescriptionSerialized was not updated")
	}
}

func (s *Stage) ToMinimized() StageJson {
	debugEnsureStructsMatch()
	ss := StageJson{
		Id:       s.Id,
		Entities: make([]EntityDescriptionJson, len(s.Entities)),
	}
	meshMap := map[string]int{}
	matMap := map[string]int{}
	texMap := map[string]int{}
	// Add a blank string into each for the case that they are not assigned
	meshMap[""] = 0
	matMap[""] = 0
	texMap[""] = 0
	var gatherMappings func(desc *EntityDescription)
	gatherMappings = func(desc *EntityDescription) {
		meshMap[desc.Mesh] = 0
		matMap[desc.Material] = 0
		for j := range desc.Textures {
			texMap[desc.Textures[j]] = 0
		}
		for i := range desc.Children {
			gatherMappings(&desc.Children[i])
		}
	}
	for i := range s.Entities {
		gatherMappings(&s.Entities[i])
	}
	for k := range meshMap {
		meshMap[k] = len(ss.Meshes)
		ss.Meshes = append(ss.Meshes, k)
	}
	for k := range matMap {
		matMap[k] = len(ss.Materials)
		ss.Materials = append(ss.Materials, k)
	}
	for k := range texMap {
		texMap[k] = len(ss.Textures)
		ss.Textures = append(ss.Textures, k)
	}
	var proc func(from *EntityDescription, to *EntityDescriptionJson)
	proc = func(from *EntityDescription, to *EntityDescriptionJson) {
		to.Id = from.Id
		to.TemplateId = from.TemplateId
		to.Name = from.Name
		to.Locked = from.Locked
		to.Position = from.Position
		to.Rotation = from.Rotation
		to.Scale = from.Scale
		to.DataBinding = from.DataBinding
		to.Mesh = meshMap[from.Mesh]
		to.Material = matMap[from.Material]
		to.Textures = make([]int, len(from.Textures))
		for i := range from.Textures {
			to.Textures[i] = texMap[from.Textures[i]]
		}
		to.ShaderData = make(map[string]EntityDescriptionShaderDataField)
		for i := range from.ShaderData {
			to.ShaderData[from.ShaderData[i].Name] = from.ShaderData[i]
		}
		to.Children = make([]EntityDescriptionJson, len(from.Children))
		for i := range from.Children {
			proc(&from.Children[i], &to.Children[i])
		}
	}
	for i := range s.Entities {
		proc(&s.Entities[i], &ss.Entities[i])
	}
	return ss
}

func (s *Stage) FromMinimized(ss StageJson) {
	debugEnsureStructsMatch()
	s.Id = ss.Id
	s.Entities = make([]EntityDescription, len(ss.Entities))
	var proc func(from *EntityDescriptionJson, to *EntityDescription)
	proc = func(from *EntityDescriptionJson, to *EntityDescription) {
		to.Id = from.Id
		to.TemplateId = from.TemplateId
		to.Name = from.Name
		to.Locked = from.Locked
		to.Position = from.Position
		to.Rotation = from.Rotation
		to.Scale = from.Scale
		to.DataBinding = from.DataBinding
		to.Mesh = ss.Meshes[from.Mesh]
		to.Material = ss.Materials[from.Material]
		to.Textures = make([]string, len(from.Textures))
		for i := range from.Textures {
			to.Textures[i] = ss.Textures[from.Textures[i]]
		}
		for _, v := range from.ShaderData {
			to.ShaderData = append(to.ShaderData, v)
		}
		to.Children = make([]EntityDescription, len(from.Children))
		for i := range from.Children {
			proc(&from.Children[i], &to.Children[i])
		}
	}
	for i := range ss.Entities {
		proc(&ss.Entities[i], &s.Entities[i])
	}
}

func Deserialize(rawData []byte) (Stage, error) {
	if build.Debug && !klib.IsMobile() {
		j := StageJson{}
		if err := json.Unmarshal(rawData, &j); err != nil {
			return Stage{}, err
		}
		s := Stage{}
		s.FromMinimized(j)
		return s, nil
	} else {
		return ArchiveDeserializer(rawData)
	}
}

func ArchiveDeserializer(rawData []byte) (Stage, error) {
	var s Stage
	err := pod.NewDecoder(bytes.NewReader(rawData)).Decode(&s)
	return s, err
}

func EntityDescriptionArchiveDeserializer(rawData []byte) (EntityDescription, error) {
	var desc EntityDescription
	err := pod.NewDecoder(bytes.NewReader(rawData)).Decode(&desc)
	return desc, err
}

// POD decodes interface entries as struct values. A component whose Init
// method has a pointer receiver needs an addressable instance per entity.
func archiveEntityData(raw any) (engine.EntityData, bool) {
	if data, ok := raw.(engine.EntityData); ok {
		return data, true
	}
	v := reflect.ValueOf(raw)
	if v.Kind() != reflect.Struct {
		return nil, false
	}
	ptr := reflect.New(v.Type())
	ptr.Elem().Set(v)
	data, ok := ptr.Interface().(engine.EntityData)
	return data, ok
}

func (s *Stage) Load(host *engine.Host) LoadResult {
	res := LoadResult{
		EntitiesById: make(map[engine.EntityId]*engine.Entity),
	}
	type entityBindingInit struct {
		phase engine.EntityDataPhase
		init  func()
	}
	entityBindings := []entityBindingInit{}
	// Older stages can omit newly added fields. Start with the same defaults
	// used by release packaging, computed once per Go type for this load.
	defaults := make(map[reflect.Type]reflect.Value)
	addEntityBinding := func(data engine.EntityData, entity *engine.Entity) {
		entityBindings = append(entityBindings, entityBindingInit{
			phase: engine.EntityDataInitPhase(data),
			init: func() {
				data.Init(entity, host)
			},
		})
	}
	var proc func(se *EntityDescription, parent *engine.Entity)
	proc = func(se *EntityDescription, parent *engine.Entity) {
		e := engine.NewEntity(host.WorkGroup())
		res.Entities = append(res.Entities, e)
		if se.Id != "" {
			id := engine.EntityId(se.Id)
			if host.SetEntityId(e, id) {
				res.EntitiesById[id] = e
			}
		}
		if parent != nil {
			e.SetParent(parent)
		} else {
			res.Roots = append(res.Roots, e)
		}
		e.SetName(se.Name)
		e.Transform.SetPosition(se.Position)
		e.Transform.SetRotation(se.Rotation)
		e.Transform.SetScale(se.Scale)
		if build.Debug {
		bindings:
			for _, binding := range se.DataBinding {
				b, ok := engine.DebugEntityDataRegistry[binding.RegistraionKey]
				if !ok {
					slog.Error("unresolved binding", "entity", se.Id, "key", binding.RegistraionKey)
					continue
				}
				typ := reflect.TypeOf(b)
				if typ.Kind() == reflect.Pointer {
					typ = typ.Elem()
				}
				if typ.Kind() != reflect.Struct {
					slog.Error("invalid binding type", "entity", se.Id, "key", binding.RegistraionKey, "type", typ)
					continue
				}
				initial, ok := defaults[typ]
				if !ok {
					var err error
					initial, err = go_binding.Defaults(binding.RegistraionKey, typ)
					if err != nil {
						slog.Warn("invalid component metadata", "error", err)
					}
					defaults[typ] = initial
				}
				nb := reflect.New(typ).Elem()
				nb.Set(initial)
				for k, v := range binding.Fields {
					if err := engine.TrySetEntityDataValue(nb.FieldByName(k), v); err != nil {
						slog.Error("invalid binding", "entity", se.Id, "key", binding.RegistraionKey, "field", k, "error", err)
						continue bindings
					}
				}
				if reflect.TypeOf(b).Kind() == reflect.Pointer {
					nb = nb.Addr()
				}
				addEntityBinding(nb.Interface().(engine.EntityData), e)
			}
		} else {
			for i := range se.RawDataBinding {
				if data, ok := archiveEntityData(se.RawDataBinding[i]); ok {
					addEntityBinding(data, e)
				} else {
					slog.Error("raw data binding does not implement engine.EntityData",
						"type", reflect.TypeOf(se.RawDataBinding[i]))
				}
			}
		}
		if se.Mesh != "" {
			// TODO:  Handle error?
			SetupEntityFromDescription(e, host, se)
		}
		for i := range se.Children {
			proc(&se.Children[i], e)
		}
		// TODO:  Call the init for bound data after all have been created
	}
	for i := range s.Entities {
		proc(&s.Entities[i], nil)
	}
	sort.SliceStable(entityBindings, func(i, j int) bool {
		return entityBindings[i].phase < entityBindings[j].phase
	})
	for i := range entityBindings {
		entityBindings[i].init()
	}
	return res
}

func SetupEntityFromDescription(e *engine.Entity, host *engine.Host, se *EntityDescription) (*engine.Entity, error) {
	ad := host.AssetDatabase()
	meshId := se.Mesh
	materialId := se.Material
	textureIds := se.Textures
	var err error
	mesh, cached := host.MeshCache().FindMesh(meshId)
	if !cached {
		mesh, err = host.MeshCache().ArchivedGeometry(meshId, func() ([]rendering.Vertex, []uint32, error) {
			source, err := kaiju_mesh.ReadMesh(meshId, host)
			return source.Verts, source.Indexes, err
		})
		if err != nil {
			slog.Warn("Could not load Virtualized Geometry, using mesh product", "mesh", meshId, "error", err)
		}
		cached = mesh != nil
		err = nil
	}
	if !cached {
		var km kaiju_mesh.KaijuMesh
		var builtIn bool
		meshRef := kaiju_mesh.ParseMeshRef(meshId)
		if meshRef.Key == "" {
			km.Verts, km.Indexes, builtIn = rendering.BuiltInMeshData(meshId)
		}
		if !builtIn {
			km, err = kaiju_mesh.ReadMesh(meshId, host)
		}
		if err != nil {
			slog.Error("failed to deserialize the mesh data", "id", meshId, "error", err)
			return nil, err
		}
		mesh = host.MeshCache().MeshWithGeometry(meshId, km.Verts, km.Indexes, km.VirtualizedGeometry)
	}
	var mat *rendering.Material
	if materialId == "" {
		slog.Warn("no material provided for SpawnMesh, will use fallback material")
		materialId = assets.MaterialDefinitionBasic
	}
	mat, err = host.MaterialCache().Material(materialId)
	if err != nil {
		slog.Error("failed to create the standard material", "error", err)
		return nil, err
	}
	texs := make([]*rendering.Texture, 0, len(textureIds))
	for i := range textureIds {
		texData, err := ad.Read(textureIds[i])
		if err != nil {
			slog.Error("failed to read the texture file", "id", textureIds[i], "error", err)
			return nil, err
		}
		// TODO:  Should be reading the filter from the configuration file
		tex, err := host.TextureCache().InsertRawTexture(textureIds[i],
			texData, 0, 0, textures.TextureFilterLinear)
		if err != nil {
			slog.Error("failed to create the texture from it's data", "id", textureIds[i], "error", err)
			return nil, err
		}
		texs = append(texs, tex)
	}
	if len(textureIds) == 0 {
		texs = append(texs, mat.Textures...)
	}
	if len(texs) == 0 {
		tex, err := host.TextureCache().Texture(assets.TextureSquare,
			textures.TextureFilterLinear)
		if err != nil {
			slog.Error("failed to create the default texture", "error", err)
		}
		texs = append(texs, tex)
	}
	mat = mat.CreateInstance(texs)
	sd := shader_data_registry.Create(mat.Shader.DrawInstanceDataName())
	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		for i := range texs {
			texs[i].DelayedCreate(device)
		}
	})
	draw := rendering.Drawing{
		Material:   mat,
		Mesh:       mesh,
		ShaderData: sd,
		Transform:  &e.Transform,
		ViewCuller: &host.Cameras.Primary,
	}
	e.StoreShaderData(sd)
	// TODO:  Keeping this simple reflection for now so that this is flexible
	// for the future. I want to think this through and not be locked into any
	// one way of doing things.
	if len(se.ShaderData) > 0 {
		v := reflect.ValueOf(sd)
		for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
			v = v.Elem()
		}
		if build.Debug {
			for i := range se.ShaderData {
				f := v.Field(int(se.ShaderData[i].Index))
				engine.ReflectValueFromJson(se.ShaderData[i].Value, f)
			}
		} else {
			for i := range se.ShaderData {
				f := v.Field(int(se.ShaderData[i].Index))
				f.Set(reflect.ValueOf(se.ShaderData[i].Value))
			}
		}
	}
	host.Drawings.AddDrawing(draw)
	e.OnDestroy.Add(func() { sd.Destroy() })
	return e, nil
}
