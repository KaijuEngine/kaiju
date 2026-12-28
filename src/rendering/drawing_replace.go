// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"fmt"
	"log/slog"
	"slices"
)

// Replacement only runs between frames. Include registrations still queued by
// the update thread as well as draws already captured for one or more views.
func (d *Drawings) replaceProgram(device *GPUDevice, shaders *ShaderCache, old, next *Material) error {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.pendingMu.Lock()
	defer d.pendingMu.Unlock()
	old.mutex.Lock()
	defer old.mutex.Unlock()

	plan, err := d.planReplacement(old, next)
	if err != nil {
		return err
	}
	err = shaders.exchangeProgram(old.programShaders(), next.programShaders(), func() {
		plan.publish(d, device, old, next)
	})
	if err == nil && len(plan.dropped) > 0 {
		slog.Warn("Material reload dropped removed or retyped overrides", "material", old.Id, "countByParameter", plan.dropped)
	}
	return err
}

type drawingReplacement struct {
	remove  map[*Material]bool
	draws   []Drawing
	migrate map[*PropertyDrawInstance]func()
	dynamic []dynamicReplacement
	dropped map[string]int
}

func (d *Drawings) planReplacement(old, next *Material) (*drawingReplacement, error) {
	p := &drawingReplacement{
		remove:  map[*Material]bool{old: true},
		migrate: make(map[*PropertyDrawInstance]func()),
	}
	// Private instances are intentionally absent from old.Instances. Include
	// receivers retained by Stage even when they have no drawing this frame.
	for _, ref := range old.dynamicInstances {
		if inst := ref.Value(); inst != nil && inst.Shader != nil {
			change, err := prepareDynamicReplacement(inst, next)
			if err != nil {
				return nil, err
			}
			p.dynamic = append(p.dynamic, change)
		}
	}
	if old.pickingVariant != nil {
		p.remove[old.pickingVariant] = true
	}
	if old.selectionVariant != nil {
		p.remove[old.selectionVariant] = true
	}
	for _, m := range old.shadowVariants {
		if m != nil {
			p.remove[m] = true
		}
	}
	for i := range d.renderPassGroups {
		for _, shader := range d.renderPassGroups[i].draws {
			if !p.remove[shader.material.SelectRoot()] {
				continue
			}
			for j := range shader.instanceGroups {
				g := &shader.instanceGroups[j]
				if g.destroyed {
					continue
				}
				for _, instance := range g.Instances {
					drawing := Drawing{Static: g.static, SkipShadows: g.skipShadows, Material: g.MaterialInstance,
						Mesh: g.Mesh, ShaderData: instance, Transform: instance.Base().Transform(), Sort: g.sort,
						Layer: g.Layer, ViewCuller: g.viewCuller}
					if err := p.collect(drawing, old, next); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	for _, drawing := range d.backDraws {
		if p.remove[drawing.Material.SelectRoot()] {
			if err := p.collect(drawing, old, next); err != nil {
				return nil, err
			}
		}
	}
	for _, drawing := range p.draws {
		if pick, ok := drawing.ShaderData.(*materialPickingInstance); ok && p.migrate[pick.surface] == nil {
			return nil, fmt.Errorf("material %q: picking draw has no registered surface", old.Id)
		}
	}
	if len(p.migrate) != 0 && p.sharedOutsideProgram(d) {
		return nil, fmt.Errorf("material %q: another material shares an instance, use separate instances before replacing the program", old.Id)
	}
	return p, nil
}

// An unrelated pass can share the same object as this surface, but its
// captured stream retains the old stride. Only inspect other groups during
// structural replacements, once we know the complete set of migrating draws.
func (p *drawingReplacement) sharedOutsideProgram(d *Drawings) bool {
	affected := func(instance DrawInstance) bool {
		switch v := instance.(type) {
		case *PropertyDrawInstance:
			return p.migrate[v] != nil
		case *materialPickingInstance:
			return p.migrate[v.surface] != nil && !v.IsDestroyed()
		}
		return false
	}
	for i := range d.renderPassGroups {
		for _, shader := range d.renderPassGroups[i].draws {
			if p.remove[shader.material.SelectRoot()] {
				continue
			}
			for j := range shader.instanceGroups {
				group := &shader.instanceGroups[j]
				if !group.destroyed && slices.ContainsFunc(group.Instances, affected) {
					return true
				}
			}
		}
	}
	for _, drawing := range d.backDraws {
		if !p.remove[drawing.Material.SelectRoot()] && affected(drawing.ShaderData) {
			return true
		}
	}
	return false
}

func (p *drawingReplacement) collect(d Drawing, old, next *Material) error {
	if d.ShaderData.IsDestroyed() {
		return nil
	}
	root := d.Material.SelectRoot()
	switch root {
	case old:
		draw, ok := d.ShaderData.(*PropertyDrawInstance)
		if !ok {
			return fmt.Errorf("material %q: cannot migrate %T", old.Id, d.ShaderData)
		}
		if d.Static != nil && next.IsTransparent() {
			return fmt.Errorf("material %q: static instance streams require opaque or masked coverage", old.Id)
		}
		if p.migrate[draw] == nil {
			commit, dropped, err := preparePropertyMigration(draw, next)
			if err != nil {
				return err
			}
			for _, id := range dropped {
				if p.dropped == nil {
					p.dropped = make(map[string]int)
				}
				p.dropped[id]++
			}
			p.migrate[draw] = commit
		}
	case old.pickingVariant, old.selectionVariant:
		if _, ok := d.ShaderData.(*materialPickingInstance); !ok || next.pickingVariant == nil {
			return fmt.Errorf("material %q: replacement needs an editor picking variant", old.Id)
		}
		if root == old.selectionVariant && next.selectionVariant == nil {
			return fmt.Errorf("material %q: replacement needs an editor selection variant", old.Id)
		}
	default:
		// Depth draws share the surface record. PreparePending regenerates
		// exactly the new cascade set using the original SkipShadows flag.
		return nil
	}
	p.draws = append(p.draws, d)
	return nil
}

// publish has no fallible driver work. Detach streams without calling Clear,
// which would destroy the artist's live instances and their pose followers.
func (p *drawingReplacement) publish(d *Drawings, device *GPUDevice, old, next *Material) {
	for i := range d.renderPassGroups {
		pass := &d.renderPassGroups[i]
		pass.draws = slices.DeleteFunc(pass.draws, func(shader ShaderDraw) bool {
			if !p.remove[shader.material.SelectRoot()] {
				return false
			}
			for j := range shader.instanceGroups {
				g := &shader.instanceGroups[j]
				for _, instance := range g.Instances {
					g.untrackInstance(instance.Base())
				}
				if !g.destroyed {
					device.LogicalDevice.releaseGroup(g)
				}
			}
			return true
		})
	}
	d.backDraws = slices.DeleteFunc(d.backDraws, func(drawing Drawing) bool {
		return p.remove[drawing.Material.SelectRoot()]
	})
	for _, change := range p.dynamic {
		change.publish(old, next)
	}
	old.adoptProgram(next)
	for _, commit := range p.migrate {
		commit()
	}
	for i := range p.draws {
		if _, ok := p.draws[i].ShaderData.(*PropertyDrawInstance); ok {
			p.draws[i].bindPicking()
		}
	}
	for i := range p.draws {
		if pick, ok := p.draws[i].ShaderData.(*materialPickingInstance); ok {
			id := pick.record[len(pick.record)-1]
			pick.record = make([]uint32, len(pick.surface.record)+1)
			pick.record[len(pick.surface.record)] = id
			p.draws[i].Material = pick.material()
		}
	}
	d.backDraws = append(d.backDraws, p.draws...)
}
