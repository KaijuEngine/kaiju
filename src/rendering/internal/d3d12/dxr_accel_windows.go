//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"syscall"
	"unsafe"
)

const (
	dxrASState         = 0x400000 // D3D12_RESOURCE_STATE_RAYTRACING_ACCELERATION_STRUCTURE
	dxrAllowUpdate     = 1
	dxrAllowCompaction = 2
	dxrPreferFastTrace = 4
	dxrPreferFastBuild = 8
	dxrPerformUpdate   = 0x20
	dxrBottomLevel     = 1
	dxrOpaque          = 1
	dxrInstanceSize    = 64
	dxrAllocation      = 64 << 10 // committed buffer alignment
)

type dxrDevice struct {
	device, list       uintptr // ID3D12Device5, ID3D12GraphicsCommandList4
	scratch, positions dxrBuffer
	skin               pipeline
	geometry           dxrTriangles
	queries            *dxrQueries
}

func (r *dxrDevice) close() {
	r.skin.close()
	release(r.list)
	release(r.device)
}

// DXRSupported only probes capabilities. Raster-only startup never requests
// the additional COM interfaces or creates ray resources.
func (d *Device) DXRSupported() bool {
	if d.device == 0 {
		return false
	}
	var options5 struct{ tiled, renderPass, rayTier uint32 }
	model := uint32(0x65) // inline ray queries require shader model 6.5
	return int32(call(d.device, 13, 27, uintptr(unsafe.Pointer(&options5)), unsafe.Sizeof(options5))) >= 0 &&
		options5.rayTier >= 11 &&
		int32(call(d.device, 13, 7, uintptr(unsafe.Pointer(&model)), unsafe.Sizeof(model))) >= 0 && model >= 0x65
}

func (d *Device) EnableDXR() error {
	if d.dxr.device != 0 {
		return nil
	}
	if !d.DXRSupported() {
		return errors.New("D3D12 ray queries require DXR tier 1.1 and shader model 6.5")
	}
	var dev, list uintptr
	iid := guid("8b4f173b-2fea-4b80-8f58-4307191ab95d")
	if err := check(call(d.device, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&dev))), "QueryInterface(ID3D12Device5)"); err != nil {
		return err
	}
	iid = guid("8754318e-d3a9-4541-98cf-645b50dc4874")
	if err := check(call(d.list, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&list))), "QueryInterface(ID3D12GraphicsCommandList4)"); err != nil {
		release(dev)
		return err
	}
	d.dxr.device, d.dxr.list = dev, list
	return nil
}

// dxrTriangles is a D3D12_RAYTRACING_GEOMETRY_DESC with Triangles active.
type dxrTriangles struct {
	kind, flags               uint32
	transform                 uintptr
	indexFormat, vertexFormat uint32
	indexCount, vertexCount   uint32
	indices, vertices, stride uintptr
}

type dxrInputs struct {
	kind, flags, count, layout uint32
	data                       uintptr // GPU instance address or pointer to CPU geometry descriptor
}

type dxrBuild struct {
	dest            uintptr
	inputs          dxrInputs
	source, scratch uintptr
}

type dxrPrebuild struct {
	result, build, update uint64
}

type dxrBuffer struct {
	resource, address uintptr
	size              uint64
}

func dxrAligned(size uint64) uint64 {
	return (size + dxrAllocation - 1) &^ (dxrAllocation - 1)
}

func (b *dxrBuffer) ensure(d *Device, bytes uint64, initial uint32) error {
	if bytes == 0 || bytes > 1<<40 {
		return errors.New("invalid DXR buffer size")
	}
	if b.size >= bytes {
		return nil
	}
	size := dxrAligned(bytes)
	resource, err := d.newResource(heapDefault, resourceDesc{
		dimension: 1, width: size, height: 1, depthOrArraySize: 1,
		mipLevels: 1, sampleCount: 1, layout: 1, flags: 4,
	}, initial, 0)
	if err != nil {
		return err
	}
	d.retire(b.resource)
	*b = dxrBuffer{resource, scalarCall(resource, 11), size}
	return nil
}

// Acceleration owns a bottom or top level structure. A zero value is ready
// for its first build. Keep the same object for compatible in-place refits.
type Acceleration struct {
	owner   *Device
	storage dxrBuffer
	key     dxrLayout
	sizes   dxrPrebuild
	compact *uint64
}

// Geometry flags and index topology must be unchanged on an update. Mesh
// index buffers are immutable. Only the vertex positions can be refreshed.
type dxrLayout struct {
	mesh            *Mesh
	indices         uintptr
	count, flags    uint32
	masked, skinned bool
}

func (a *Acceleration) Address() uintptr        { return a.storage.address }
func (a *Acceleration) Bytes() uint64           { return a.storage.size }
func (a *Acceleration) PendingCompaction() bool { return a.compact != nil }

func (a *Acceleration) Close() {
	if a != nil {
		a.owner.retire(a.storage.resource)
		*a = Acceleration{}
	}
}

func (d *Device) ScratchBytes() uint64 {
	n := d.dxr.scratch.size + d.dxr.positions.size
	if q := d.dxr.queries; q != nil {
		n += q.post.size
		for i := range q.slots {
			if q.slots[i].readback != 0 {
				n += dxrAllocation
			}
		}
	}
	return n
}

func (d *Device) FreeRayScratch() {
	r := &d.dxr
	d.retire(r.scratch.resource)
	d.retire(r.positions.resource)
	r.scratch, r.positions = dxrBuffer{}, dxrBuffer{}
	if r.queries != nil {
		r.queries.close(d)
		r.queries = nil
	}
}

func (d *Device) validBuild(a *Acceleration) bool {
	return d.recording && d.dxr.list != 0 && a != nil && (a.owner == nil || a.owner == d)
}

// BuildBLAS consumes the same indexed triangle stream as rasterization.
// A nil palette selects rigid geometry. An empty non-nil palette still
// dispatches skinning with the identity fallback for every joint.
func (d *Device) BuildBLAS(a *Acceleration, mesh *Mesh, masked, mutable bool, joints []byte) error {
	if !d.validBuild(a) || mesh == nil || mesh.owner != d || mesh.address == 0 ||
		mesh.indexCount == 0 || mesh.indexCount%3 != 0 || mesh.indexCount/3 > 1<<29 {
		return errors.New("invalid DXR triangle build")
	}
	const stride = unsafe.Sizeof(Vertex{})
	g := &d.dxr.geometry
	*g = dxrTriangles{
		indexFormat: formatR32Uint, vertexFormat: 6, // R32G32B32_FLOAT
		indexCount: mesh.indexCount, vertexCount: mesh.vertexCount,
		indices: mesh.address + stride*uintptr(mesh.vertexCount), vertices: mesh.address, stride: stride,
	}
	if !masked {
		g.flags = dxrOpaque
	}
	flags := uint32(dxrAllowCompaction | dxrPreferFastTrace)
	if mutable || joints != nil {
		flags = dxrAllowUpdate | dxrPreferFastBuild
	}
	d.transition(mesh.buffer, meshRead, computeRead)
	defer d.transition(mesh.buffer, computeRead, meshRead)
	if joints != nil {
		if err := d.skinDXR(mesh, joints); err != nil {
			return err
		}
		g.vertices, g.stride = d.dxr.positions.address, 12
	}
	// The descriptor lives on the device, not the movable goroutine stack.
	inputs := dxrInputs{kind: dxrBottomLevel, flags: flags, count: 1, data: uintptr(unsafe.Pointer(g))}
	key := dxrLayout{mesh: mesh, indices: g.indices, count: mesh.indexCount, flags: flags, masked: masked, skinned: joints != nil}
	return d.buildDXR(a, key, inputs)
}

// BuildTLAS accepts an array of D3D12_RAYTRACING_INSTANCE_DESC records.
// All instances must have active (nonzero) bottom-level addresses. Updates
// may change any instance field while retaining the same instance count.
func (d *Device) BuildTLAS(a *Acceleration, instances []byte) error {
	if !d.validBuild(a) || len(instances) == 0 || len(instances)%dxrInstanceSize != 0 || len(instances)/dxrInstanceSize > 1<<24 {
		return errors.New("invalid DXR instance build")
	}
	addr, err := d.stage(instances)
	if err != nil {
		return err
	}
	key := dxrLayout{count: uint32(len(instances) / dxrInstanceSize), flags: dxrAllowUpdate | dxrPreferFastTrace}
	return d.buildDXR(a, key, dxrInputs{flags: key.flags, count: key.count, data: addr})
}

func (d *Device) buildDXR(a *Acceleration, key dxrLayout, inputs dxrInputs) error {
	r := &d.dxr
	sizes := a.sizes
	refit := a.key == key && inputs.flags&dxrAllowUpdate != 0
	if a.key != key {
		sizes = dxrPrebuild{}
		syscall.SyscallN(method(r.device, 63), r.device, uintptr(unsafe.Pointer(&inputs)), uintptr(unsafe.Pointer(&sizes)))
		if sizes.result == 0 {
			return errors.New("invalid DXR acceleration structure prebuild")
		}
	}
	// Scratch and postbuild buffers promote from COMMON on first UAV use.
	// AS resources must remain in their dedicated state for their lifetime.
	if err := r.scratch.ensure(d, max(sizes.build, sizes.update, 256), 0); err != nil {
		return err
	}
	if err := a.storage.ensure(d, sizes.result, dxrASState); err != nil {
		return err
	}
	a.key, a.sizes, a.owner, a.compact = key, sizes, d, nil
	build := dxrBuild{dest: a.Address(), inputs: inputs, scratch: r.scratch.address}
	if refit {
		build.source = build.dest
		build.inputs.flags |= dxrPerformUpdate
	}
	if inputs.flags&dxrAllowCompaction != 0 && a.Bytes() > dxrAllocation {
		if addr := d.requestCompaction(a); addr != 0 {
			post := dxrPostbuild{address: addr}
			syscall.SyscallN(method(r.list, 72), r.list, uintptr(unsafe.Pointer(&build)), 1, uintptr(unsafe.Pointer(&post)))
			d.dxrBarrier()
			return nil
		}
	}
	syscall.SyscallN(method(r.list, 72), r.list, uintptr(unsafe.Pointer(&build)), 0, 0)
	d.dxrBarrier()
	return nil
}

// Publish the result to subsequent builds and traversal, and allow the
// next build on the direct queue to reuse the shared scratch range.
func (d *Device) dxrBarrier() {
	barrier := particleTransition{kind: 2} // global UAV barrier
	syscall.SyscallN(method(d.list, 26), d.list, 1, uintptr(unsafe.Pointer(&barrier)))
}
