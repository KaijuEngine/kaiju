// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	_ "embed"
	"errors"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

//go:generate glslc --target-env=vulkan1.1 -O -o transfer_device.spv transfer_device.comp
//go:generate spirv-val --target-env vulkan1.1 transfer_device.spv

// DeviceTransferShader uses one storage buffer at set 0 binding 0. Dispatch
// 64 lanes per group over donors, then over rows with a compute write/read
// barrier in between. Both passes overwrite their complete active output.
//
//go:embed transfer_device.spv
var DeviceTransferShader []byte

// Reserve independent budgets for reflected and emitted radiance. The sum
// leaves 32 units of headroom at the half limit for FP32 rounding, including
// the ordered 32-term average. No per-frame readback is required.
const deviceRadianceLimit = 32736

type deviceLimits struct {
	pixels, rows, donors int
}

func transferLimits(piece bool) deviceLimits {
	if piece {
		return deviceLimits{1 << 20, pieceRows, pieceDonors}
	}
	return deviceLimits{131072, MaxQueries, transferDonors}
}

func (l deviceLimits) extent(width, height int) bool {
	return matrix.FloatBits == 32 && width > 0 && height > 0 && width <= l.pixels/height
}

// NewDeviceTransfer packs an immutable uniform 32-link field. Each tap owns
// a unique output texel. The leading RGBA16F image starts black and unused
// texels stay black. All addresses, including the header, count uint32 words.
func NewDeviceTransfer(t *Transfer, faces []incident.Triangle, taps []uint32, width, height int) ([]uint32, error) {
	var data []uint32
	err := PackDeviceTransfer(t, faces, taps, width, height, func(words int) []uint32 {
		data = make([]uint32, words)
		return data
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

// PackDeviceTransfer writes the NewDeviceTransfer layout directly to the
// caller's allocation. After validation, allocate must return exactly the
// requested number of writable, non-aliasing words, or nil on failure.
// The storage may be uninitialized. It is never read or retained.
func PackDeviceTransfer(t *Transfer, faces []incident.Triangle, taps []uint32, width, height int, allocate func(words int) []uint32) error {
	limits := transferLimits(t != nil && t.piece)
	if allocate == nil || !limits.extent(width, height) || t == nil || t.tree == nil || t.samples != 32 ||
		t.weights != nil || t.offsets != nil || t.edges != nil || t.quad != nil || t.shared != nil ||
		len(t.donors) > limits.donors || len(taps) == 0 || len(taps) > limits.rows ||
		len(taps) > width*height || len(t.values) != len(taps) || len(t.links) != 32*len(taps) ||
		len(faces) > 65536 || len(t.vertices) != 3*len(faces) {
		return errors.New("firsthit: unsupported device transfer")
	}
	for i, f := range faces {
		for j, p := range f.P {
			if p != t.vertices[3*i+j] {
				return errors.New("firsthit: device transfer geometry changed")
			}
		}
	}
	for _, d := range t.donors {
		if !d.deviceRange() {
			return errors.New("firsthit: device donor outside supported range")
		}
	}
	for _, id := range t.links {
		if int(id) > len(t.donors) {
			return errors.New("firsthit: invalid device donor index")
		}
	}
	samples, pairs, err := allocateDeviceTransfer(faces, taps, width, height, len(t.donors), 32, len(t.links)/2, 0, allocate)
	if err != nil {
		return err
	}
	for i, d := range t.donors {
		d.packDevice(samples[15*i:])
	}
	for i := range pairs {
		pairs[i] = uint32(t.links[2*i]) | uint32(t.links[2*i+1])<<16
	}
	return nil
}

func (d transferDonor) deviceRange() bool {
	n := d.normal.LengthSquared()
	// Allow for lift and barycentric rounding at the geometry bounds.
	return materialRange(d.point.Abs(), 1e6+4) && materialRange(d.origin.Abs(), 1e6+4) &&
		n >= .999 && n <= 1.001 && materialRange(d.diffuse, 1) && materialRange(d.emission, deviceRadianceLimit)
}

func (d transferDonor) packDevice(dst []uint32) {
	put3(dst, d.point)
	put3(dst[3:], d.normal)
	put3(dst[6:], d.origin)
	put3(dst[9:], d.diffuse)
	put3(dst[12:], d.emission)
}

// The two shaders share the complete layout except for the link section.
// Return restricted slices so a producer cannot append into the tap table.
func allocateDeviceTransfer(faces []incident.Triangle, taps []uint32, width, height, count, stride, linkWords, payloadWords int, allocate func(int) []uint32) ([]uint32, []uint32, error) {
	used := make([]bool, width*height)
	for _, tap := range taps {
		if tap >= uint32(len(used)) || used[tap] {
			return nil, nil, errors.New("firsthit: invalid or aliased device tap")
		}
		used[tap] = true
	}
	g, err := Build(faces)
	if err != nil {
		return nil, nil, err
	}
	header := 2 * width * height
	nodes := header + 12
	triangles := nodes + len(g.Nodes)
	donors := triangles + len(g.Faces)
	links := donors + 15*count
	indices := links + linkWords
	scratch := indices + len(taps)
	words := scratch + 4*(count+1)
	data := allocate(words)
	if len(data) != words {
		return nil, nil, errors.New("firsthit: device transfer allocation failed")
	}
	clear(data[:header])
	h := data[header:nodes]
	h[0], h[1], h[2], h[3] = uint32(count), uint32(len(taps)), uint32(len(g.Nodes)/8), uint32(len(faces))
	h[4], h[5], h[6] = uint32(nodes), uint32(triangles), uint32(donors)
	h[7], h[8], h[9], h[10], h[11] = uint32(links), uint32(indices), uint32(scratch), uint32(stride), uint32(payloadWords)
	copy(data[nodes:], g.Nodes)
	copy(data[triangles:], g.Faces)
	copy(data[indices:], taps)
	clear(data[scratch:])
	return data[donors:links:links], data[links:indices:indices], nil
}

// DeviceTransferPush accepts a removed lamp or a single point source. Use
// the extent passed to NewDeviceTransfer. Set word zero to 1 for gather.
func DeviceTransferPush(lights []incident.Source, width, height int) ([16]uint32, error) {
	return transferLimits(false).push(lights, width, height)
}

// DevicePieceTransferPush uses the same shader and push constants as
// DeviceTransferPush with the larger atlas allowed by NewPieceTransfer.
func DevicePieceTransferPush(lights []incident.Source, width, height int) ([16]uint32, error) {
	return transferLimits(true).push(lights, width, height)
}

func (limits deviceLimits) push(lights []incident.Source, width, height int) ([16]uint32, error) {
	var p [16]uint32
	if !limits.extent(width, height) || len(lights) > 1 || len(lights) == 1 && lights[0].Kind != incident.PointSource {
		return p, errors.New("firsthit: unsupported device lighting")
	}
	if len(lights) == 1 {
		var hdr [headerWords]uint32
		if _, err := updateHeader(hdr[:], limits.donors, 0, lights, 1, 1, 0); err != nil {
			return p, err
		}
		l := lights[0]
		// Nonnegative attenuation and unit-bounded cosine, albedo and
		// cluster fade bound every contribution even at zero distance.
		peak := max(l.Radiance[0], l.Radiance[1], l.Radiance[2])
		if float64(peak)/max(.0001, float64(l.Constant))/math.Pi > deviceRadianceLimit {
			return p, errors.New("firsthit: device light exceeds radiance budget")
		}
		put3(p[4:], l.Position)
		p[7] = math.Float32bits(float32(l.ClusterRange))
		put3(p[8:], l.Radiance)
		put3(p[11:], matrix.Vec3{l.Constant, l.Linear, l.Quadratic})
	}
	p[1], p[2] = uint32(2*width*height), uint32(len(lights))
	return p, nil
}
