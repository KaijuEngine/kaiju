package rendering

import (
	"log/slog"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// Asset updates invalidate the render-thread cache at the next frame boundary.
func (g *GPUDevice) InvalidateCameraEffects() { g.cameraRevision.Add(1) }

type cameraPrograms struct {
	revision uint64
	history  bool
	entries  [lighting.MaxCameraPasses + 1]cameraEntry
}

type cameraEntry struct {
	asset    string
	preview  *lighting.CameraProgram
	shader   *Shader
	temporal bool
}

func (g *GPUDevice) releaseCameraPrograms(p *postGPU) {
	if p.graphs == nil {
		return
	}
	for _, e := range p.graphs.entries {
		if e.shader != nil {
			g.destroyShaderHandleImpl(e.shader.RenderId)
		}
	}
	p.graphs = nil
}

func (g *GPUDevice) loadCameraEntry(e *cameraEntry) error {
	program := e.preview
	if program == nil {
		raw, err := g.Painter.caches.AssetDatabase().Read(e.asset)
		if err != nil {
			return err
		}
		program, err = ReadCameraProgram(raw)
		if err != nil {
			return err
		}
	} else if err := ValidateCameraProgram(program); err != nil {
		return err
	}
	// Reuse the exact descriptor and push layout of the resolve even if
	// specialization removes e.g. the depth sampler from this module.
	shader := newBuiltinComputeShader("camera.comp.spv")
	if err := g.createComputeModule(shader, program.Code); err != nil {
		g.releaseShaderHandle(shader.RenderId)
		return err
	}
	e.shader, e.temporal = shader, program.History
	return nil
}

// Cache failed lookups too. A missing graph passes its input through, so
// neighboring effects keep working. Publishing a replacement retries the load.
func (g *GPUDevice) prepareCameraPrograms(p *postGPU, plan *cameraPlan) bool {
	if !plan.graphs {
		g.releaseCameraPrograms(p)
		return false
	}
	rev := g.cameraRevision.Load()
	if p.graphs == nil {
		p.graphs = &cameraPrograms{}
	}
	cache := p.graphs
	changed := cache.revision != rev
	cache.history = false
	for i := 1; i <= lighting.MaxCameraPasses; i++ {
		entry := &cache.entries[i]
		pass := plan.active[i-1]
		if changed || entry.asset != pass.Asset || entry.preview != pass.Preview {
			if entry.shader != nil {
				g.destroyShaderHandleImpl(entry.shader.RenderId)
			}
			*entry = cameraEntry{asset: pass.Asset, preview: pass.Preview}
			if pass.Effect == lighting.CameraGraph {
				if err := g.loadCameraEntry(entry); err != nil {
					slog.Error("Camera Effect unavailable", "asset", pass.Asset, "error", err)
				}
			}
		}
		cache.history = cache.history || entry.temporal
	}
	cache.revision = rev
	if changed && p.camera != nil {
		p.camera.valid = false
	}
	return cache.history
}

// A temporal chain uses three full images. Slot 1 is scratch. Slots 0 and
// 2 alternate on successful submission so history is immutable for the
// entire frame, even when several passes sample it. No image copy is needed.
func (plan *cameraPlan) route(n uint32, temporal, valid bool, slot int, delta matrix.Float) uint32 {
	final := uint32(0)
	history := uint32(0)
	if temporal {
		final = 2 * uint32(slot)
		if valid {
			history = (2-final)*n + 1
		}
	}
	if !valid {
		delta = 0
	}
	for i := 0; i <= plan.count; i++ {
		step := &plan.steps[i]
		if (plan.count-i)%2 == 0 {
			step.dst = final * n
			step.src = n
		} else {
			step.dst = n
			step.src = final * n
		}
		if i > 0 && plan.active[i-1].Effect == lighting.CameraGraph {
			// The graph interprets the resolve's kernel word as history offset+1.
			step.kernel = history
			step.background[0] = delta
		}
	}
	return final
}
