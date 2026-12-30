package rendering

import (
	"os"
	"testing"

	"kaijuengine.com/rendering/gpu_types"
)

func TestOpaqueContinuationCompatibility(t *testing.T) {
	data, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/passes/opaque.renderpass")
	if err != nil {
		t.Fatal(err)
	}
	pass, err := NewRenderPassData(string(data))
	if err != nil {
		t.Fatal(err)
	}
	// Emulate the results of format selection and depth sampling support
	// without requiring a Vulkan device for this test.
	t.Setenv("KAIJU_HIZ", "0")
	t.Setenv("KAIJU_HIZ_CURRENT", "0")
	depth := len(pass.AttachmentDescriptions) - 1
	pass.AttachmentDescriptions[depth].Format = "D32Sfloat"
	pass.AttachmentDescriptions[depth].Image.Usage = append(pass.AttachmentDescriptions[depth].Image.Usage, "SampledBit")
	device := &GPUDevice{}
	stock := pass.Compile(device)
	if !stock.canContinueOpaque() {
		t.Fatal("stock opaque pass rejected")
	}
	reversed := pass.Compile(&GPUDevice{reversedZ: true})
	if !reversed.canContinueOpaque() {
		t.Fatal("reversed-Z opaque pass rejected")
	}
	reversed.ImageClears[depth].Depth = 1
	if reversed.canContinueOpaque() {
		t.Fatal("reversed-Z pass accepted a forward depth clear")
	}
	for name, change := range map[string]func(*RenderPassDataCompiled){
		"discarded color": func(p *RenderPassDataCompiled) {
			p.AttachmentDescriptions[0].StoreOp = gpu_types.AttachmentStoreOpDontCare
		},
		"layout change": func(p *RenderPassDataCompiled) {
			p.AttachmentDescriptions[0].FinalLayout = gpu_types.ImageLayoutShaderReadOnlyOptimal
		},
		"depth not sampleable": func(p *RenderPassDataCompiled) {
			p.AttachmentDescriptions[depth].Image.Usage &^= gpu_types.ImageUsageSampledBit
		},
		"wrong depth clear": func(p *RenderPassDataCompiled) { p.ImageClears[depth].Depth = 0 },
		"stencil clear": func(p *RenderPassDataCompiled) {
			p.AttachmentDescriptions[depth].StencilLoadOp = gpu_types.AttachmentLoadOpClear
		},
		"second subpass": func(p *RenderPassDataCompiled) {
			p.SubpassDescriptions = append(p.SubpassDescriptions, p.SubpassDescriptions[0])
		},
		"remapped depth": func(p *RenderPassDataCompiled) { p.SubpassDescriptions[0].DepthStencilAttachment[0].Attachment = 0 },
		"fixed size":     func(p *RenderPassDataCompiled) { p.Width = 256 },
	} {
		t.Run(name, func(t *testing.T) {
			p := pass.Compile(device)
			change(&p)
			if p.canContinueOpaque() {
				t.Fatal("incompatible pass accepted for split recording")
			}
		})
	}
}
