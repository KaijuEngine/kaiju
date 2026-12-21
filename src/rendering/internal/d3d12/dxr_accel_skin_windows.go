//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

func (d *Device) dxrSkinKernel() error {
	code := dxil.LookupName("dxr_skin.comp.spv")
	if len(code) == 0 {
		return errors.New("missing DXR skin shader")
	}
	params := [...]rootParameter{
		{kind: 2, space: 1},
		{kind: 3, count: dxil.Register(0)},
		{kind: 3, count: dxil.Register(1)},
		{kind: 4, count: dxil.Register(2)},
	}
	root, err := d.createSignature(rootDescription{count: uint32(len(params)), params: &params[0]})
	if err != nil {
		return err
	}
	p := pipeline{signature: root}
	desc := computePipelineDesc{root: root, cs: shaderBytecode{&code[0], uintptr(len(code))}}
	hr := call(d.device, 11, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidPipelineState)), uintptr(unsafe.Pointer(&p.state)))
	if err := check(hr, "CreateComputePipelineState(ray_skin)"); err != nil {
		p.close()
		return err
	}
	d.dxr.skin = p
	return nil
}

func (d *Device) skinDXR(mesh *Mesh, joints []byte) error {
	if len(joints)%64 != 0 || uint64(len(joints)) > 1<<32 || mesh.vertexCount > 65535*64 {
		return errors.New("invalid DXR skinning input")
	}
	if d.dxr.skin.state == 0 {
		if err := d.dxrSkinKernel(); err != nil {
			return err
		}
	}
	const stride = uint32(unsafe.Sizeof(Vertex{})) / 4
	const ids = uint32(unsafe.Offsetof(Vertex{}.JointIds)) / 4
	push := [...]uint32{mesh.vertexCount, stride, ids, uint32(len(joints) / 64)}
	args, err := d.stage(unsafe.Slice((*byte)(unsafe.Pointer(&push)), unsafe.Sizeof(push)))
	if err != nil {
		return err
	}
	palette, err := d.stage(joints)
	if err != nil {
		return err
	}
	dst := &d.dxr.positions
	previous := dst.resource
	if err := dst.ensure(d, uint64(mesh.vertexCount)*12, 0); err != nil {
		return err
	}
	if dst.resource == previous {
		d.transition(dst.resource, computeRead, uavState)
	}
	d.graphics.unbind()
	scalarCall(d.list, 25, d.dxr.skin.state)
	scalarCall(d.list, 29, d.dxr.skin.signature)
	scalarCall(d.list, 37, 0, args)
	scalarCall(d.list, 39, 1, mesh.address)
	scalarCall(d.list, 39, 2, palette)
	scalarCall(d.list, 41, 3, dst.address)
	scalarCall(d.list, 14, uintptr((mesh.vertexCount+63)/64), 1, 1)
	d.transition(dst.resource, uavState, computeRead)
	return nil
}
