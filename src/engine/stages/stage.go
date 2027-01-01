/******************************************************************************/
/* stage.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stages

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"strconv"

	"kaijuengine.com/build"
	"kaijuengine.com/debug"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/crashreport"
	_ "kaijuengine.com/engine_entity_data/engine_entity_data_navigation"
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
	Navigation   *engine.StageNavigation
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
	Value any `pod:"dynamic"`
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
	Version        int            `json:",omitempty"` // omitted in legacy v1 stages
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
	crashreport.Breadcrumb("Decoding stage")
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

func (s *Stage) Load(host *engine.Host) LoadResult {
	return s.LoadUnder(host, nil)
}

// LoadUnder sets template parenting before any component captures world poses.
// Templates have no stage ID and share the current stage navigation service.
func (s *Stage) LoadUnder(host *engine.Host, rootParent *engine.Entity) LoadResult {
	crashreport.Breadcrumb("Loading stage")
	if s.Id != "" {
		host.BeginNavigationStage(s.Id)
		host.ApplyStageLighting(s.Id)
	}
	res := LoadResult{
		EntitiesById: make(map[engine.EntityId]*engine.Entity),
	}
	var bindings engine.ComponentLoad
	var models kaiju_mesh.MeshReader
	var spatial []spatialDrawing
	// Older stages can omit newly added fields. Start with the same defaults
	// used by release packaging, computed once per Go type for this load.
	type layout struct {
		schema  component_schema.Component
		initial reflect.Value
	}
	defaults := make(map[string]layout)
	var proc func(se *EntityDescription, parent *engine.Entity)
	proc = func(se *EntityDescription, parent *engine.Entity) {
		e := host.NewEntity()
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
			if rootParent != nil {
				e.SetParent(rootParent)
			}
		}
		e.SetName(se.Name)
		e.Transform.SetPosition(se.Position)
		e.Transform.SetRotation(se.Rotation)
		e.Transform.SetScale(se.Scale)
		var dynamic, needsMesh bool
		var writer bool
		var bounds spatialBounds
		// Android debug builds load the packaged Stage, whose components
		// are already typed. Only source bindings need schema migration.
		if build.Debug && len(se.RawDataBinding) == 0 {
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
				data, ok := defaults[binding.RegistraionKey]
				if !ok {
					var err error
					data.schema, err = go_binding.RegisteredSchema(binding.RegistraionKey, typ)
					if err != nil {
						slog.Error("invalid component metadata", "key", binding.RegistraionKey, "error", err)
						continue
					}
					data.initial, err = go_binding.DefaultsFor(data.schema, typ)
					if err != nil {
						slog.Error("invalid component defaults", "key", binding.RegistraionKey, "error", err)
						continue
					}
					defaults[binding.RegistraionKey] = data
				}
				fields, err := data.schema.Migrate(binding.Version, binding.Fields)
				if err != nil {
					slog.Error("cannot migrate binding", "entity", se.Id, "key", binding.RegistraionKey, "error", err)
					continue
				}
				nb := reflect.New(typ).Elem()
				nb.Set(data.initial)
				// A cached default can contain slices several levels down.
				for _, f := range data.schema.Fields {
					if _, saved := fields[f.Name]; !saved && f.Composite() {
						dst := go_binding.FieldValue(nb, f.Name)
						dst.SetZero()
						if err := go_binding.ApplyDefault(dst, f); err != nil {
							slog.Error("invalid component default", "error", err)
							continue bindings
						}
					}
				}
				for k, v := range fields {
					if err := go_binding.AssignField(nb, data.schema, k, v); err != nil {
						slog.Error("invalid binding", "entity", se.Id, "key", binding.RegistraionKey, "field", k, "error", err)
						continue bindings
					}
				}
				if reflect.TypeOf(b).Kind() == reflect.Pointer {
					nb = nb.Addr()
				}
				if !bindings.Bind(host, e, nb.Interface()) {
					slog.Error("invalid component registration", "key", binding.RegistraionKey)
				} else if cfg, ok := nb.Interface().(dynamicSurface); ok {
					dynamic = dynamic || cfg.UsesDynamicTextures()
					if vt, ok := cfg.(terrainWriter); ok {
						writer = writer || vt.WritesTerrainVT()
					}
				} else if cfg, ok := nb.Interface().(meshInitializer); ok {
					needsMesh = needsMesh || cfg.RequiresMeshOnInit()
				} else if cfg, ok := nb.Interface().(spatialBounds); ok {
					bounds = cfg
				}
			}
		} else {
			for i := range se.RawDataBinding {
				if !bindings.Bind(host, e, se.RawDataBinding[i]) {
					slog.Error("unregistered component or invalid entity data",
						"type", reflect.TypeOf(se.RawDataBinding[i]))
				} else if cfg, ok := se.RawDataBinding[i].(dynamicSurface); ok {
					dynamic = dynamic || cfg.UsesDynamicTextures()
					if vt, ok := cfg.(terrainWriter); ok {
						writer = writer || vt.WritesTerrainVT()
					}
				} else if cfg, ok := se.RawDataBinding[i].(meshInitializer); ok {
					needsMesh = needsMesh || cfg.RequiresMeshOnInit()
				} else if cfg, ok := se.RawDataBinding[i].(spatialBounds); ok {
					bounds = cfg
				}
			}
		}
		if se.Mesh != "" {
			if writer {
				e.AddNamedData(engine.TextureWriterMeshKey, se.Mesh)
			}
			if item, ok := deferSpatialDrawing(e, se, bounds); ok && !dynamic && !needsMesh {
				// HLOD may never admit the detail mesh. Resolve its live writer
				// material before Init without queuing the geometry for drawing.
				if writer && item.lod != nil {
					pending, err := prepareSurface(e, host, se, false, false)
					if err != nil {
						slog.Error("failed to prepare HLOD writer", "entity", se.Id, "error", err)
					} else {
						pending.ShaderData.Deactivate()
						item.pending = pending
					}
				}
				spatial = append(spatial, item)
			} else if _, err := setupEntityFromDescription(e, host, se, &models, dynamic); err != nil {
				slog.Error("failed to load entity drawing", "entity", se.Id, "error", err)
			}
		}
		for i := range se.Children {
			proc(&se.Children[i], e)
		}
	}
	for i := range s.Entities {
		proc(&s.Entities[i], nil)
	}
	watchSpatialDrawings(host, spatial)
	bindings.Finish(host)
	res.Navigation = host.Navigation()
	return res
}

// ResolveTextures fills trailing material slots after positional Stage overrides.
// A diffuse-only override, for example, inherits the other PBR maps.
func ResolveTextures(mat *rendering.Material, overrides []*rendering.Texture) []*rendering.Texture {
	if len(overrides) == 0 {
		return mat.Textures
	}
	if len(overrides) < len(mat.Textures) {
		return append(overrides, mat.Textures[len(overrides):]...)
	}
	return overrides
}

// Choose a private sampler table before queuing the draw. Component Init can
// be deferred until after its first frame when a Stage loads during gameplay.
type meshInitializer interface{ RequiresMeshOnInit() bool }
type dynamicSurface interface{ UsesDynamicTextures() bool }
type terrainWriter interface{ WritesTerrainVT() bool }

const dynamicMaterialKey = engine.DynamicMaterialKey

// BindTextureSlot connects a component opting into UsesDynamicTextures to a
// sampler on its own Stage surface. Pass nil to restore the original texture.
func BindTextureSlot(e *engine.Entity, host *engine.Host, slot int) (func(*rendering.Texture), error) {
	for _, v := range e.NamedData(dynamicMaterialKey) {
		if mat, ok := v.(*rendering.Material); ok {
			return host.Drawings.BindTextureSlot(mat, slot)
		}
	}
	return nil, errors.New("texture output requires a Stage mesh on this entity")
}

func SetupEntityFromDescription(e *engine.Entity, host *engine.Host, se *EntityDescription) (*engine.Entity, error) {
	return SetupEntityFromDescriptionWithReader(e, host, se, nil)
}

// SetupEntityFromDescriptionWithReader shares decoded geometry across adjacent
// parts of a model. Use one reader per synchronous load of a Stage snapshot.
// A nil reader loads just this entity.
func SetupEntityFromDescriptionWithReader(e *engine.Entity, host *engine.Host, se *EntityDescription, models *kaiju_mesh.MeshReader) (*engine.Entity, error) {
	return SetupMeshWithTextures(e, host, se, models, false)
}

// SetupMeshWithTextures lets a production capture opt in to the same
// private texture bindings a runtime Stage uses for dynamic surfaces.
func SetupMeshWithTextures(e *engine.Entity, host *engine.Host, se *EntityDescription, models *kaiju_mesh.MeshReader, dynamic bool) (*engine.Entity, error) {
	if models == nil {
		models = new(kaiju_mesh.MeshReader)
	}
	return setupEntityFromDescription(e, host, se, models, dynamic)
}

func setupEntityFromDescription(e *engine.Entity, host *engine.Host, se *EntityDescription, models *kaiju_mesh.MeshReader, dynamic bool) (*engine.Entity, error) {
	if _, err := setupDrawing(e, host, se, models, dynamic, false); err != nil {
		return nil, err
	}
	return e, nil
}

func setupDrawing(e *engine.Entity, host *engine.Host, se *EntityDescription, models *kaiju_mesh.MeshReader, dynamic, proxy bool) (rendering.DrawInstance, error) {
	mesh, err := loadDrawingMesh(host, se.Mesh, models)
	if err != nil {
		return nil, err
	}
	draw, err := prepareSurface(e, host, se, dynamic, proxy)
	if err != nil {
		return nil, err
	}
	draw.Mesh = instantiateMesh(host, e, mesh, draw.ShaderData)
	if view, ok := host.RenderViews.Default(); ok && !draw.Mesh.HasMorphs() && draw.Material.IsLit && draw.ShaderData.SkinningHeader() == nil {
		opts := view.Options()
		if opts.ActiveProbeField() != nil && !shader_data_registry.StandardShaderDataFlagsTest(draw.ShaderData, shader_data_registry.ShaderDataStandardFlagNoBakedGI) {
			draw.Mesh = host.MeshCache().ProbeReceiver(mesh, opts, e.Transform.WorldMatrix(), func() ([]rendering.Vertex, []uint32) {
				km, _ := readDrawingMesh(host, se.Mesh, models)
				return km.Verts, km.Indexes
			})
		}
	}
	host.Drawings.AddDrawing(*draw)
	return draw.ShaderData, nil
}

func instantiateMesh(host *engine.Host, e *engine.Entity, mesh *rendering.Mesh, sd rendering.DrawInstance) *rendering.Mesh {
	instance := host.MeshCache().Instantiate(mesh, sd.SkinningHeader(), &e.Transform, host.WorkGroup())
	if instance.HasMorphs() {
		e.AddNamedData(kaiju_mesh.MorphMeshKey, instance)
	}
	return instance
}

func loadDrawingMesh(host *engine.Host, meshId string, models *kaiju_mesh.MeshReader) (*rendering.Mesh, error) {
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
		km, err := readDrawingMesh(host, meshId, models)
		if err != nil {
			slog.Error("failed to deserialize the mesh data", "id", meshId, "error", err)
			return nil, err
		}
		mesh = km.CachedMesh(host.MeshCache(), meshId)
	}
	return mesh, nil
}

func readDrawingMesh(host *engine.Host, meshId string, models *kaiju_mesh.MeshReader) (kaiju_mesh.KaijuMesh, error) {
	if kaiju_mesh.ParseMeshRef(meshId).Key == "" {
		if verts, indices, ok := rendering.BuiltInMeshData(meshId); ok {
			return kaiju_mesh.KaijuMesh{Verts: verts, Indexes: indices}, nil
		}
	}
	return models.Read(meshId, host)
}

func prepareSurface(e *engine.Entity, host *engine.Host, se *EntityDescription, dynamic, proxy bool) (*rendering.Drawing, error) {
	ad := host.AssetDatabase()
	materialId := se.Material
	textureIds := se.Textures
	if materialId == "" {
		slog.Warn("no material provided for SpawnMesh, will use fallback material")
		materialId = assets.MaterialDefinitionBasic
	}
	mat, err := host.MaterialCache().Material(materialId)
	if err != nil {
		slog.Error("failed to create the standard material", "error", err)
		return nil, err
	}
	texs := make([]*rendering.Texture, 0, len(textureIds))
	for i := range textureIds {
		if def, err := mat.VirtualOverride(host.TextureCache(), i, textureIds[i]); err != nil {
			return nil, err
		} else if def != nil {
			texs = append(texs, def)
			continue
		}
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
	texs = ResolveTextures(mat, texs)
	if len(texs) == 0 {
		tex, err := host.TextureCache().Texture(assets.TextureSquare,
			textures.TextureFilterLinear)
		if err != nil {
			slog.Error("failed to create the default texture", "error", err)
		}
		texs = append(texs, tex)
	}
	if dynamic {
		mat = mat.DynamicInstance(texs)
	} else {
		mat = mat.CreateInstance(texs)
	}
	sd := shader_data_registry.CreateForShader(mat.Shader)
	if err := ApplyShaderData(sd, se.ShaderData); err != nil {
		if sd != nil {
			sd.Destroy()
		}
		return nil, err
	}
	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		for i := range texs {
			texs[i].DelayedCreate(device)
		}
	})
	draw := rendering.Drawing{
		Material:   mat,
		ShaderData: sd,
		Transform:  &e.Transform,
		ViewCuller: &host.Cameras.Primary,
	}
	if proxy {
		// Keep the proxy out of ShaderData and writer lookups. It is
		// controlled by its whole region, independently of the source draw.
		e.AddNamedData(HLODProxyKey, sd)
	} else {
		if dynamic || len(e.NamedData(engine.TextureWriterMeshKey)) != 0 {
			e.AddNamedData(dynamicMaterialKey, mat)
		}
		e.StoreShaderData(sd)
	}
	e.OnDestroy.Add(func() { sd.Destroy() })
	return &draw, nil
}
