package rendering

import (
	"unsafe"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

func (drawing *Drawing) bindPicking() {
	if !build.Editor {
		return
	}
	if src, ok := drawing.ShaderData.(*PropertyDrawInstance); ok {
		src.picking = nil
		src.boundMaterial = drawing.Material
		if variant := drawing.Material.SelectRoot().pickingVariant; variant != nil {
			src.picking = variant.CreateInstance(drawing.Material.Textures)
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
	p := &materialPickingInstance{ShaderDataBase: NewShaderDataBase(), surface: d, record: make([]uint32, len(d.record)+1)}
	p.record[len(d.record)] = id
	p.SetModel(d.InitModel)
	if d.deactivated {
		p.Deactivate()
	}
	LinkDrawInstanceLifecycle(d, p)
	return d.picking, p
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
	*(*matrix.Mat4)(ptr) = p.model
	return ptr
}
