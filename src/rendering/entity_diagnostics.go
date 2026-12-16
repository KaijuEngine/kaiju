package rendering

import "kaijuengine.com/matrix"

// TransformDrawing describes a registered instance, not pixel visibility.
// Several submeshes or passes may share a transform.
type TransformDrawing struct {
	Mesh         string `json:"mesh"`
	Material     string `json:"material"`
	Active       bool   `json:"active"`
	CullingKnown bool   `json:"cullingKnown"`
	Culled       bool   `json:"culled"`
}

// InspectTransform snapshots prepared mesh instances on the host thread. It
// excludes shadow passes, static batches and sprites without per-entity draws.
func (d *Drawings) InspectTransform(t *matrix.Transform, view *RenderView) []TransformDrawing {
	d.mutex.RLock()
	defer d.mutex.RUnlock()
	result := []TransformDrawing{}
	d.eachTransformDrawing(t, func(g *DrawInstanceGroup, b *ShaderDataBase) {
		culled, known := b.viewCullStates[view]
		result = append(result, TransformDrawing{
			Mesh: g.Mesh.Key(), Material: g.MaterialInstance.Id, Active: !b.deactivated,
			CullingKnown: known, Culled: culled,
		})
	})
	return result
}

// Called under d.mutex. A shared mesh may be used by many independent actors.
func (d *Drawings) eachTransformDrawing(t *matrix.Transform, visit func(*DrawInstanceGroup, *ShaderDataBase)) {
	if t == nil {
		return
	}
	for _, step := range d.plan {
		if step.shadow {
			continue
		}
		pass := &d.renderPassGroups[step.group]
		for i := range pass.draws {
			groups := pass.draws[i].instanceGroups
			for j := range groups {
				g := &groups[j]
				if g.destroyed || g.static != nil || g.spriteBatch {
					continue
				}
				for _, instance := range g.Instances {
					b := instance.Base()
					if b.transform == t && !b.destroyed {
						visit(g, b)
					}
				}
			}
		}
	}
}

// OmitTransformOnce requests a diagnostic frame without a transform's mesh
// instances. Only capture sees the temporary state, never gameplay, and even a
// failed presentation leaves the next capture unmodified.
func (d *Drawings) OmitTransformOnce(t *matrix.Transform) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.omitNext = t
}

func (d *Drawings) omitForCapture() func() {
	t := d.omitNext
	d.omitNext = nil
	var restore []*ShaderDataBase
	d.eachTransformDrawing(t, func(_ *DrawInstanceGroup, b *ShaderDataBase) {
		// Leave linked shadows and lifecycle followers alone. Calling
		// Activate on a parent would re-enable manually hidden followers.
		if !b.deactivated {
			b.deactivated = true
			b.noteMembershipChange()
			restore = append(restore, b)
		}
	})
	return func() {
		for _, b := range restore {
			b.deactivated = false
			b.noteMembershipChange()
		}
	}
}
