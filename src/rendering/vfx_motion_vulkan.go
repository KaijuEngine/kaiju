package rendering

import (
	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
)

// The motion pass borrows the live instance buffers, indirect commands, and
// descriptors of visible cinematic draws. Its only extra image is a weighted
// velocity sum, so it needs neither stable particle IDs nor a previous stream.
type vfxMotionFrame struct {
	groups  [][]DrawInstanceGroup
	texture *Texture
	time    float32
	push    struct {
		VFXSurface
		previous matrix.Mat4
		info     matrix.Vec4
	}
}

func (m *vfxMotionFrame) reset(previous matrix.Mat4, now float32) {
	clear(m.groups)
	m.groups = m.groups[:0]
	m.texture = nil
	m.push.previous = previous
	m.push.info[0] = matrix.Float(min(max(now-m.time, 0), .25))
	m.time = now
}

func (t *gpuTemporal) drawParticleMotion(g *GPUDevice, view RenderViewFrame) {
	m := &t.motion
	if len(m.groups) == 0 {
		return
	}
	mat := m.groups[0][0].spriteMotion
	r := mat.renderPass
	if r == nil || !r.Buffer.IsValid() || len(r.textures) == 0 || mat.Shader == nil || !mat.Shader.RenderId.graphicsPipeline.IsValid() {
		return
	}
	if view.Target() != nil {
		if err := r.useViewCommandSet(g, g.Painter.currentFrame); err != nil {
			return
		}
		defer r.useDefaultCommandSet()
	} else {
		r.useDefaultCommandSet()
	}
	scratch := &g.Painter.drawScratch
	scratch.begin(0, len(r.construction.ImageClears))
	r.beginNextSubpass(g, vk.Extent2D{Width: uint32(t.width), Height: uint32(t.height)}, scratch.clears, nil)
	cmd := r.activeSecondaryCommand().buffer
	for _, groups := range m.groups {
		g.renderInstanceRange(cmd, groups, mat.Shader, nil, view, view.LayerMask(), 0, 0)
	}
	clear(m.groups)
	m.groups = m.groups[:0]
	r.ExecuteSecondaryCommands()
	r.endSubpasses(g, view)
	g.Painter.forceQueueCommand(*r.activePrimaryCommand(), false)
	m.texture = &r.textures[0]
}
