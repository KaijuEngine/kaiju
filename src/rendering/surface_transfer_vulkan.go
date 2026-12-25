//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Each immutable row has exactly one destination in the clamped atlas.
// A camera cut can change only the demanded output rows, never the donors.
type surfaceTransfer struct {
	device        *deviceTransfer
	demand        *surfaceDemand
	exterior      *charts.ExteriorGuard
	field         *firsthit.Transfer
	taps          []uint32
	width, height int
	submitted     *bool
	frame         SurfaceGIStats
}

type surfaceDemand struct {
	coverage *charts.PieceDemand
	rows     *firsthit.IntervalDemand
}

func transferQueries(parts []charts.Placement, layout charts.Layout, width, height int, variable bool) ([]firsthit.Query, []uint32, error) {
	centers, err := charts.MapCenters(parts, layout, width, height, false)
	if err != nil {
		return nil, nil, err
	}
	support := charts.SafeFootprints
	limit := firsthit.MaxQueries
	if variable {
		support = charts.InteriorFootprints
		limit = width * height
	}
	safe, err := support(parts, layout, centers, width, height)
	if err != nil {
		return nil, nil, err
	}
	count := 0
	for _, ok := range safe {
		if ok {
			count++
		}
	}
	if count == 0 || count > limit {
		return nil, nil, fmt.Errorf("surface transfer has %d safe sites, expected 1..%d", count, limit)
	}
	queries := make([]firsthit.Query, 0, count)
	taps := make([]uint32, 0, count)
	for i, ok := range safe {
		if !ok {
			continue
		}
		p := centers.Sites[i]
		// The two FP32 barycentrics can round outwards on a shared edge.
		u, v := p.Weights[1], p.Weights[2]
		queries = append(queries, firsthit.Query{Face: p.Face, U: u, V: min(v, 1-u)})
		taps = append(taps, uint32(i))
	}
	return queries, taps, nil
}

func (s *surfaceGPU) buildTransfer(g *GPUDevice, parts []charts.Placement, meshes []*skySurface, l charts.Layout, width, height int, allocate surfaceBlockAllocator) error {
	variable := s.settings.ChartCheck == SurfaceChartVariable || s.settings.ChartCheck == SurfaceChartQuadrature || s.settings.ChartCheck == SurfaceChartShared
	queries, taps, err := transferQueries(parts, l, width, height, variable)
	if err != nil {
		return err
	}
	faces, materials, err := s.scene.firstHitInputs(meshes)
	if err != nil {
		return err
	}
	solver := firsthit.NewTransfer
	if s.settings.ChartCheck == SurfaceChartShared {
		solver = firsthit.NewSharedTransfer
	} else if s.settings.ChartCheck == SurfaceChartQuadrature {
		solver = firsthit.NewQuadratureTransfer
	} else if variable {
		solver = firsthit.NewVariableTransfer
	}
	field, err := solver(faces, materials, queries, s.settings.Directions)
	if err != nil {
		return err
	}
	t := &surfaceTransfer{field: field, taps: taps, width: width, height: height}
	s.transfer = t
	s.stats.Sites = len(queries)
	s.stats.SiteCount = uint32(len(queries))
	s.stats.Donors = field.Donors()
	s.stats.CPUBytes += field.Bytes() + cap(taps)*4 + int(unsafe.Sizeof(*t))
	if s.settings.ChartCheck == SurfaceChartDevice {
		if err := s.prepareDeviceTransfer(g, allocate, faces); err != nil {
			return err
		}
	}
	if s.settings.Mode == SurfaceGILive {
		s.stats.Orders = 1
	}
	// Preserve the existing chart shader ABI. Rejected footprints remain
	// black in every slot, including the frozen marker comparison.
	pixels := make([]byte, width*height*8)
	if s.settings.ChartCheck == SurfaceChartTransferFrozen {
		owner, end := 0, len(parts[0].Indices)/3
		owners := make([]uint16, len(faces))
		for i := range owners {
			for i >= end {
				owner++
				end += len(parts[owner].Indices) / 3
			}
			owners[i] = uint16(owner)
		}
		for i, q := range queries {
			off := 8*int(taps[i]) + 2*int(owners[q.Face]%3)
			binary.LittleEndian.PutUint16(pixels[off:], 0x3400)
		}
	}
	id, peak, err := g.newChartTexture(width, height, pixels)
	if err != nil {
		return err
	}
	s.chartTexture = id
	s.stats.GPUBytes += peak
	s.stats.UploadedBytes += len(pixels)
	if s.settings.Mode == SurfaceGILookup {
		s.revision, s.stats.Updates = 1, 1
	}
	if os.Getenv("KAIJU_GI_TRANSFER_STATS") == "1" {
		fmt.Fprintf(os.Stderr, "KAIJU_TRANSFER size=%dx%d sites=%d donors=%d unsupported=%d links=%d fieldBytes=%d\n", width, height, len(taps), field.Donors(), field.Unsupported(), field.EdgeCount(), field.Bytes())
	}
	return nil
}

func (t *surfaceTransfer) pack(dst []byte, values []matrix.Vec3) error {
	if len(values) != len(t.taps) || len(dst) != 8*t.width*t.height {
		return errors.New("invalid surface transfer extent")
	}
	for i, rgb := range values {
		if t.taps[i] >= uint32(len(dst)/8) {
			return errors.New("invalid surface transfer destination")
		}
		offset := int(t.taps[i]) * 8
		for k, v := range rgb {
			h, ok := textures.PackHalf(float32(v))
			if !ok || v < 0 {
				return errors.New("invalid surface transfer radiance")
			}
			binary.LittleEndian.PutUint16(dst[offset+2*k:], h)
		}
	}
	return nil
}

func (s *surfaceGPU) updateTransfer(g *GPUDevice, src SurfaceSources, allocate surfaceBlockAllocator, stats *SurfaceGIStats, u *GlobalShaderData) error {
	if src.failure != "" {
		return errors.New(src.failure)
	}
	t := s.transfer
	if t == nil || s.scene.staleDonor() {
		return errors.New("stale surface transfer")
	}
	for _, d := range s.chart.draws {
		if d.mesh == nil || len(d.mesh.chartVertices) == 0 && len(d.mesh.chartSource) == 0 {
			return errors.New("surface transfer requires a fresh static mesh upload")
		}
	}
	s.stats.Lights = src.count
	stats.Lights = src.count
	defer func() { t.frame = *stats }()
	if s.settings.Mode == SurfaceGILookup {
		return nil
	}
	if t.device != nil {
		return s.updateDeviceTransfer(src, stats)
	}
	var values []matrix.Vec3
	var changed bool
	var err error
	if d := t.demand; d != nil {
		var mask []bool
		if src.count != 0 && u != nil && u.ScreenSize[0] >= 128 && u.ScreenSize[1] >= 128 {
			mask = d.coverage.Mask(u.View, u.Projection)
		}
		values, changed, err = d.rows.Update(src.values[:src.count], mask)
	} else {
		values, changed, err = t.field.Update(src.values[:src.count])
	}
	if err != nil {
		return err
	}
	if changed {
		s.revision++
		s.stats.Updates++
		t.submitted = new(bool)
	}
	if t.submitted == nil {
		return errors.New("missing surface transfer revision")
	}
	if *t.submitted {
		return nil
	}
	// Fence each staging slice with the frame that issues its copy. A
	// discarded command leaves the current revision pending for retry.
	size := 8 * t.width * t.height
	slot := &s.slots[g.Painter.currentFrame]
	if slot.block == nil {
		slot.block = allocate(g, size, gpu_types.BufferUsageTransferSrcBit)
		if slot.block == nil {
			return errors.New("surface transfer staging allocation failed")
		}
		clear(slot.block.mapped)
		s.stats.GPUBytes += slot.block.capacity
	}
	if err := t.pack(slot.block.mapped, values); err != nil {
		return err
	}
	slot.revision = s.revision
	stats.GPUBytes = s.stats.GPUBytes
	stats.Updates = s.stats.Updates
	stats.UploadedBytes += size
	return nil
}

// Publish on the ordinary graphics queue before the opaque draw. A single
// image survives across frames. Serialize with its previous reads and writes,
// including the initial zero upload, without waiting on the host.
func (s *surfaceGPU) recordTransfer(g *GPUDevice, cmd *CommandRecorder) {
	t := s.transfer
	if t == nil {
		return
	}
	if timer := g.timing.Load(); timer != nil && timer.active != nil {
		slot := timer.active
		if slot.receiver != nil || slot.surface.Faces != 0 {
			slot.surface.Fallback = "multiple surface passes in one timing sample"
		} else {
			slot.surface = t.frame
		}
	}
	if t.submitted == nil || *t.submitted {
		return
	}
	slot := s.slots[g.Painter.currentFrame]
	if t.device != nil {
		slot = s.slots[0]
		if a := t.device.fresh; a != nil && !a.built {
			a.record(cmd.buffer)
			cmd.trackChartUpload(&a.built)
		}
		t.device.record(cmd.buffer, s.stats.Donors, s.stats.Sites)
	}
	b := vk.ImageMemoryBarrier{
		SType: vc.StructureTypeImageMemoryBarrier, Image: vk.Image(s.chartTexture.Image.Handle),
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{AspectMask: vk.ImageAspectFlags(vc.ImageAspectColorBit), LevelCount: 1, LayerCount: 1},
		OldLayout:        vc.ImageLayoutShaderReadOnlyOptimal, NewLayout: vc.ImageLayoutTransferDstOptimal,
		SrcAccessMask: vk.AccessFlags(vc.AccessShaderReadBit | vc.AccessTransferWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessTransferWriteBit),
	}
	fragment, copyStage := vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit), vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	vk.CmdPipelineBarrier(cmd.buffer, fragment|copyStage, copyStage, 0, 0, nil, 0, nil, 1, &b)
	g.copyBufferToImageWithCommand(cmd, slot.block.buffer, s.chartTexture.Image, uint32(t.width), uint32(t.height), 1)
	b.OldLayout, b.NewLayout = b.NewLayout, b.OldLayout
	b.SrcAccessMask, b.DstAccessMask = b.DstAccessMask, vk.AccessFlags(vc.AccessShaderReadBit)
	vk.CmdPipelineBarrier(cmd.buffer, copyStage, fragment, 0, 0, nil, 0, nil, 1, &b)
	cmd.trackChartUpload(t.submitted)
}
