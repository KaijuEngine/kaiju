/******************************************************************************/
/* material.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"weak"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"
)

type Material struct {
	dynamicTextures *dynamicTextures
	orderedUI       *Material
	programConfig   *materialProgramConfig
	Id              string
	shaderInfo      ShaderDataCompiled
	renderPass      *RenderPass
	pipelineInfo    ShaderPipelineDataCompiled
	Shader          *Shader
	Textures        []*Texture
	Instances       map[MaterialInstanceKey]*Material
	// A removed slot can leave multiple live objects with the same key.
	// Keep their bindings current without retaining abandoned instances.
	aliases map[weak.Pointer[Material]]MaterialInstanceKey
	// Private surfaces must follow structural reloads without pinning their
	// streamed textures in the instance cache.
	dynamicInstances          []weak.Pointer[Material]
	ViewModeOverrides         map[RenderViewMode]*Material
	Root                      weak.Pointer[Material]
	PrepassMaterial           weak.Pointer[Material]
	shadowVariants            [MaxCascades]*Material
	pickingVariant            *Material
	selectionVariant          *Material
	motionVariant             *Material
	motionTime, motionView    bool
	motionLight               bool
	viewModePipelineMaterials map[RenderViewMode]*Material
	mutex                     sync.Mutex
	IsLit                     bool
	ReceivesShadows           bool
	CastsShadows              bool
}

// Keep only the external bindings. Retaining MaterialData here would also
// keep every old copy of the inline shader modules alive after hot reload.
type materialProgramConfig struct {
	virtual                           []VirtualTextureBinding
	feedback                          bool
	sentinel                          *Texture
	pass, pipeline, prepass, topology string
	twoSided                          bool
	textures                          []MaterialTextureData
	overrides                         map[string]string
}

func (m *Material) matchesProgram(d MaterialData) bool {
	c := m.programConfig
	return c != nil && c.pass == d.RenderPass && c.topology == d.Topology && c.pipeline == d.ShaderPipeline && c.twoSided == d.TwoSided &&
		c.prepass == d.PrepassMaterial && slices.Equal(c.textures, d.Textures) &&
		maps.Equal(c.overrides, d.ViewModeOverrides) && d.Program != nil &&
		slices.Equal(c.virtual, d.Program.VirtualTextures)
}

func (m *Material) RenderPass() *RenderPass { return m.renderPass }

// IsTransparent uses the actual render target, including for materials stored
// by UUID. Only unresolved references have to rely on the legacy asset name.
func (m *Material) IsTransparent() bool {
	if m.renderPass == nil {
		return strings.Contains(m.Id, "_transparent")
	}
	switch m.renderPass.construction.Name {
	case "transparent", "ui_transparent", "ui_css", "vfx_reduced", "vfx_additive", "vfx_distortion":
		return true
	case "opaque", "ui_opaque":
		return false
	}
	for _, attachment := range m.pipelineInfo.ColorBlendAttachments {
		if attachment.BlendEnable {
			return true
		}
	}
	return false
}

func (m *Material) SelectRoot() *Material {
	if root := m.Root.Value(); root != nil {
		return root
	}
	return m
}

type MaterialTextureData struct {
	Label   string `static:"true"`
	Texture string `content:"Texture"`
	Filter  string `options:"StringVkFilter"`
}

type MaterialData struct {
	Topology          string                  `visible:"false" json:",omitempty"`
	Camera            *lighting.CameraProgram `visible:"false" json:",omitempty"`
	Program           *MaterialProgram        `visible:"false" json:",omitempty"`
	Shader            string                  `options:""` // Blank = fallback
	MotionShader      string                  `options:"" json:",omitempty" label:"Motion Shader"`
	RenderPass        string                  `options:""`                  // Blank = fallback
	ShaderPipeline    string                  `options:"" label:"Pipeline"` // Blank = fallback
	TwoSided          bool                    `visible:"false" json:",omitempty"`
	Textures          []MaterialTextureData
	PrepassMaterial   string
	ViewModeOverrides map[string]string
	IsLit             bool
	ReceivesShadows   bool
	CastsShadows      bool
}

// materialKeyTextures is how many textures a MaterialInstanceKey holds by
// pointer. It covers every stock material, so their lookups allocate nothing.
const materialKeyTextures = 8

// MaterialInstanceKey identifies a material instance by the texture objects
// it samples, in order. Texture objects survive asset renames and can share
// an asset key (different filters), so their identities are compared, not
// their keys. Text and UI ask for an instance for every glyph and box they
// build, mostly ones that exist already, so finding an existing instance
// must not allocate.
type MaterialInstanceKey struct {
	textures [materialKeyTextures]*Texture
	count    int
	// overflow holds the addresses of the textures past the first
	// materialKeyTextures, for materials that sample more than that.
	overflow string
}

// A default slot follows edits to the definition. Its identity must stay
// distinct from an override even when a reload temporarily makes them equal.
var inheritedTextureSlot Texture

func newMaterialInstanceKey(textures, defaults []*Texture) MaterialInstanceKey {
	key := MaterialInstanceKey{count: len(textures)}
	held := copy(key.textures[:], textures)
	for i := range min(held, len(defaults)) {
		if textures[i] == defaults[i] {
			key.textures[i] = &inheritedTextureSlot
		}
	}
	if rest := textures[held:]; len(rest) > 0 {
		var overflow strings.Builder
		for i, t := range rest {
			if held+i < len(defaults) && t == defaults[held+i] {
				overflow.WriteString("default;")
			} else {
				fmt.Fprintf(&overflow, "%p;", t)
			}
		}
		key.overflow = overflow.String()
	}
	return key
}

// CreateInstance returns the instance of m's root material that samples
// textures, creating it on first use. Instances are shared by every caller
// asking for the same texture objects, except for ephemeral UI previews.
func (m *Material) CreateInstance(textures []*Texture) *Material {
	defer tracing.NewRegion("Material.CreateInstance").End()
	m = m.SelectRoot()
	m.mutex.Lock()
	defer m.mutex.Unlock()
	textures = m.resolveVirtualSlots(textures)
	// Panels already retain their drawing until the attachment changes.
	// Caching it on the root would pin every retired preview and resize.
	if len(textures) == 1 && textures[0] != nil && strings.HasPrefix(textures[0].Key, renderTargetPrefix) {
		switch m.Id {
		case assets.MaterialDefinitionUI, assets.MaterialDefinitionUITransparent, assets.MaterialDefinitionCSSPanel:
			return m.instance(slices.Clone(textures))
		}
	}
	key := newMaterialInstanceKey(textures, m.Textures)
	if found := m.Instances[key]; found != nil && slices.Equal(found.Textures, textures) {
		return found
	}
	instance := m.instance(slices.Clone(textures))
	if pre := m.PrepassMaterial.Value(); pre != nil {
		instance.PrepassMaterial = weak.Make(pre.CreateInstance(textures))
	}
	if m.Instances == nil {
		m.Instances = make(map[MaterialInstanceKey]*Material)
	}
	m.Instances[key] = instance
	return instance
}

// Keep the mutex and variant caches owned by the root.
func (m *Material) instance(textures []*Texture) *Material {
	return &Material{
		Id: m.Id, shaderInfo: m.shaderInfo, renderPass: m.renderPass, pipelineInfo: m.pipelineInfo,
		Shader: m.Shader, Textures: textures, Root: weak.Make(m),
		ViewModeOverrides: m.ViewModeOverrides, IsLit: m.IsLit,
		ReceivesShadows: m.ReceivesShadows, CastsShadows: m.CastsShadows,
	}
}

func (d *MaterialTextureData) FilterToVK() textures.Filter {
	switch d.Filter {
	case "Nearest":
		return textures.TextureFilterNearest
	case "Linear":
		return textures.TextureFilterLinear
	case "CubicImg":
		// TODO:  Implement this filter
		fallthrough
	default:
		return textures.TextureFilterLinear
	}
}

func (d *MaterialData) Compile(assets assets.Database, device *GPUDevice) (*Material, error) {
	defer tracing.NewRegion("MaterialData.Compile").End()
	return d.CompileExt(assets, device, false)
}

func (d *MaterialData) CompileExt(assets assets.Database, device *GPUDevice, copyShader bool) (*Material, error) {
	defer tracing.NewRegion("MaterialData.CompileExt").End()
	if d.Camera != nil {
		return nil, fmt.Errorf("Camera Effects belong in the Lighting camera stack and cannot shade a mesh")
	}
	if d.Program != nil || d.MotionShader != "" {
		// Stage all variants privately. A missing shadow pass must not leave
		// half a program queued or reserve the program name on failure.
		var m *Material
		var err error
		if d.Program != nil {
			m, err = d.compileProgram(assets, device, true)
		} else {
			m, err = d.compileNativeMotion(assets, device)
		}
		if err != nil {
			return nil, err
		}
		if !copyShader {
			if err := device.Painter.caches.ShaderCache().registerProgram(m); err != nil {
				return nil, err
			}
		}
		if d.Program != nil {
			var sentinel *Texture
			if m.programConfig != nil {
				sentinel = m.programConfig.sentinel
			}
			m.programConfig = &materialProgramConfig{
				sentinel: sentinel,
				virtual:  slices.Clone(d.Program.VirtualTextures),
				feedback: d.Program.VirtualFeedback != nil && device.SupportsVirtualTextureFeedback(),
				pass:     d.RenderPass, pipeline: d.ShaderPipeline, topology: d.Topology, twoSided: d.TwoSided, prepass: d.PrepassMaterial,
				textures: slices.Clone(d.Textures), overrides: maps.Clone(d.ViewModeOverrides),
			}
		}
		return m, nil
	}
	var sd ShaderData
	if err := unmarshallJsonFile(assets, d.Shader, &sd); err != nil {
		return nil, err
	}
	return d.CompileShader(assets, device, sd, copyShader)
}

// CompileShader binds a prebuilt shader to the same pass and resource contract
// as an asset-backed material. copyShader leaves creation to the caller.
func (d *MaterialData) CompileShader(assets assets.Database, device *GPUDevice, sd ShaderData, copyShader bool) (*Material, error) {
	c := &Material{
		Textures:          make([]*Texture, len(d.Textures)),
		Instances:         make(map[MaterialInstanceKey]*Material),
		ViewModeOverrides: make(map[RenderViewMode]*Material),
		IsLit:             d.IsLit,
		ReceivesShadows:   d.ReceivesShadows,
		CastsShadows:      d.CastsShadows,
	}
	rp := RenderPassData{}
	sp := ShaderPipelineData{}
	if err := unmarshallJsonFile(assets, d.RenderPass, &rp); err != nil {
		return c, err
	}
	if err := unmarshallJsonFile(assets, d.ShaderPipeline, &sp); err != nil {
		return c, err
	}
	if d.Topology != "" {
		sp.InputAssembly.Topology = d.Topology
	}
	if d.TwoSided {
		sp.Rasterization.CullMode = "None"
	}
	c.shaderInfo = sd.Compile()
	if err := c.shaderInfo.ValidatePipeline(&sp, &rp); err != nil {
		return c, fmt.Errorf("shader %q: %w", sd.Name, err)
	}
	lp := &device.LogicalDevice
	if lp.backend != nil {
		if lp.renderPassCache[rp.Name] == nil {
			lp.renderPassCache[rp.Name] = &RenderPass{construction: rp.Compile(device)}
			if isEditorIDPass(rp.Name) {
				extent := lp.SwapChain.Extent
				lp.renderPassCache[rp.Name].textures = []Texture{{TextureId: TextureId{Width: int(extent[0]), Height: int(extent[1]), Format: gpu_types.FormatR32Uint}}}
			}
		}
		c.renderPass = lp.renderPassCache[rp.Name]
	} else if pass, ok := lp.renderPassCache[rp.Name]; !ok {
		rpc := rp.Compile(device)
		if p, err := rpc.ConstructRenderPass(device); err == nil {
			lp.renderPassCache[rp.Name] = p
			c.renderPass = p
		} else {
			slog.Error("failed to load the render pass for the material", "renderPass", rp.Name)
			return c, err
		}
	} else {
		c.renderPass = pass
	}
	c.pipelineInfo = sp.Compile(&device.PhysicalDevice)
	if c.renderPass.construction.reversedZ {
		c.pipelineInfo.reverseDepth()
	}
	if isVFXVertex(c.shaderInfo.Vertex) {
		if err := c.validateVFXDepth(); err != nil {
			return c, err
		}
	}
	if d.Program != nil && len(d.Program.VirtualTextures) > 0 {
		if err := c.bindVirtualTextures(device.Painter.caches.TextureCache(), d); err != nil {
			return c, err
		}
	}
	for i := range d.Textures {
		if c.Textures[i] != nil {
			continue
		}
		tex, err := device.Painter.caches.TextureCache().Texture(
			d.Textures[i].Texture, d.Textures[i].FilterToVK())
		if err != nil {
			return c, err
		}
		c.Textures[i] = tex
	}
	if copyShader {
		c.Shader = NewShader(c.shaderInfo)
		c.Shader.pipelineInfo = &c.pipelineInfo
		c.Shader.renderPass = weak.Make(c.renderPass)
	} else {
		var err error
		c.Shader, err = device.Painter.caches.ShaderCache().pipelineShader(c.shaderInfo, c.renderPass, c.pipelineInfo)
		if err != nil {
			return nil, err
		}
	}
	// The shared shader owns the binary payload. Instance copies of material
	// metadata must not pin superseded SPIR-V after a successful reload.
	c.shaderInfo.modules = nil
	return c, nil
}

// A custom pass may reuse a built-in name. Validate its VFX depth
// contract before creating a graphics pipeline against the wrong target.
func (m *Material) validateVFXDepth() error {
	r := &m.renderPass.construction
	if len(r.SubpassDescriptions) > 0 && !m.pipelineInfo.DepthStencil.DepthWriteEnable {
		s := &r.SubpassDescriptions[0]
		if len(s.InputAttachmentReferences) > 0 && len(s.DepthStencilAttachment) == 1 {
			ref := s.InputAttachmentReferences[0]
			if ref == s.DepthStencilAttachment[0] && ref.Layout == gpu_types.ImageLayoutDepthStencilReadOnlyOptimal &&
				ref.Attachment < uint32(len(r.AttachmentDescriptions)) && r.AttachmentDescriptions[ref.Attachment].Image.ExistingImage == "opaque.depth" {
				return nil
			}
		}
	}
	return fmt.Errorf("VFX pass %q requires opaque.depth as read-only depth and input attachment 0 with depth writes disabled", r.Name)
}

// A material borrows its pass, pipeline and textures. Only their owning
// device/cache tears down GPU handles, after all draws have drained.
func (m *Material) Destroy(_ *GPUDevice) {
	defer tracing.NewRegion("Material.Destroy").End()
	if root := m.Root.Value(); root != nil {
		root.mutex.Lock()
		defer root.mutex.Unlock()
		delete(root.aliases, weak.Make(m))
		for key, instance := range root.Instances {
			if instance == m {
				delete(root.Instances, key)
				break
			}
		}
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.renderPass = nil
	m.Shader = nil
	m.shaderInfo = ShaderDataCompiled{}
	m.pipelineInfo = ShaderPipelineDataCompiled{}
	m.Textures = nil
	m.orderedUI = nil
	m.programConfig = nil
	m.PrepassMaterial = weak.Pointer[Material]{}
	clear(m.shadowVariants[:])
	m.pickingVariant = nil
	m.selectionVariant = nil
	m.motionVariant = nil
	clear(m.Instances)
	clear(m.aliases)
	m.dynamicInstances = nil
	m.ViewModeOverrides = nil
	clear(m.viewModePipelineMaterials)
}

// OrderedUIVariant reuses a panel's authored shaders and textures in the CSS
// source-over pass. The original pipeline remains available to native drawings.
func (m *Material) OrderedUIVariant(template *Material, shaders *ShaderCache) *Material {
	root := m.SelectRoot()
	root.mutex.Lock()
	defer root.mutex.Unlock()
	if root.orderedUI == nil {
		info := root.currentShaderInfo()
		v := &Material{Id: "css-material:" + root.Id, shaderInfo: info, renderPass: template.renderPass, pipelineInfo: template.pipelineInfo, Instances: make(map[MaterialInstanceKey]*Material)}
		var err error
		v.Shader, err = shaders.pipelineShader(info, v.renderPass, v.pipelineInfo)
		if err != nil {
			slog.Error("Failed to create ordered UI pipeline", "material", root.Id, "error", err)
			return template
		}
		root.orderedUI = v
	}
	return root.orderedUI.CreateInstance(m.Textures)
}
