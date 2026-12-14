/******************************************************************************/
/* material.go                                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"weak"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

type Material struct {
	orderedUI                 *Material
	Id                        string
	shaderInfo                ShaderDataCompiled
	renderPass                *RenderPass
	pipelineInfo              ShaderPipelineDataCompiled
	Shader                    *Shader
	Textures                  []*Texture
	Instances                 map[MaterialInstanceKey]*Material
	ViewModeOverrides         map[RenderViewMode]*Material
	Root                      weak.Pointer[Material]
	PrepassMaterial           weak.Pointer[Material]
	viewModePipelineMaterials map[RenderViewMode]*Material
	mutex                     sync.Mutex
	IsLit                     bool
	ReceivesShadows           bool
	CastsShadows              bool
}

func (m *Material) RenderPass() *RenderPass { return m.renderPass }

func (m *Material) HasTransparentSuffix() bool {
	return strings.Contains(m.Id, "_transparent")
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
	Shader            string `options:""`                  // Blank = fallback
	RenderPass        string `options:""`                  // Blank = fallback
	ShaderPipeline    string `options:"" label:"Pipeline"` // Blank = fallback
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

func newMaterialInstanceKey(textures []*Texture) MaterialInstanceKey {
	key := MaterialInstanceKey{count: len(textures)}
	held := copy(key.textures[:], textures)
	if rest := textures[held:]; len(rest) > 0 {
		var overflow strings.Builder
		for _, t := range rest {
			fmt.Fprintf(&overflow, "%p;", t)
		}
		key.overflow = overflow.String()
	}
	return key
}

// CreateInstance returns the instance of m's root material that samples
// textures, creating it on first use. Instances are shared by every caller
// asking for the same texture objects.
func (m *Material) CreateInstance(textures []*Texture) *Material {
	defer tracing.NewRegion("Material.CreateInstance").End()
	m = m.SelectRoot()
	key := newMaterialInstanceKey(textures)
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if found := m.Instances[key]; found != nil && slices.Equal(found.Textures, textures) {
		return found
	}
	// Keep the mutex and variant caches owned by the root.
	instance := &Material{
		Id: m.Id, shaderInfo: m.shaderInfo, renderPass: m.renderPass, pipelineInfo: m.pipelineInfo,
		Shader: m.Shader, Textures: slices.Clone(textures), Root: weak.Make(m),
		ViewModeOverrides: m.ViewModeOverrides, IsLit: m.IsLit,
		ReceivesShadows: m.ReceivesShadows, CastsShadows: m.CastsShadows,
	}
	if pre := m.PrepassMaterial.Value(); pre != nil {
		instance.PrepassMaterial = weak.Make(pre.CreateInstance(textures))
	}
	if m.Instances == nil {
		m.Instances = make(map[MaterialInstanceKey]*Material)
	}
	m.Instances[key] = instance
	return instance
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
	c := &Material{
		Textures:          make([]*Texture, len(d.Textures)),
		Instances:         make(map[MaterialInstanceKey]*Material),
		ViewModeOverrides: make(map[RenderViewMode]*Material),
		IsLit:             d.IsLit,
		ReceivesShadows:   d.ReceivesShadows,
		CastsShadows:      d.CastsShadows,
	}
	sd := ShaderData{}
	rp := RenderPassData{}
	sp := ShaderPipelineData{}
	if err := unmarshallJsonFile(assets, d.Shader, &sd); err != nil {
		return c, err
	}
	if err := unmarshallJsonFile(assets, d.RenderPass, &rp); err != nil {
		return c, err
	}
	if err := unmarshallJsonFile(assets, d.ShaderPipeline, &sp); err != nil {
		return c, err
	}
	c.shaderInfo = sd.Compile()
	lp := device.LogicalDevice
	if pass, ok := lp.renderPassCache[rp.Name]; !ok {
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
	if c.shaderInfo.Vertex == "vfx.vert.spv" {
		if err := c.validateVFXDepth(); err != nil {
			return c, err
		}
	}
	shaderConfig, err := assets.ReadText(d.Shader)
	if err != nil {
		return c, err
	}
	var rawSD ShaderData
	if err := json.Unmarshal([]byte(shaderConfig), &rawSD); err != nil {
		return c, err
	}
	if copyShader {
		c.Shader = NewShader(rawSD.Compile())
	} else {
		c.Shader, _ = device.Painter.caches.ShaderCache().Shader(rawSD.Compile())
	}
	c.Shader.pipelineInfo = &c.pipelineInfo
	c.Shader.renderPass = weak.Make(c.renderPass)
	for i := range d.Textures {
		tex, err := device.Painter.caches.TextureCache().Texture(
			d.Textures[i].Texture, d.Textures[i].FilterToVK())
		if err != nil {
			return c, err
		}
		c.Textures[i] = tex
	}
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

func (m *Material) Destroy(device *GPUDevice) {
	defer tracing.NewRegion("Material.Destroy").End()
	m.renderPass.Destroy(device)
	m.renderPass = nil
	m.Shader = nil
	m.Textures = make([]*Texture, 0)
	clear(m.Instances)
	clear(m.ViewModeOverrides)
	clear(m.viewModePipelineMaterials)
}

// OrderedUIVariant reuses a panel's authored shaders and textures in the CSS
// source-over pass. The original pipeline remains available to native drawings.
func (m *Material) OrderedUIVariant(template *Material, shaders *ShaderCache) *Material {
	root := m.SelectRoot()
	root.mutex.Lock()
	defer root.mutex.Unlock()
	if root.orderedUI == nil {
		info := root.shaderInfo
		info.Name = "css-material:" + root.Id
		v := &Material{Id: info.Name, shaderInfo: info, renderPass: template.renderPass, pipelineInfo: template.pipelineInfo, Instances: make(map[MaterialInstanceKey]*Material)}
		v.Shader = NewShader(info)
		v.Shader.pipelineInfo = &v.pipelineInfo
		v.Shader.renderPass = weak.Make(v.renderPass)
		shaders.AddShader(v.Shader)
		root.orderedUI = v
	}
	return root.orderedUI.CreateInstance(m.Textures)
}
