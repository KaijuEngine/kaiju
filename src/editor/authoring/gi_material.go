// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
	"kaijuengine.com/rendering/textures"
)

// GISurface is the linear, view-independent material response at a bake hit.
type GISurface = terrainvt.BakeSurface

type GISurfacePoint = terrainvt.BakePoint

type GIMaterial struct {
	GISurface
	Cutoff         matrix.Float
	TwoSided       bool
	Sample         func(GISurfacePoint) GISurface
	displace       func(GISurfacePoint) GISurface
	DependencyHash string
}

// ResolveGIMaterial reads source and overrides once. Nothing in Sample needs a
// host, an active viewport, access to the asset database or a graphics device.
func (d *Document) ResolveGIMaterial(e stages.EntityDescription, preview bool) (GIMaterial, []string, error) {
	return (&giMaterialResolver{Document: d}).resolve(e, preview)
}

type giSamplerKey struct{ texture, filter string }

type giSamplerEntry struct {
	sample terrainvt.TextureSample
	digest string
}

// Keep samplers local to one scene snapshot. Overrides such as a tint can
// produce thousands of distinct materials backed by the same few textures.
type giMaterialResolver struct {
	*Document
	samplers map[giSamplerKey]giSamplerEntry
}

func (d *giMaterialResolver) resolve(e stages.EntityDescription, preview bool) (GIMaterial, []string, error) {
	deps := map[string]string{}
	mat, err := d.giMaterial(e, deps)
	var warnings []string
	if err != nil {
		err = fmt.Errorf("entity %q (%s), material %q: %w", e.Name, e.Id, e.Material, err)
		if !preview {
			return GIMaterial{}, nil, err
		}
		warnings = append(warnings, err.Error()+"; using opaque neutral gray for preview")
		mat = GIMaterial{GISurface: GISurface{Color: matrix.Vec3{.5, .5, .5}, Opacity: 1}}
	}
	if mat.Sample != nil {
		mat.GISurface = mat.Sample(GISurfacePoint{Color: matrix.Vec4{1, 1, 1, 1}})
	}
	// Stage files store overrides by name and can turn nil slices into empty
	// ones. Hash the same semantic inputs before save and after reopening.
	fields := make(map[string]any, len(e.ShaderData))
	for _, field := range e.ShaderData {
		fields[field.Name] = field.Value
	}
	if len(e.Textures) == 0 {
		e.Textures = nil
	}
	data, err := json.Marshal([]any{e.Material, fields, e.Textures, deps})
	if err != nil {
		return GIMaterial{}, nil, err
	}
	mat.DependencyHash = ms.Digest(data)
	return mat, warnings, nil
}

func (d *giMaterialResolver) giMaterial(e stages.EntityDescription, deps map[string]string) (GIMaterial, error) {
	switch e.Material {
	case "", assets.MaterialDefinitionPBROpaque, assets.MaterialDefinitionPBR, assets.MaterialDefinitionBasic, assets.MaterialDefinitionBasicTransparent, assets.MaterialDefinitionUnlit, assets.MaterialDefinitionUnlitTransparent, "pbr_masked.material", "pbr_transparent.material":
		return d.giStockMaterial(e, deps)
	}
	state, _, _, err := d.OpenStudio(e.Material)
	if err != nil {
		return GIMaterial{}, err
	}
	program, slots, err := state.CompileBakeInputs()
	if err != nil {
		return GIMaterial{}, err
	}
	// Public texture overrides index the runtime array, which can include
	// channels absent from the bake. Match by texture and sampler identity.
	live, err := m.Compile(state.Doc)
	if err != nil {
		return GIMaterial{}, err
	}
	layout, err := live.RendererLayout()
	if err != nil {
		return GIMaterial{}, err
	}
	samples := make([]terrainvt.TextureSample, len(slots))
	for i, slot := range slots {
		key := slot.Texture.Asset
		for j, old := range layout.Samplers {
			if old.Texture.Name == slot.Texture.Name && old.Sampler.Name == slot.Sampler.Name && j < len(e.Textures) && e.Textures[j] != "" {
				key = e.Textures[j]
				break
			}
		}
		samples[i], err = d.giSampler(key, slot.Sampler.Asset, deps)
		if err != nil {
			return GIMaterial{}, fmt.Errorf("texture %s: %w", slot.Texture.Name, err)
		}
	}
	// Include bake-only parameters here. They deliberately have no binding
	// in the live shader and hence no draw-instance property to look up.
	values := map[string]any{}
	overrides := make(map[string]any, len(e.ShaderData))
	for _, field := range e.ShaderData {
		overrides[field.Name] = field.Value
	}
	for _, op := range program.Instructions {
		if op.Op != "param" || op.Type == m.Texture2D || op.Type == m.ColorTexture || op.Type == m.Sampler {
			continue
		}
		p := ms.Parameter(&state.Doc, op.Name)
		var defaults matrix.Vec4
		copy(defaults[:], p.Default)
		values[p.ID] = defaults
		if raw, ok := overrides[p.ID]; ok {
			for _, a := range layout.Attributes {
				if a.Name == p.ID {
					field := rendering.ShaderProperty{ID: a.Name, Type: a.Type, Color: a.Color, Boolean: a.Boolean}
					values[p.ID], err = field.Value(raw)
					if err != nil {
						return GIMaterial{}, err
					}
					break
				}
			}
		}
	}
	// Only selected expressions contribute. Dragging nodes in the editor or
	// changing an unrelated live shader branch should not invalidate lighting.
	graph, err := json.Marshal([]any{program, slots, values, state.Blend, state.Cutoff, state.TwoSided})
	if err != nil {
		return GIMaterial{}, err
	}
	deps["graph"] = ms.Digest(graph)
	surface, vertex := program.SplitPosition(slots)
	lookup := func(id string) (any, bool) { v, ok := values[id]; return v, ok }
	writer, err := terrainvt.CompileBakeWriter(&surface, lookup, samples)
	if err != nil {
		return GIMaterial{}, err
	}
	mat := GIMaterial{Sample: writer, TwoSided: state.TwoSided}
	if len(vertex.Outputs) != 0 {
		mat.displace, err = terrainvt.CompileBakeWriter(&vertex, lookup, samples)
		if err != nil {
			return GIMaterial{}, err
		}
	}
	if state.Blend == "masked" {
		mat.Cutoff = state.Cutoff
	}
	return mat, nil
}

// Each displaced instance owns its vertex array. A graph can depend on world
// coordinates as well as varying per-instance uniform values.
func (m GIMaterial) displacedVertices(ctx context.Context, model matrix.Mat4, vertices []rendering.Vertex) ([]rendering.Vertex, error) {
	inv := model.Inverted()
	transpose := inv.Transpose()
	result := slices.Clone(vertices)
	for i := range result {
		if i%1024 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		v := &result[i]
		n := matrix.Mat4MultiplyVec4(transpose, matrix.Vec4{v.Normal[0], v.Normal[1], v.Normal[2], 0})
		normal := matrix.Vec3(n[:3])
		if normal.Length() > 0 {
			normal = normal.Normal()
		}
		v.Position = m.displace(GISurfacePoint{
			UV: v.UV0, Position: model.TransformPoint(v.Position), Normal: normal, Color: matrix.Vec4FromArray(v.Color),
			ObjectPosition: v.Position, ObjectNormal: v.Normal,
		}).ObjectPosition
		if v.Position.IsNaN() || v.Position.IsInf(0) {
			return nil, fmt.Errorf("bake_position produced non-finite coordinates at vertex %d", i)
		}
	}
	return result, nil
}

func (d *giMaterialResolver) giSampler(key, filter string, deps map[string]string) (terrainvt.TextureSample, error) {
	if key == assets.TextureSquare {
		return func(matrix.Vec2, matrix.Float) matrix.Vec4 { return matrix.Vec4{1, 1, 1, 1} }, nil
	}
	k := giSamplerKey{key, filter}
	if entry, ok := d.samplers[k]; ok {
		// Each material's fingerprint must include the texture even when
		// a previous material performed the file read.
		if entry.digest != "" {
			id := ms.TextureID(key)
			if prev, ok := deps[id]; ok && prev != entry.digest {
				return nil, fmt.Errorf("conflicting reads of bake input %s", id)
			}
			deps[id] = entry.digest
		}
		return entry.sample, nil
	}
	raw, assetFilter, err := d.studioTextureSource(key, deps)
	if err != nil {
		return nil, err
	}
	if assetFilter != "" {
		filter = assetFilter
	}
	var data textures.TextureData
	if textures.IsSVG(raw) {
		data, err = textures.ReadSVG(raw, 0, 0)
	} else {
		data, err = textures.ReadBaked(raw)
	}
	if err != nil {
		return nil, err
	}
	sample, err := rendering.NewBakeTextureSampler(data, strings.EqualFold(filter, "nearest"))
	if err == nil && d.samplers != nil {
		d.samplers[k] = giSamplerEntry{sample, deps[ms.TextureID(key)]}
	}
	return sample, err
}

func (d *giMaterialResolver) giStockMaterial(e stages.EntityDescription, deps map[string]string) (GIMaterial, error) {
	tint := matrix.Vec4{1, 1, 1, 1}
	factors := matrix.Vec4{1, 1, 0, 1}
	for _, f := range e.ShaderData {
		if f.Name != "Color" && f.Name != "VertColors" && f.Name != "MeRoEmAo" {
			continue
		}
		field := rendering.ShaderProperty{ID: f.Name, Type: "vec4"}
		value, err := field.Value(f.Value)
		if err != nil {
			return GIMaterial{}, err
		}
		if f.Name == "MeRoEmAo" {
			factors = value.(matrix.Vec4)
		} else {
			tint = value.(matrix.Vec4)
		}
	}
	var slots [4]terrainvt.TextureSample
	pbr := strings.HasPrefix(e.Material, "pbr")
	for i, key := range e.Textures {
		if i >= len(slots) || key == "" || i == 1 || i > 0 && !pbr || i == 3 && factors[2] == 0 {
			continue
		}
		sample, err := d.giSampler(key, "linear", deps)
		if err != nil {
			return GIMaterial{}, err
		}
		slots[i] = sample
	}
	var mat GIMaterial
	if e.Material == "pbr_masked.material" {
		mat.Cutoff = .5
	}
	mat.Sample = func(p GISurfacePoint) GISurface {
		var s GISurface
		s.Normal = p.Normal
		base := matrix.Vec4{1, 1, 1, 1}
		if slots[0] != nil {
			base = slots[0](p.UV, 0)
		}
		for i := range 3 {
			x := base[i]
			if pbr {
				x = giLinear(x)
			}
			s.Color[i] = min(1, max(0, x*tint[i]*p.Color[i]))
		}
		s.Opacity = base[3] * tint[3] * p.Color[3]
		if slots[2] != nil {
			s.Metallic = min(1, max(0, slots[2](p.UV, 0)[2]*factors[0]))
		}
		if slots[3] != nil {
			em := slots[3](p.UV, 0)
			for i := range 3 {
				s.Emission[i] = giLinear(em[i]) * max(0, factors[2])
			}
		}
		return s
	}
	return mat, nil
}

func giLinear(x matrix.Float) matrix.Float {
	if x <= .04045 {
		return x / 12.92
	}
	return matrix.Pow((x+.055)/1.055, 2.4)
}
