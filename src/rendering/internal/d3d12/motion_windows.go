//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/coordinates"
)

// RasterSize keeps the full output attachments for the reconstruction pass.
func (d *Device) RasterSize(w, h int) {
	viewport := coordinates.Direct3DViewport(float32(w), float32(h))
	syscall.SyscallN(method(d.list, 21), d.list, 1, uintptr(unsafe.Pointer(&viewport)))
	d.Scissor(0, 0, uint32(w), uint32(h))
}

func (d *Device) BeginMotion() error {
	return d.beginVelocity(&d.velocity)
}

func (d *Device) BeginParticleMotion() error {
	return d.beginVelocity(&d.particleVelocity)
}

func (d *Device) beginVelocity(pass *screenPass) error {
	if d.world.active == nil || d.velocity.active != nil || d.particleVelocity.active != nil {
		return errors.New("invalid D3D12 motion pass")
	}
	if err := d.ResolveOIT(); err != nil {
		return err
	}
	if pass.targets == nil {
		pass.targets = make(map[[2]int]*screenTargets)
	}
	return d.beginAttachments(pass, []uint32{10}, [][4]float32{{}})
}

func (d *Device) EndMotion() {
	d.rigid = &d.velocity.active.images[0]
	d.finishAttachments(&d.velocity)
}

func (d *Device) EndParticleMotion() {
	d.particleMotion = &d.particleVelocity.active.images[0]
	d.finishAttachments(&d.particleVelocity)
}

// These are the optional sampler flags defined by temporal.comp.
func (d *Device) MotionFlags() uint32 {
	var flags uint32
	if d.particleMotion != nil {
		flags |= 4
	}
	if d.rigid != nil {
		flags |= 8
	}
	if d.reveal != nil {
		flags |= 16
	}
	return flags
}
