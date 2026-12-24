// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"os"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

// Use the real pass definitions and distinct fake Vulkan handles. Borrowed
// attachments only have an ExistingImage reference in the consuming pass.
func selectionPassFixture(t *testing.T, name string) *RenderPass {
	t.Helper()
	raw, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/passes/" + name + ".renderpass")
	if err != nil {
		t.Fatal(err)
	}
	d, err := NewRenderPassData(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	for i := range d.AttachmentDescriptions {
		if a := &d.AttachmentDescriptions[i]; a.Format == detectDepthFormatKey {
			a.Format = "D32Sfloat"
		}
	}
	p := &RenderPass{construction: d.Compile(&GPUDevice{}), Handle: vk.RenderPass(unsafe.Pointer(new(int)))}
	p.Buffer.Handle = unsafe.Pointer(new(int))
	for _, a := range p.construction.AttachmentDescriptions {
		if a.Image.IsInvalid() {
			continue
		}
		id := TextureId{Width: 1280, Height: 720, Format: a.Format, Samples: a.Samples,
			MipLevels: a.Image.MipLevels, LayerCount: int(a.Image.LayerCount)}
		id.Image.Handle = unsafe.Pointer(new(int))
		id.Memory.Handle = unsafe.Pointer(new(int))
		id.View.Handle = unsafe.Pointer(new(int))
		id.Sampler.Handle = unsafe.Pointer(new(int))
		p.textures = append(p.textures, Texture{Key: a.Image.Name, TextureId: id})
	}
	return p
}

func TestSelectionClearPass(t *testing.T) {
	p := selectionPassFixture(t, "opaque")
	if !selectionClearPass(p, []*RenderPass{p}) {
		t.Fatal("rejected the ordinary opaque pass")
	}
	p.continuation = vk.RenderPass(unsafe.Pointer(new(int)))
	transparent := selectionPassFixture(t, "transparent")
	if !selectionClearPass(p, []*RenderPass{p, transparent, selectionPassFixture(t, "vfx_additive")}) {
		t.Fatal("unrelated depth and color loads or unused continuation prevented the shortcut")
	}
	for name, passes := range map[string][]*RenderPass{
		"absent":         {transparent},
		"duplicate":      {p, p},
		"second opaque":  {p, selectionPassFixture(t, "opaque")},
		"missing pass":   {p, nil},
		"editor resolve": {p, selectionPassFixture(t, "editor_selection")},
		"gizmo position": {p, selectionPassFixture(t, "gizmo_overlay")},
	} {
		if selectionClearPass(p, passes) {
			t.Errorf("accepted %s", name)
		}
	}
	for name, mutate := range map[string]func(*RenderPass){
		"borrowed": func(q *RenderPass) { q.construction.AttachmentDescriptions[2].Image.ExistingImage = "opaque.position" },
		"image":    func(q *RenderPass) { q.textures[0].Image = p.textures[1].Image },
		"view":     func(q *RenderPass) { q.textures[0].View = p.textures[1].View },
		"memory":   func(q *RenderPass) { q.textures[0].Memory = p.textures[1].Memory },
		"buffer":   func(q *RenderPass) { q.Buffer = p.Buffer },
	} {
		q := selectionPassFixture(t, "transparent")
		mutate(q)
		if selectionClearPass(p, []*RenderPass{p, q}) {
			t.Errorf("accepted %s alias in skipped pass", name)
		}
	}
}

func TestSelectionClearPassOverrides(t *testing.T) {
	for name, mutate := range map[string]func(*RenderPass){
		"load": func(p *RenderPass) {
			p.construction.AttachmentDescriptions[1].LoadOp = gpu_types.AttachmentLoadOpLoad
		},
		"discard": func(p *RenderPass) {
			p.construction.AttachmentDescriptions[1].StoreOp = gpu_types.AttachmentStoreOpDontCare
		},
		"storage": func(p *RenderPass) {
			p.construction.AttachmentDescriptions[1].Image.Usage |= gpu_types.ImageUsageStorageBit
		},
		"half": func(p *RenderPass) {
			p.construction.AttachmentDescriptions[1].Format = gpu_types.FormatR16g16b16a16Sfloat
			p.textures[1].Format = gpu_types.FormatR16g16b16a16Sfloat
		},
		"remap": func(p *RenderPass) {
			p.construction.SubpassDescriptions[0].ColorAttachmentReferences[1].Attachment = 2
		},
		"extra subpass": func(p *RenderPass) {
			p.construction.SubpassDescriptions = append(p.construction.SubpassDescriptions, RenderPassSubpassDescriptionCompiled{})
		},
		"clear flags":    func(p *RenderPass) { p.construction.ImageClears[1].A = 2 },
		"depth clear":    func(p *RenderPass) { p.construction.ImageClears[1].IsDepth = true },
		"missing clears": func(p *RenderPass) { p.construction.ImageClears = nil },
		"fixed size":     func(p *RenderPass) { p.construction.Width = 512 },
		"missing output": func(p *RenderPass) { p.textures[1].View.Reset() },
		"stale output":   func(p *RenderPass) { p.textures[1].Format = gpu_types.FormatR16g16b16a16Sfloat },
		"alias":          func(p *RenderPass) { p.textures[0].Image = p.textures[1].Image },
		"skipped":        func(p *RenderPass) { p.construction.SkipCombine = true },
	} {
		p := selectionPassFixture(t, "opaque")
		mutate(p)
		if selectionClearPass(p, []*RenderPass{p}) {
			t.Errorf("accepted %s", name)
		}
	}
}
