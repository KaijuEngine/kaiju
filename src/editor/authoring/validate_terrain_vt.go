package authoring

import (
	"fmt"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/localization"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

type vtExtent struct{ minimum, maximum matrix.Vec3 }
type vtReceiver struct {
	bounds vtExtent
	err    error
}

type vtMaterialKey struct {
	id     string
	linked bool
}

// Cache compiled receiver defaults by material for this Stage only.
// Object overrides and slot ownership still need checking on each mesh.
type terrainVTCheck struct {
	volumes      map[string]vtExtent
	materials    map[vtMaterialKey]vtReceiver
	assets       map[string]bool
	participants map[string]ValidationIssue
}

func (v *terrainVTCheck) validate(d *Document, e *entity, c response.TerrainVT, slots map[int]bool) error {
	if err := c.Validate(); err != nil {
		return err
	}
	if e.Mesh == "" {
		return localization.Errorf("TerrainVT requires a mesh on this entity")
	}
	bounds := vtExtent{c.Minimum, c.Maximum}
	if c.Asset == "" {
		if prior, ok := v.volumes[c.Volume]; ok && prior != bounds {
			return localization.Errorf("match Minimum and Maximum on all participants in terrain volume %q", c.Volume)
		}
		v.volumes[c.Volume] = bounds
	}
	if !c.UsesDynamicTextures() {
		return nil
	}
	for i := range 2 {
		if slots[i] {
			return localization.Errorf("texture slot %d is already bound", i)
		}
		slots[i] = true
	}
	key := vtMaterialKey{e.Material, c.Asset != ""}
	graph, ok := v.materials[key]
	if !ok {
		graph.bounds, graph.err = d.terrainReceiver(key)
		v.materials[key] = graph
	}
	if graph.err != nil || key.linked {
		return graph.err
	}
	for _, property := range e.ShaderData {
		if property.Name != "vtMin" && property.Name != "vtMax" {
			continue
		}
		value, err := vector(property.Value)
		if err != nil {
			return fmt.Errorf("%s: %w", property.Name, err)
		}
		if property.Name == "vtMin" {
			graph.bounds.minimum = value
		} else {
			graph.bounds.maximum = value
		}
	}
	if graph.bounds != bounds {
		return localization.Errorf("match material vtMin and vtMax to the bounds of terrain volume %q", c.Volume)
	}
	return nil
}

func (d *Document) terrainReceiver(key vtMaterialKey) (vtExtent, error) {
	state, _, _, err := d.OpenStudio(key.id)
	if err != nil {
		return vtExtent{}, localization.Errorf("choose a Mesh Terrain Receiver material: %w", err)
	}
	program, err := materials.Compile(state.Doc)
	if err != nil {
		return vtExtent{}, err
	}
	layout, err := program.RendererLayout()
	if err != nil {
		return vtExtent{}, err
	}
	for i, target := range []struct{ name, filter string }{{"vt0Table", "nearest"}, {"vt1Atlas", "linear"}} {
		if i >= len(layout.Samplers) || layout.Samplers[i].Texture.Name != target.name || layout.Samplers[i].Texture.Type != materials.Texture2D || layout.Samplers[i].Sampler.Asset != target.filter {
			return vtExtent{}, localization.Errorf("terrain receiver requires %s with %s filtering in slot %d", target.name, target.filter, i)
		}
	}
	if key.linked {
		for _, mod := range program.Modules {
			if mod.Stage == materials.Fragment && mod.SamplesRVT() {
				return vtExtent{}, nil
			}
		}
		return vtExtent{}, localization.Errorf("linked RVT receiver needs a connected RVT Sample node or the rvt-receiver preset")
	}
	lo, hi := ms.Parameter(&state.Doc, "vtMin"), ms.Parameter(&state.Doc, "vtMax")
	if lo == nil || hi == nil || lo.Type != materials.Vec3 || hi.Type != materials.Vec3 || len(lo.Default) != 3 || len(hi.Default) != 3 {
		return vtExtent{}, localization.Errorf("terrain receiver requires vtMin and vtMax vector parameters")
	}
	return vtExtent{matrix.Vec3(lo.Default), matrix.Vec3(hi.Default)}, nil
}
