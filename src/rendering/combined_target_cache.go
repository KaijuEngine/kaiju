/******************************************************************************/
/* combined_target_cache.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

type combinedTargetDrawCache struct {
	entries map[string]*combinedTargetDrawEntry
	frame   uint64
}

// Entries are retained across frames so multiple stage viewports/picking views
// can alternate combine signatures without destroying GPU instance buffers.
type combinedTargetDrawEntry struct {
	signature string
	drawings  Drawings
	lastUsed  uint64
	alternate *combinedTargetDrawEntry
}

// Retire inactive signatures at a frame boundary. Evicting during Prepare
// can discard draws already recorded for another view in the same frame.
func (c *combinedTargetDrawCache) beginFrame(device *GPUDevice) {
	c.frame++
	for key, entry := range c.entries {
		if c.frame-entry.lastUsed > maxFramesInFlight &&
			(entry.alternate == nil || c.frame-entry.alternate.lastUsed > maxFramesInFlight) {
			entry.Destroy(device)
			delete(c.entries, key)
		}
	}
}

// A direct map lookup can borrow the scratch key. Only a newly retained
// entry needs an immutable copy.
func (c *combinedTargetDrawCache) prepareBytes(device *GPUDevice, signature []byte, specs []combinedTargetSpec, combineMat *Material, culler ViewCuller) (*combinedTargetDrawEntry, error) {
	if entry := c.entries[string(signature)]; entry.HasDrawings() && combineMat != nil && len(specs) != 0 {
		entry.lastUsed = c.frame
		return entry, nil
	}
	return c.Prepare(device, string(signature), specs, combineMat, culler)
}

func (c *combinedTargetDrawCache) Prepare(device *GPUDevice, signature string, specs []combinedTargetSpec, combineMat *Material, culler ViewCuller) (*combinedTargetDrawEntry, error) {
	defer tracing.NewRegion("combinedTargetDrawCache.Prepare").End()
	if signature == "" || len(specs) == 0 {
		return nil, nil
	}
	if combineMat == nil {
		return nil, errors.New("cannot prepare combined targets without a combine material")
	}
	if c.entries == nil {
		c.entries = make(map[string]*combinedTargetDrawEntry)
	}
	if entry, ok := c.entries[signature]; ok && entry.HasDrawings() {
		entry.lastUsed = c.frame
		return entry, nil
	}
	entry := &combinedTargetDrawEntry{
		signature: signature,
		drawings:  NewDrawings(),
		lastUsed:  c.frame,
	}
	entry.build(device, specs, combineMat, culler)
	// A burst can sleep for much longer than the in-flight window. Keep its
	// warmed drawing while the same scene is still being presented, without
	// running its GPU pass on empty frames. Pair only on a cache miss.
	if specs[0].distortion != nil && len(signature) > distortionSignatureBytes {
		entry.alternate = c.entries[signature[:len(signature)-distortionSignatureBytes]]
	} else if specs[0].distortion == nil {
		for key, other := range c.entries {
			if len(key) == len(signature)+distortionSignatureBytes && key[:len(signature)] == signature &&
				(entry.alternate == nil || other.lastUsed > entry.alternate.lastUsed) {
				entry.alternate = other
			}
		}
	}
	if other := entry.alternate; other != nil {
		if old := other.alternate; old != nil {
			old.alternate = nil
		}
		other.alternate = entry
	}
	c.entries[signature] = entry
	return entry, nil
}

func (c *combinedTargetDrawCache) Destroy(device *GPUDevice) {
	defer tracing.NewRegion("combinedTargetDrawCache.Destroy").End()
	for key, entry := range c.entries {
		if entry != nil {
			entry.Destroy(device)
		}
		delete(c.entries, key)
	}
}

func (c *combinedTargetDrawCache) EntryCount() int {
	return len(c.entries)
}

func (e *combinedTargetDrawEntry) HasDrawings() bool {
	return e != nil && e.drawings.HasDrawings() &&
		len(e.drawings.renderPassGroups) > 0 &&
		len(e.drawings.renderPassGroups[0].draws) > 0
}

func (e *combinedTargetDrawEntry) DrawsAndPass() ([]ShaderDraw, *RenderPass, bool) {
	if !e.HasDrawings() {
		return nil, nil, false
	}
	group := &e.drawings.renderPassGroups[0]
	return group.draws, group.renderPass, true
}

func (e *combinedTargetDrawEntry) InstanceGroups() []DrawInstanceGroup {
	draws, _, ok := e.DrawsAndPass()
	if !ok || len(draws) == 0 {
		return nil
	}
	return draws[0].instanceGroups
}

func (e *combinedTargetDrawEntry) Destroy(device *GPUDevice) {
	if e == nil {
		return
	}
	e.drawings.Destroy(device)
}

func (e *combinedTargetDrawEntry) build(device *GPUDevice, specs []combinedTargetSpec, combineMat *Material, culler ViewCuller) {
	defer tracing.NewRegion("combinedTargetDrawEntry.build").End()
	mesh := NewMeshQuad(device.Painter.caches.MeshCache())
	for i := range specs {
		sd := &ShaderDataCombine{NewShaderDataBase(), matrix.Color{1, 1, 1, 1}}
		if specs[i].premultiplied {
			sd.Color[3] = -1
		} else if specs[i].scene {
			// combine.frag uses the quad's alpha to identify the scene
			// attachment independently of UI layers and editor overlays.
			sd.Color[3] = 2
		}
		m := matrix.Mat4Identity()
		if specs[i].scene {
			// The composite quad remains full-screen. Send the normalized
			// camera rectangle in its otherwise unused model transform.
			if a := specs[i].area; a[2] > 0 && a[3] > 0 {
				m[12], m[13], m[0], m[5] = a[0], a[1], a[2], a[3]
			}
			if specs[i].pixelPerfect {
				sd.Color[3] = 3
			}
		}
		sd.SetModel(m)
		// All quads in this view share a pipeline layout. Only the scene
		// quad reads the optional fourth sampler.
		textures := []*Texture{specs[i].color, specs[i].position, specs[i].normal}
		if offsets := specs[i].distortion; offsets != nil {
			textures = append(textures, offsets)
		}
		mat := combineMat.CreateInstance(textures)
		e.drawings.AddDrawing(Drawing{
			Material:   mat,
			Mesh:       mesh,
			ShaderData: sd,
			Sort:       specs[i].sort,
			Layer:      RenderLayerUI,
			ViewCuller: culler,
		})
	}
	e.drawings.PreparePending(0)
}
