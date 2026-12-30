/******************************************************************************/
/* render_pass.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"strconv"
	"strings"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
)

type RenderPassData struct {
	Name                   string
	Sort                   int
	AttachmentDescriptions []RenderPassAttachmentDescription
	SubpassDescriptions    []RenderPassSubpassDescription
	SubpassDependencies    []RenderPassSubpassDependency
	Width                  int
	Height                 int
	SkipCombine            bool
	// Premultiplied tells the compositor that the overlay's RGB already
	// includes its alpha. The default is straight alpha.
	Premultiplied bool `json:",omitempty"`
}

type RenderPassAttachmentDescription struct {
	Format         string `options:"StringVkFormat"`
	Samples        string `options:"StringVkSampleCountFlagBits"`
	LoadOp         string `options:"StringVkAttachmentLoadOp"`
	StoreOp        string `options:"StringVkAttachmentStoreOp"`
	StencilLoadOp  string `options:"StringVkAttachmentLoadOp"`
	StencilStoreOp string `options:"StringVkAttachmentStoreOp"`
	InitialLayout  string `options:"StringVkImageLayout"`
	FinalLayout    string `options:"StringVkImageLayout"`
	Image          RenderPassAttachmentImage
}

type RenderPassAttachmentImage struct {
	Name           string
	ExistingImage  string
	MipLevels      uint32
	LayerCount     uint32
	Tiling         string                         `options:"StringVkImageTiling"`
	Filter         string                         `options:"StringVkFilter"`
	Usage          []string                       `options:"StringVkImageUsageFlagBits"`
	MemoryProperty []string                       `options:"StringVkMemoryPropertyFlagBits"`
	Aspect         []string                       `options:"StringVkImageAspectFlagBits"`
	Access         []string                       `options:"StringVkAccessFlagBits"`
	Clear          RenderPassAttachmentImageClear `tip:"AttachmentImageClear"`
}

type RenderPassAttachmentImageClear struct {
	R       float32
	G       float32
	B       float32
	A       float32
	Depth   float32
	Stencil uint32
	IsDepth bool
}

func (c *RenderPassAttachmentImageClear) setColor(color matrix.Color) {
	c.R = float32(color.R())
	c.G = float32(color.G())
	c.B = float32(color.B())
	c.A = float32(color.A())
}

type RenderPassSubpassDescription struct {
	PipelineBindPoint         string `options:"StringVkPipelineBindPoint"`
	ColorAttachmentReferences []RenderPassAttachmentReference
	InputAttachmentReferences []RenderPassAttachmentReference
	ResolveAttachments        []RenderPassAttachmentReference
	DepthStencilAttachment    []RenderPassAttachmentReference // 1 max
	PreserveAttachments       []uint32                        // TODO
	Subpass                   RenderPassSubpassData
}

type RenderPassAttachmentReference struct {
	Attachment uint32
	Layout     string `options:"StringVkImageLayout"`
}

type RenderPassSubpassDependency struct {
	SrcSubpass      int64
	DstSubpass      int64
	SrcStageMask    []string `options:"StringVkPipelineStageFlagBits"`
	DstStageMask    []string `options:"StringVkPipelineStageFlagBits"`
	SrcAccessMask   []string `options:"StringVkAccessFlagBits"`
	DstAccessMask   []string `options:"StringVkAccessFlagBits"`
	DependencyFlags []string `options:"StringVkDependencyFlagBits"`
}

type RenderPassSubpassData struct {
	Shader         string `options:""`
	ShaderPipeline string `options:""`
	SampledImages  []RenderPassSubpassImageData
}

type RenderPassSubpassImageData struct {
	SampledImage string
}

type RenderPassDataCompiled struct {
	reversedZ              bool
	Name                   string
	Sort                   int
	Width                  int
	Height                 int
	AttachmentDescriptions []RenderPassAttachmentDescriptionCompiled
	SubpassDescriptions    []RenderPassSubpassDescriptionCompiled
	SubpassDependencies    []RenderPassSubpassDependencyCompiled
	ImageClears            []RenderPassAttachmentImageClear
	Subpass                []RenderPassSubpassDataCompiled
	SkipCombine            bool
	premultiplied          bool
	depthPyramid           bool
	currentDepth           bool
	rootDepth              bool
}

func (r *RenderPassDataCompiled) setClearColor(color matrix.Color) bool {
	for i := range r.ImageClears {
		if !r.ImageClears[i].IsDepth {
			r.ImageClears[i].setColor(color)
			return true
		}
	}
	return false
}

type RenderPassSubpassDataCompiled struct {
	Shader         string
	ShaderPipeline string
	SampledImages  []int
}

type RenderPassAttachmentDescriptionCompiled struct {
	Format         gpu_types.Format
	Samples        gpu_types.SampleCountFlags
	LoadOp         gpu_types.AttachmentLoadOp
	StoreOp        gpu_types.AttachmentStoreOp
	StencilLoadOp  gpu_types.AttachmentLoadOp
	StencilStoreOp gpu_types.AttachmentStoreOp
	InitialLayout  gpu_types.ImageLayout
	FinalLayout    gpu_types.ImageLayout
	Image          RenderPassAttachmentImageCompiled
}

func (img *RenderPassAttachmentImage) IsInvalid() bool {
	return len(img.Usage) == 0 || img.MipLevels == 0 || img.LayerCount == 0
}

func (img *RenderPassAttachmentImageCompiled) IsInvalid() bool {
	return img.Usage == 0 || img.MipLevels == 0 || img.LayerCount == 0
}

type RenderPassAttachmentImageCompiled struct {
	Name           string
	ExistingImage  string
	MipLevels      uint32
	LayerCount     uint32
	Tiling         gpu_types.ImageTiling
	Filter         gpu_types.Filter
	Usage          gpu_types.ImageUsageFlags
	MemoryProperty gpu_types.MemoryPropertyFlags
	Aspect         gpu_types.ImageAspectFlags
	Access         gpu_types.AccessFlags
}

type RenderPassSubpassDescriptionCompiled struct {
	PipelineBindPoint         gpu_enums.PipelineBindPoint
	ColorAttachmentReferences []RenderPassAttachmentReferenceCompiled
	InputAttachmentReferences []RenderPassAttachmentReferenceCompiled
	ResolveAttachments        []RenderPassAttachmentReferenceCompiled
	DepthStencilAttachment    []RenderPassAttachmentReferenceCompiled // 1 max
	PreserveAttachments       []uint32                                // TODO
}

type RenderPassAttachmentReferenceCompiled struct {
	Attachment uint32
	Layout     gpu_types.ImageLayout
}

type RenderPassSubpassDependencyCompiled struct {
	SrcSubpass      uint32
	DstSubpass      uint32
	SrcStageMask    gpu_types.PipelineStageFlags
	DstStageMask    gpu_types.PipelineStageFlags
	SrcAccessMask   gpu_types.AccessFlags
	DstAccessMask   gpu_types.AccessFlags
	DependencyFlags gpu_enums.DependencyFlags
}

func NewRenderPassData(src string) (RenderPassData, error) {
	var rp RenderPassData
	err := json.Unmarshal([]byte(src), &rp)
	return rp, err
}

func isShadowPass(name string) bool {
	return strings.HasPrefix(name, "light_offscreen")
}

func (d *RenderPassData) Compile(device *GPUDevice) RenderPassDataCompiled {
	c := RenderPassDataCompiled{
		reversedZ:              device.reversedZ && !isShadowPass(d.Name),
		Name:                   d.Name,
		Sort:                   d.Sort,
		Width:                  d.Width,
		Height:                 d.Height,
		AttachmentDescriptions: make([]RenderPassAttachmentDescriptionCompiled, len(d.AttachmentDescriptions)),
		SubpassDescriptions:    make([]RenderPassSubpassDescriptionCompiled, len(d.SubpassDescriptions)),
		SubpassDependencies:    make([]RenderPassSubpassDependencyCompiled, len(d.SubpassDependencies)),
		SkipCombine:            d.SkipCombine,
		// CSS predates this flag. The scene has its own path.
		premultiplied: d.Name == "ui_css" || d.Premultiplied && d.Name != "opaque",
	}
	c.ImageClears = make([]RenderPassAttachmentImageClear, 0, len(d.AttachmentDescriptions))
	for i := range d.AttachmentDescriptions {
		a := &c.AttachmentDescriptions[i]
		b := &d.AttachmentDescriptions[i]
		a.Format = b.FormatToGpu(device)
		a.Samples = b.SamplesToGpu(&device.PhysicalDevice)
		a.LoadOp = b.LoadOpToGpu()
		a.StoreOp = b.StoreOpToGpu()
		a.StencilLoadOp = b.StencilLoadOpToGpu()
		a.StencilStoreOp = b.StencilStoreOpToGpu()
		a.InitialLayout = b.InitialLayoutToGpu()
		a.FinalLayout = b.FinalLayoutToGpu()
		a.Image.MipLevels = b.Image.MipLevels
		a.Image.LayerCount = b.Image.LayerCount
		a.Image.Name = b.Image.Name
		a.Image.ExistingImage = b.Image.ExistingImage
		if !b.Image.IsInvalid() {
			a.Image.Tiling = b.Image.TilingToGpu()
			a.Image.Filter = b.Image.FilterToGpu()
			a.Image.Usage = b.Image.UsageToGpu()
			a.Image.MemoryProperty = b.Image.MemoryPropertyToGpu()
			a.Image.Aspect = b.Image.AspectToGpu()
			a.Image.Access = b.Image.AccessToGpu()
			if d.Name == "opaque" && a.Image.Name == "opaque.color" {
				// OIT reads the opaque image before the composite subpass
				// blends into it. This also upgrades older opaque passes.
				a.Image.Usage |= gpu_types.ImageUsageInputAttachmentBit | gpu_types.ImageUsageSampledBit
			}
			if d.Name == "opaque" && a.Image.Name == "opaque.depth" {
				// Project copies of the opaque producer can predate depth
				// inputs in the built-in transparency passes.
				a.Image.Usage |= gpu_types.ImageUsageInputAttachmentBit
				c.depthPyramid = configureOpaqueDepth(device, a)
				c.currentDepth = c.depthPyramid && currentDepthEnabled()
				c.rootDepth = !c.depthPyramid && rootDepthEnabled(device, a)
			}
			clear := b.Image.Clear
			clear.IsDepth = a.IsDepthFormat()
			if clear.IsDepth && c.reversedZ {
				clear.Depth = 1 - clear.Depth
			}
			c.ImageClears = append(c.ImageClears, clear)
		}
	}
	c.Subpass = make([]RenderPassSubpassDataCompiled, 0, max(len(d.SubpassDependencies)-1, 0))
	for i := range d.SubpassDescriptions {
		a := &c.SubpassDescriptions[i]
		b := &d.SubpassDescriptions[i]
		a.PipelineBindPoint = b.PipelineBindPointToGpu()
		a.ColorAttachmentReferences = make([]RenderPassAttachmentReferenceCompiled, len(b.ColorAttachmentReferences))
		for j := range b.ColorAttachmentReferences {
			a.ColorAttachmentReferences[j].Attachment = b.ColorAttachmentReferences[j].Attachment
			a.ColorAttachmentReferences[j].Layout = b.ColorAttachmentReferences[j].LayoutToGpu()
		}
		a.InputAttachmentReferences = make([]RenderPassAttachmentReferenceCompiled, len(b.InputAttachmentReferences))
		for j := range b.InputAttachmentReferences {
			a.InputAttachmentReferences[j].Attachment = b.InputAttachmentReferences[j].Attachment
			a.InputAttachmentReferences[j].Layout = b.InputAttachmentReferences[j].LayoutToGpu()
		}
		a.ResolveAttachments = make([]RenderPassAttachmentReferenceCompiled, len(b.ResolveAttachments))
		for j := range b.ResolveAttachments {
			a.ResolveAttachments[j].Attachment = b.ResolveAttachments[j].Attachment
			a.ResolveAttachments[j].Layout = b.ResolveAttachments[j].LayoutToGpu()
		}
		a.DepthStencilAttachment = make([]RenderPassAttachmentReferenceCompiled, len(b.DepthStencilAttachment))
		for j := range b.DepthStencilAttachment {
			a.DepthStencilAttachment[j].Attachment = b.DepthStencilAttachment[j].Attachment
			a.DepthStencilAttachment[j].Layout = b.DepthStencilAttachment[j].LayoutToGpu()
		}
		a.PreserveAttachments = make([]uint32, len(b.PreserveAttachments))
		copy(a.PreserveAttachments, b.PreserveAttachments)
		if i > 0 {
			s := RenderPassSubpassDataCompiled{
				Shader:         b.Subpass.Shader,
				ShaderPipeline: b.Subpass.ShaderPipeline,
			}
			s.SampledImages = make([]int, len(b.Subpass.SampledImages))
			for j := range b.Subpass.SampledImages {
				si := b.Subpass.SampledImages[j].SampledImage
				id, err := strconv.Atoi(si)
				if err != nil {
					slog.Error("failed to parse the subpass sampled image index", "index", si)
				}
				s.SampledImages[j] = id
			}
			c.Subpass = append(c.Subpass, s)
		}
	}
	for i := range d.SubpassDependencies {
		a := &c.SubpassDependencies[i]
		b := &d.SubpassDependencies[i]
		if b.SrcSubpass < 0 {
			a.SrcSubpass = math.MaxUint32
		} else {
			a.SrcSubpass = uint32(b.SrcSubpass)
		}
		if b.DstSubpass < 0 {
			a.DstSubpass = math.MaxUint32
		} else {
			a.DstSubpass = uint32(b.DstSubpass)
		}
		a.SrcStageMask = b.SrcStageMaskToGpu()
		a.DstStageMask = b.DstStageMaskToGpu()
		a.SrcAccessMask = b.SrcAccessMaskToGpu()
		a.DstAccessMask = b.DstAccessMaskToGpu()
		a.DependencyFlags = b.DependencyFlagsToGpu()
	}
	if len(c.Subpass) != len(d.SubpassDescriptions)-1 {
		slog.Error("one or more of your d.SubpassDescriptions[1:] haven't been setup")
	}
	return c
}

func (ai *RenderPassAttachmentImage) TilingToGpu() gpu_types.ImageTiling {
	return imageTilingToGpu(ai.Tiling)
}

func (ai *RenderPassAttachmentImage) FilterToGpu() gpu_types.Filter {
	return filterToGpu(ai.Filter)
}

func (ai *RenderPassAttachmentImage) UsageToGpu() gpu_types.ImageUsageFlags {
	return imageUsageFlagsToGpu(ai.Usage)
}

func (ai *RenderPassAttachmentImage) MemoryPropertyToGpu() gpu_types.MemoryPropertyFlags {
	return memoryPropertyFlagsToGpu(ai.MemoryProperty)
}

func (ai *RenderPassAttachmentImage) AspectToGpu() gpu_types.ImageAspectFlags {
	return imageAspectFlagsToGpu(ai.Aspect)
}

func (ai *RenderPassAttachmentImage) AccessToGpu() gpu_types.AccessFlags {
	return accessFlagsToGpu(ai.Access)
}

func (ad *RenderPassAttachmentDescription) FormatToGpu(device *GPUDevice) gpu_types.Format {
	return formatToGpu(ad.Format, device)
}

func (ad *RenderPassAttachmentDescription) SamplesToGpu(device *GPUPhysicalDevice) gpu_types.SampleCountFlags {
	return sampleCountToGpu(ad.Samples, device)
}

func (ad *RenderPassAttachmentDescription) LoadOpToGpu() gpu_types.AttachmentLoadOp {
	return attachmentLoadOpToGpu(ad.LoadOp)
}

func (ad *RenderPassAttachmentDescription) StoreOpToGpu() gpu_types.AttachmentStoreOp {
	return attachmentStoreOpToGpu(ad.StoreOp)
}

func (ad *RenderPassAttachmentDescription) StencilLoadOpToGpu() gpu_types.AttachmentLoadOp {
	return attachmentLoadOpToGpu(ad.StencilLoadOp)
}

func (ad *RenderPassAttachmentDescription) StencilStoreOpToGpu() gpu_types.AttachmentStoreOp {
	return attachmentStoreOpToGpu(ad.StencilStoreOp)
}

func (ad *RenderPassAttachmentDescription) InitialLayoutToGpu() gpu_types.ImageLayout {
	return imageLayoutToGpu(ad.InitialLayout)
}

func (ad *RenderPassAttachmentDescription) FinalLayoutToGpu() gpu_types.ImageLayout {
	return imageLayoutToGpu(ad.FinalLayout)
}

func (ad *RenderPassAttachmentReference) LayoutToGpu() gpu_types.ImageLayout {
	return imageLayoutToGpu(ad.Layout)
}

func (ad *RenderPassSubpassDescription) PipelineBindPointToGpu() gpu_enums.PipelineBindPoint {
	return pipelineBindPointToGpu(ad.PipelineBindPoint)
}

func (sd *RenderPassSubpassDependency) SrcStageMaskToGpu() gpu_types.PipelineStageFlags {
	return pipelineStageFlagsToGpu(sd.SrcStageMask)
}

func (sd *RenderPassSubpassDependency) DstStageMaskToGpu() gpu_types.PipelineStageFlags {
	return pipelineStageFlagsToGpu(sd.DstStageMask)
}

func (sd *RenderPassSubpassDependency) SrcAccessMaskToGpu() gpu_types.AccessFlags {
	return accessFlagsToGpu(sd.SrcAccessMask)
}

func (sd *RenderPassSubpassDependency) DstAccessMaskToGpu() gpu_types.AccessFlags {
	return accessFlagsToGpu(sd.DstAccessMask)
}

func (sd *RenderPassSubpassDependency) DependencyFlagsToGpu() gpu_enums.DependencyFlags {
	return dependencyFlagsToGpu(sd.DependencyFlags)
}

func (p *RenderPassAttachmentDescriptionCompiled) IsDepthFormat() bool {
	isDepth := false
	depthCandidates := depthFormatCandidates()
	for i := 0; i < len(depthCandidates) && !isDepth; i++ {
		isDepth = p.Format == depthCandidates[i]
	}
	return isDepth
}

func (r *RenderPassDataCompiled) ConstructRenderPass(device *GPUDevice) (*RenderPass, error) {
	ld := &device.LogicalDevice
	if pass, ok := ld.renderPassCache[r.Name]; ok {
		return pass, errors.New("the render pass already exists in the cache")
	}
	pass, err := NewRenderPass(device, r)
	if err != nil {
		slog.Error("failed to create the render pass", "error", err)
		return nil, err
	}
	return pass, nil
}
