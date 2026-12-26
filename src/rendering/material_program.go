package rendering

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/build"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/dxil"
	"kaijuengine.com/rendering/vulkan_const"
)

const MaterialProgramVersion = 1

// MaterialProgram is the portable document's cooked Vulkan payload. One
// material asset contains just the mesh variant it requests. The three CSM
// pipelines share one shadow program and the surface's instance record.
type MaterialProgram struct {
	Version int
	// AlphaCutoff is the base-map coverage threshold for masked ray hits.
	AlphaCutoff    float32 `json:",omitempty"`
	Surface        MaterialModule
	UniformSurface *MaterialModule `json:",omitempty"`
	Shadow         *MaterialModule `json:",omitempty"`
	Picking        *MaterialModule `json:",omitempty"`
	Motion         *MaterialModule `json:",omitempty"`
	MotionTime     bool            `json:",omitempty"`
	MotionView     bool            `json:",omitempty"`
	MotionLight    bool            `json:",omitempty"`
}

type MaterialModule struct {
	Shader           ShaderData
	Vertex, Fragment []byte
}

type materialModules struct {
	vertex, fragment []byte
}

func (s *Shader) loadStudioDXIL(vs, fs []byte) error {
	v, err := dxil.Compile(vs, "Vertex")
	if err != nil {
		return fmt.Errorf("%s vertex: %w", s.data.Name, err)
	}
	f, err := dxil.CompileFragment(fs, vs)
	if err != nil {
		return fmt.Errorf("%s fragment: %w", s.data.Name, err)
	}
	return s.setFrameProgram(v, f)
}

// MaterialRecord builds the host layout before optimization. A depth variant
// may eliminate any subset of these attributes, including all color inputs.
func MaterialRecord(fields []ShaderProperty) (*ShaderInstanceLayout, error) {
	r := modelRecord()
	for i, p := range fields {
		if p.Location != uint32(i+12) || p.Location >= maxAttributeSlots || propertyWidth(p.Type) == 0 {
			return nil, fmt.Errorf("material field %q: invalid %s at location %d", p.ID, p.Type, p.Location)
		}
		r.appendField(p.Type)
	}
	return r, nil
}

func (m *MaterialModule) bind(picking bool) (ShaderData, error) {
	sd := m.Shader
	recordOK := sd.DrawInstanceData == "" && sd.PropertyVersion == ShaderPropertyVersion
	if picking {
		recordOK = sd.DrawInstanceData == "material_pick" && sd.PropertyVersion == 0 && len(sd.Properties) == 0
	}
	if !strings.HasPrefix(sd.Name, "material/") || !recordOK || sd.LayoutVersion != ShaderLayoutVersion ||
		sd.VertexSpv == "" || sd.FragmentSpv == "" || sd.ComputeSpv != "" || sd.GeometrySpv != "" || sd.TessellationControlSpv != "" || sd.TessellationEvaluationSpv != "" || len(sd.LayoutGroups) != 2 {
		return ShaderData{}, fmt.Errorf("invalid compiled material shader %q", sd.Name)
	}
	sd.modules = &materialModules{m.Vertex, m.Fragment}
	c := sd.Compile()
	if err := c.validateInterface(); err != nil {
		return ShaderData{}, err
	}
	if !picking {
		record, err := MaterialRecord(sd.Properties)
		if err != nil || !reflect.DeepEqual(record, sd.InstanceLayout) || slices.ContainsFunc(sd.Properties, func(p ShaderProperty) bool { return !p.Parameter }) {
			return ShaderData{}, fmt.Errorf("%s: invalid parameter layout", sd.Name)
		}
	}
	if _, err := c.readStage(nil, "Vertex", c.Vertex); err != nil {
		return ShaderData{}, err
	}
	if _, err := c.readStage(nil, "Fragment", c.Fragment); err != nil {
		return ShaderData{}, err
	}
	return sd, nil
}

func (d *MaterialData) programs() (ShaderData, ShaderData, error) {
	var empty ShaderData
	p := d.Program
	if p == nil || p.Version != MaterialProgramVersion || !(p.AlphaCutoff >= 0 && p.AlphaCutoff <= 1) || d.Shader != "" || d.MotionShader != "" ||
		d.CastsShadows != (p.Shadow != nil) || (p.Motion == nil && (p.MotionTime || p.MotionView || p.MotionLight)) {
		return empty, empty, fmt.Errorf("invalid material program version, shader or shadow configuration")
	}
	surface, err := p.Surface.bind(false)
	if err != nil {
		return empty, empty, err
	}
	data := surface.Compile()
	n := data.DescriptorCount(1, vulkan_const.DescriptorTypeCombinedImageSampler)
	// An opaque variant can optimize away its only sample (e.g. opacity).
	if (n != 0 && n != len(d.Textures)) || len(surface.SamplerLabels) != len(d.Textures) {
		return empty, empty, fmt.Errorf("%s: shader expects %d texture bindings, got %d", surface.Name, n, len(d.Textures))
	}
	for i, t := range d.Textures {
		if t.Texture == "" || t.Label == "" || t.Label != surface.SamplerLabels[i] || slices.Contains(surface.SamplerLabels[:i], t.Label) || (t.Filter != "Linear" && t.Filter != "Nearest") {
			return empty, empty, fmt.Errorf("%s: invalid texture slot %d", surface.Name, i)
		}
	}
	if p.Shadow == nil {
		return surface, empty, nil
	}
	shadow, err := p.Shadow.bind(false)
	if err != nil {
		return empty, empty, err
	}
	sc := shadow.Compile()
	if shadow.Name != surface.Name+"/shadow" || !reflect.DeepEqual(surface.InstanceLayout, shadow.InstanceLayout) ||
		!slices.Equal(surface.SamplerLabels, shadow.SamplerLabels) || !sameParameterSlots(surface.Properties, shadow.Properties) ||
		!sameBufferRecords(data.DrawBuffers(), sc.DrawBuffers()) || sc.DescriptorCount(1, vulkan_const.DescriptorTypeCombinedImageSampler) > len(d.Textures) {
		return empty, empty, fmt.Errorf("%s: incompatible shadow program", surface.Name)
	}
	return surface, shadow, nil
}

func sameParameterSlots(a, b []ShaderProperty) bool {
	return slices.EqualFunc(a, b, func(x, y ShaderProperty) bool {
		return x.ID == y.ID && x.Location == y.Location && x.Type == y.Type && x.Color == y.Color && x.Boolean == y.Boolean
	})
}

func (d *MaterialData) pickingProgram(surface ShaderData) (ShaderData, error) {
	p, err := d.Program.Picking.bind(true)
	if err != nil {
		return ShaderData{}, err
	}
	expected := *surface.InstanceLayout
	expected.Attributes = slices.Clone(expected.Attributes)
	expected.appendField("uint")
	sd, pc := surface.Compile(), p.Compile()
	if p.Name != surface.Name+"/pick" || !reflect.DeepEqual(p.InstanceLayout, &expected) ||
		!sameBufferRecords(sd.DrawBuffers(), pc.DrawBuffers()) || !slices.Equal(surface.SamplerLabels, p.SamplerLabels) {
		return ShaderData{}, fmt.Errorf("%s: incompatible picking program", surface.Name)
	}
	return p, nil
}

// ValidateProgram checks a cooked material, including its binary hashes,
// without needing a GPU or resolving project assets.
func (d *MaterialData) ValidateProgram() error {
	surface, _, err := d.programs()
	if err == nil && d.Program.UniformSurface != nil {
		_, err = d.Program.uniformSurface(surface)
	}
	if err == nil && d.Program.Motion != nil {
		_, err = d.motionProgram(surface)
	}
	if err == nil && d.Program.Picking != nil {
		_, err = d.pickingProgram(surface)
	}
	return err
}

var materialShadowPasses = [MaxCascades]string{"light_depth.renderpass", "light_depth_csm1.renderpass", "light_depth_csm2.renderpass"}

func (d *MaterialData) compileProgram(db assets.Database, device *GPUDevice, copyShader bool) (*Material, error) {
	surface, shadow, err := d.programs()
	if err != nil {
		return nil, err
	}
	if CookUniformMaps && d.Program.UniformSurface != nil && device.LogicalDevice.backend == nil {
		surface, err = d.Program.uniformSurface(surface)
		if err != nil {
			return nil, err
		}
	}
	root, err := d.CompileShader(db, device, surface, copyShader)
	if err != nil {
		return nil, err
	}
	if p := d.Program; p.Motion != nil {
		sd, err := d.motionProgram(surface)
		if err != nil {
			return nil, err
		}
		if err := root.compileMotion(db, device, sd, p.MotionTime, p.MotionView, p.MotionLight); err != nil {
			return nil, err
		}
	}
	if build.Editor && d.Program.Picking != nil {
		sd, err := d.pickingProgram(surface)
		if err != nil {
			return nil, err
		}
		// Stage reads one ID buffer. Share its depth test with native meshes and markers.
		pick := MaterialData{TwoSided: d.TwoSided, RenderPass: "editor_pick.renderpass", ShaderPipeline: "editor_pick.shaderpipeline"}
		root.pickingVariant, err = pick.CompileShader(db, device, sd, copyShader)
		if err != nil {
			return nil, err
		}
		root.pickingVariant.Id = sd.Name
		// Reuse the cooked coverage shader (including deformation and cutouts)
		// with the selection group in place of the object ID.
		selection := MaterialData{TwoSided: d.TwoSided, RenderPass: "editor_selection.renderpass", ShaderPipeline: "editor_selection.shaderpipeline"}
		root.selectionVariant, err = selection.CompileShader(db, device, sd, copyShader)
		if err != nil {
			return nil, err
		}
		root.selectionVariant.Id = sd.Name + "/selection"
	}
	if !d.CastsShadows {
		return root, nil
	}
	for i, pass := range materialShadowPasses {
		depth := MaterialData{TwoSided: d.TwoSided, RenderPass: pass, ShaderPipeline: "light_depth_masked.shaderpipeline"}
		variant, err := depth.CompileShader(db, device, shadow, copyShader)
		if err != nil {
			return nil, fmt.Errorf("shadow cascade %d: %w", i, err)
		}
		variant.Id = shadow.Name + "/" + pass
		root.shadowVariants[i] = variant
	}
	return root, nil
}

// InstallProgram accepts a freshly built program without writing intermediate
// assets. A saved package can instead be loaded via MaterialCache.Material.
// Installed data belongs to the cache and must be treated as immutable.
func (m *MaterialCache) InstallProgram(d MaterialData) (*Material, error) {
	if d.Program == nil || d.PrepassMaterial != "" || len(d.ViewModeOverrides) != 0 {
		return nil, fmt.Errorf("expected a self-contained material program")
	}
	id := d.Program.Surface.Shader.Name
	return m.onDevice(func(device *GPUDevice) (*Material, error) {
		if _, found := m.FindMaterial(id); found {
			return nil, fmt.Errorf("%s already installed, use ReloadProgram", id)
		}
		mat, err := d.Compile(m.assetDatabase, device)
		if err != nil {
			return nil, err
		}
		mat.Id = id
		if m.AddMaterial(mat) != mat {
			return nil, fmt.Errorf("%s already installed", id)
		}
		return mat, nil
	})
}

// ReloadProgram queues a compatible shader edit. Use MaterialCache.ReplaceProgram
// to accept structural edits and synchronously check pipeline creation.
func (m *Material) ReloadProgram(cache *ShaderCache, d MaterialData) error {
	if cache == nil {
		return fmt.Errorf("missing shader cache")
	}
	batch, err := m.reloadBatch(d)
	if err != nil {
		return err
	}
	return cache.ReloadShaders(batch...)
}

func (m *Material) reloadBatch(d MaterialData) ([]ShaderDataCompiled, error) {
	surface, shadow, err := d.programs()
	if err != nil {
		return nil, err
	}
	root := m.SelectRoot()
	if root.Shader == nil || !root.matchesProgram(d) || root.shaderInfo.Name != surface.Name ||
		root.IsLit != d.IsLit || root.CastsShadows != d.CastsShadows || root.ReceivesShadows != d.ReceivesShadows ||
		!slices.Equal(root.shaderInfo.SamplerLabels, surface.SamplerLabels) {
		return nil, fmt.Errorf("%s: incompatible material definition", surface.Name)
	}
	if root.shaderInfo.uniformMaps {
		surface, err = d.Program.uniformSurface(surface)
		if err != nil {
			return nil, err
		}
	}
	batch := []ShaderDataCompiled{surface.Compile()}
	if (root.motionVariant != nil) != (d.Program.Motion != nil) {
		return nil, fmt.Errorf("%s: changed motion configuration", surface.Name)
	}
	if v := root.motionVariant; v != nil {
		if v.motionTime != d.Program.MotionTime || v.motionView != d.Program.MotionView || v.motionLight != d.Program.MotionLight {
			return nil, fmt.Errorf("%s: changed motion inputs", surface.Name)
		}
		motion, err := d.motionProgram(surface)
		if err != nil {
			return nil, err
		}
		batch = append(batch, motion.Compile())
	}
	if d.CastsShadows {
		batch = append(batch, shadow.Compile())
	}
	if build.Editor {
		if (root.pickingVariant != nil) != (d.Program.Picking != nil) {
			return nil, fmt.Errorf("%s: changed picking configuration", surface.Name)
		}
		if d.Program.Picking != nil {
			pick, err := d.pickingProgram(surface)
			if err != nil {
				return nil, err
			}
			batch = append(batch, pick.Compile())
		}
	}
	return batch, nil
}

// NewInstance owns its parameter overrides. Texture sets remain shared by
// material and mesh groups, independently of per-object values.
func (m *Material) NewInstance() (*PropertyDrawInstance, error) {
	if m != nil && m.Shader != nil {
		if d := m.Shader.NewPropertyDrawInstance(); d != nil {
			return d, nil
		}
	}
	return nil, fmt.Errorf("material has no reflected instance schema")
}

func (m *Material) WithTexture(id string, texture *Texture) (*Material, error) {
	if m == nil || texture == nil {
		return nil, fmt.Errorf("expected material and texture")
	}
	labels := m.shaderInfo.SamplerLabels
	if len(labels) != len(m.Textures) {
		return nil, fmt.Errorf("invalid texture set")
	}
	i := slices.Index(labels, id)
	if i < 0 {
		return nil, fmt.Errorf("unknown material texture %q", id)
	}
	slots := slices.Clone(m.Textures)
	slots[i] = texture
	return m.CreateInstance(slots), nil
}
