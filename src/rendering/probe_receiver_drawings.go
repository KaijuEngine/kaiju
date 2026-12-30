// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

// SetProbeReceiver queues a render-only geometry change for an existing
// rigid Stage surface. Multiple changes before the next capture coalesce.
func (d *Drawings) SetProbeReceiver(instance DrawInstance, mesh *Mesh) {
	d.pendingMu.Lock()
	defer d.pendingMu.Unlock()
	if d.probeReceivers == nil {
		d.probeReceivers = make(map[*ShaderDataBase]*Mesh)
	}
	d.probeReceivers[instance.Base()] = mesh
}

// PreparePending owns the group lists. Move the same shader records, including
// any shared prepass, without registering duplicate casters or modifying the
// independent editor picking draws. Reuse the existing pass and shader.
func (d *Drawings) regroupProbeReceivers(updates map[*ShaderDataBase]*Mesh, pending []Drawing) {
	for i := range pending {
		if mesh := updates[pending[i].ShaderData.Base()]; mesh != nil && pending[i].Static == nil {
			pending[i].Mesh = mesh
		}
	}
	var moved []Drawing
	for pi := range d.renderPassGroups {
		pass := &d.renderPassGroups[pi]
		for si := range pass.draws {
			groups := pass.draws[si].instanceGroups
			for gi := range groups {
				g := &groups[gi]
				if g.static != nil || g.destroyed || g.spriteBatch {
					continue
				}
				keep := g.Instances[:0]
				for _, instance := range g.Instances {
					base := instance.Base()
					mesh := updates[base]
					if mesh == nil || mesh == g.Mesh || base.IsDestroyed() {
						keep = append(keep, instance)
						continue
					}
					g.untrackInstance(base)
					moved = append(moved, Drawing{Mesh: mesh, ShaderData: instance, Material: g.MaterialInstance, Transform: base.Transform(), ViewCuller: g.viewCuller, Layer: g.Layer, Sort: g.sort, SkipShadows: g.skipShadows})
				}
				if len(keep) != len(g.Instances) {
					clear(g.Instances[len(keep):])
					g.Instances = keep
					g.rawData.length = g.TotalSize()
					g.journal.noteMembership()
					g.syncViewStateTemplates()
				}
			}
		}
		for i := range moved {
			d.addToRenderPassGroup(&moved[i], pass)
		}
		moved = moved[:0]
	}
}
