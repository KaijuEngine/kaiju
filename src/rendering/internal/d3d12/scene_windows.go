//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"math"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

type sceneImages struct {
	probe                screenPass
	color, depth, hdr    Texture
	ids, mask, pickDepth *Target
	used                 bool
	ready                [3]bool
}

func (s *sceneImages) close() {
	s.probe.close()
	s.color.Close()
	s.depth.Close()
	s.hdr.Close()
	s.ids.Close()
	s.mask.Close()
	s.pickDepth.Close()
}

func probeFormat(count uint32) uint32 {
	if count == 3 {
		return RGBA16Float
	}
	return RGBA32Float
}

// Material Studio runs a single diagnostic pass per isolated replay.
// Probes use seven full-precision outputs. Coverage counts fragments on
// three half-precision attachments with depth disabled.
func (d *Device) BeginProbe(count int) ([]Texture, error) {
	if !d.recording || (count != 3 && count != 7) {
		return nil, errors.New("invalid D3D12 Studio probe")
	}
	if err := d.ResolveOIT(); err != nil {
		return nil, err
	}
	s := d.sceneForView()
	if s.probe.targets == nil {
		s.probe.targets = make(map[[2]int]*screenTargets)
	}
	if prev := s.probe.targets[[2]int{d.targetWidth, d.targetHeight}]; prev != nil && len(prev.images) != count {
		return nil, errors.New("D3D12 Studio probe layout changed during replay")
	}
	dsv, err := d.beginPrivateDepth(s)
	if err != nil {
		return nil, err
	}
	old := d.depthDSV
	d.depthDSV = dsv
	formats := make([]uint32, count)
	for i := range formats {
		formats[i] = probeFormat(uint32(count))
	}
	err = d.beginAttachments(&s.probe, formats, make([][4]float32, count))
	d.depthDSV = old
	if err != nil {
		d.transition(s.pickDepth.image, depthWrite, targetRead)
		return nil, err
	}
	return s.probe.active.images, nil
}

func (d *Device) EndProbe() {
	d.finishAttachments(&d.scene.probe)
	d.transition(d.scene.pickDepth.image, depthWrite, targetRead)
}

func (d *Device) beginPrivateDepth(s *sceneImages) (uintptr, error) {
	if s.pickDepth == nil {
		var err error
		s.pickDepth, err = d.NewTarget(d.targetWidth, d.targetHeight, true)
		if err != nil {
			return 0, err
		}
	}
	d.transition(s.pickDepth.image, targetRead, depthWrite)
	dsv := cpuStart(s.pickDepth.views)
	scalarCall(d.list, 47, dsv, 1, uintptr(math.Float32bits(1)), 0, 0, 0)
	return dsv, nil
}

// An unused size was last referenced at least two frames ago.
func (d *Device) resetScenes() {
	for key, s := range d.scenes {
		if !s.used {
			s.close()
			delete(d.scenes, key)
		}
		s.used = false
	}
	d.ResetSceneInputs()
}

func (d *Device) ResetSceneInputs() { d.scene = nil }

func (d *Device) sceneForView() *sceneImages {
	size := [2]int{d.targetWidth, d.targetHeight}
	if d.scenes == nil {
		d.scenes = make(map[[2]int]*sceneImages)
	}
	s := d.scenes[size]
	if s == nil {
		s = &sceneImages{}
		d.scenes[size] = s
	}
	if d.scene != s {
		s.used = true
		s.ready = [3]bool{}
		d.scene = s
	}
	return s
}

// SceneInput snapshots the opaque frame once per view. Never sample an
// attachment while it is bound for depth testing or radiance writes.
func (d *Device) SceneInput(depth bool) (*Texture, error) {
	if !d.recording {
		return nil, errors.New("D3D12 scene input outside frame")
	}
	s := d.sceneForView()
	index := 0
	t := &s.color
	src := d.frameColor.image
	format, state := uint32(formatRGBA8UNorm), uint32(resourceRenderTarget)
	if depth {
		index, t, src, format, state = 1, &s.depth, d.depth, 39, depthWrite
		if d.activeDepth != nil {
			src = d.activeDepth.image
		}
	} else if world := d.world.active; world != nil {
		// Same-sized views can use different paths in a single command list.
		// Keep FP16 world snapshots distinct from display color snapshots.
		index, t = 2, &s.hdr
		src, format = world.images[0].image, world.images[0].format
	} else if d.activeColor != nil {
		src, format = d.activeColor.image, d.activeColor.format
	}
	if s.ready[index] {
		return t, nil
	}
	if t.image == 0 {
		desc := resourceDesc{dimension: 3, width: uint64(d.targetWidth), height: uint32(d.targetHeight), depthOrArraySize: 1, mipLevels: 1, format: format, sampleCount: 1}
		image, err := d.newResource(heapDefault, desc, targetRead, 0)
		if err != nil {
			return nil, err
		}
		*t = Texture{owner: d, image: image, width: d.targetWidth, height: d.targetHeight, format: format, depthSRV: depth, linear: !depth}
	}
	if t.format != format {
		return nil, errors.New("incompatible D3D12 scene snapshot format")
	}
	d.transition(src, state, resourceCopySource)
	d.transition(t.image, targetRead, resourceCopyDest)
	scalarCall(d.list, 17, t.image, src) // CopyResource
	d.transition(src, resourceCopySource, state)
	d.transition(t.image, resourceCopyDest, targetRead)
	s.ready[index] = true
	return t, nil
}

// Overlay geometry tests against other gizmos, never against the world.
// Keep the opaque depth intact for marker occlusion and later passes.
func (d *Device) BeginOverlay() error {
	if !d.recording || d.world.active != nil {
		return errors.New("D3D12 overlay requires a resolved frame")
	}
	if err := d.ResolveOIT(); err != nil {
		return err
	}
	dsv, err := d.beginPrivateDepth(d.sceneForView())
	if err != nil {
		return err
	}
	syscall.SyscallN(method(d.list, 46), d.list, 1, uintptr(unsafe.Pointer(&d.colorRTV)), 0, uintptr(unsafe.Pointer(&dsv)))
	return nil
}

func (d *Device) EndOverlay() {
	d.bindWorld()
	d.transition(d.scene.pickDepth.image, depthWrite, targetRead)
}

// Picking uses its own depth buffer while selection tests the opaque depth.
func (d *Device) BeginIDs(selection bool) (*Target, error) {
	if !d.recording {
		return nil, errors.New("D3D12 ID pass outside frame")
	}
	if err := d.ResolveOIT(); err != nil {
		return nil, err
	}
	s := d.sceneForView()
	slot := &s.ids
	if selection {
		slot = &s.mask
	}
	var err error
	if *slot == nil {
		*slot, err = d.newTarget(d.targetWidth, d.targetHeight, false, formatR32Uint)
		if err != nil {
			return nil, err
		}
		(*slot).linear = false
	}
	dsv := d.depthDSV
	if !selection {
		dsv, err = d.beginPrivateDepth(s)
		if err != nil {
			return nil, err
		}
	}
	t := *slot
	t.active = true
	d.transition(t.image, targetRead, resourceRenderTarget)
	rtv := cpuStart(t.views)
	var clear [4]float32
	syscall.SyscallN(method(d.list, 48), d.list, rtv, uintptr(unsafe.Pointer(&clear)), 0, 0)
	syscall.SyscallN(method(d.list, 46), d.list, 1, uintptr(unsafe.Pointer(&rtv)), 0, uintptr(unsafe.Pointer(&dsv)))
	return t, nil
}

func (d *Device) EndIDs(t *Target) error {
	defer d.bindWorld()
	t.active = false
	d.transition(t.image, resourceRenderTarget, targetRead)
	if t == d.scene.ids {
		d.transition(d.scene.pickDepth.image, depthWrite, targetRead)
		return nil
	}
	w := d.world.active
	if w == nil {
		return errors.New("D3D12 selection requires active world position attachment")
	}
	o := &d.selection
	if o.triangle.buffer == 0 {
		vertices := [3]Vertex{{Position: [3]float32{-1, -1, 0}}, {Position: [3]float32{3, -1, 0}}, {Position: [3]float32{-1, 3, 0}}}
		if err := d.initScreenPass(o, "composite", vertices, []Input{{Format: 6}}); err != nil {
			return err
		}
		o.resolve.Selection = true
		o.resolve.Blend = false
		o.resolve.PS = dxil.LookupName("editor_selection_resolve.frag.spv")
	}
	// Resolve IDs into the position attachment's flag channel only.
	syscall.SyscallN(method(d.list, 46), d.list, 1, uintptr(unsafe.Pointer(&w.rtvs[1])), 0, 0)
	return d.DrawProgram(&o.resolve, &o.triangle, make([]byte, 4), 4, Bindings{Textures: map[uint32][]*Texture{0: {t.Sample()}}})
}
