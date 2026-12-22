package rendering

import (
	"unsafe"

	"kaijuengine.com/build"
)

func (drawing *Drawing) bindPicking() {
	if !build.Editor {
		return
	}
	if src, ok := drawing.ShaderData.(*PropertyDrawInstance); ok {
		src.picking = nil
		src.boundMaterial = drawing.Material
		if variant := drawing.Material.SelectRoot().pickingVariant; variant != nil {
			src.picking = drawing.Material.variantInstance(variant, drawing.Material.Textures)
		}
	}
}

// BoundMaterial is the editor's current surface binding. After a structural
// reload its texture slots follow the new shader's sampler order.
func (d *PropertyDrawInstance) BoundMaterial() *Material { return d.boundMaterial }

// PickingInstance follows the source's material parameters, texture bindings,
// pose and lifetime. Each pick ID and visibility record remains independent.
func (d *PropertyDrawInstance) PickingInstance(id uint32) (*Material, DrawInstance) {
	if d.picking == nil {
		return nil, nil
	}
	return d.picking, d.newPickingInstance(id)
}

func (d *PropertyDrawInstance) newPickingInstance(id uint32) *materialPickingInstance {
	p := &materialPickingInstance{ShaderDataBase: NewShaderDataBase(), surface: d, record: make([]uint32, len(d.record)+1)}
	p.record[len(d.record)] = id
	p.SetModel(d.InitModel)
	if d.deactivated {
		p.Deactivate()
	}
	LinkDrawInstanceLifecycle(d, p)
	return p
}

// SetSelectionOutline returns a drawing to register only on first selection.
// The linked record survives deselection and follows pose and material edits.
func (d *PropertyDrawInstance) SetSelectionOutline(flags uint32) (*Material, DrawInstance) {
	if p := d.selection; p != nil {
		p.record[len(p.record)-1] = flags
		if flags == 0 {
			p.Deactivate()
		} else if !d.deactivated {
			p.Activate()
			p.MarkDataChanged()
		}
		return nil, nil
	}
	if flags == 0 || d.picking == nil || d.boundMaterial.SelectRoot().selectionVariant == nil {
		return nil, nil
	}
	d.selection = d.newPickingInstance(flags)
	return d.selection.material(), d.selection
}

func (p *materialPickingInstance) material() *Material {
	if p.surface.selection == p {
		m := p.surface.boundMaterial
		return m.variantInstance(m.SelectRoot().selectionVariant, m.Textures)
	}
	return p.surface.picking
}

func (p *materialPickingInstance) Activate() {
	// Reactivating a hidden surface must not select it.
	if p.surface.selection != p || p.record[len(p.record)-1] != 0 {
		p.ShaderDataBase.Activate()
	}
}

type materialPickingInstance struct {
	ShaderDataBase
	surface *PropertyDrawInstance
	record  []uint32
}

func (p *materialPickingInstance) Size() int { return len(p.record) * 4 }
func (p *materialPickingInstance) SkinningHeader() *SkinnedShaderDataHeader {
	return p.surface.SkinningHeader()
}
func (p *materialPickingInstance) InstanceBoundDataSize() int {
	return p.surface.InstanceBoundDataSize()
}
func (p *materialPickingInstance) BoundDataPointer() unsafe.Pointer {
	return p.surface.BoundDataPointer()
}
func (p *materialPickingInstance) UpdateBoundData() bool { return p.surface.UpdateBoundData() }
func (p *materialPickingInstance) DataPointer() unsafe.Pointer {
	p.surface.refresh(p.surface.source.current.Load())
	const first = int(ShaderBaseDataSize) / 4
	copy(p.record[first:], p.surface.record[first:])
	ptr := unsafe.Pointer(&p.record[0])
	*(*gpuMat4)(ptr) = packMat4(p.model)
	return ptr
}
