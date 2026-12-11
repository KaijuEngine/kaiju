/******************************************************************************/
/* resize_vulkan_test.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"testing"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestColorBlitRegionUsesSeparateExtents(t *testing.T) {
	src := TextureId{Width: 640, Height: 480}
	region, ok := colorBlitRegion(&src, 1280, 720)
	if !ok || region.SrcOffsets[1] != (vk.Offset3D{X: 640, Y: 480, Z: 1}) ||
		region.DstOffsets[1] != (vk.Offset3D{X: 1280, Y: 720, Z: 1}) {
		t.Fatalf("unexpected blit region %+v", region)
	}
	if _, ok := colorBlitRegion(&src, 0, 720); ok {
		t.Fatal("accepted minimized destination")
	}
	src.Height = 0
	if _, ok := colorBlitRegion(&src, 1280, 720); ok {
		t.Fatal("accepted empty source")
	}
}

func TestImageBarrierSource(t *testing.T) {
	for _, tc := range []struct {
		layout gpu_types.ImageLayout
		access gpu_types.AccessFlags
		stage  gpu_types.PipelineStageFlags
	}{
		{gpu_types.ImageLayoutUndefined, 0, gpu_types.PipelineStageTopOfPipeBit},
		{gpu_types.ImageLayoutPresentSrc, 0, gpu_types.PipelineStageColorAttachmentOutputBit},
		{gpu_types.ImageLayoutTransferDstOptimal, gpu_types.AccessTransferWriteBit, gpu_types.PipelineStageTransferBit},
	} {
		img := TextureId{Layout: tc.layout, Access: gpu_types.AccessTransferWriteBit}
		access, stage := imageBarrierSource(&img, gpu_types.ImageLayoutColorAttachmentOptimal)
		if access != tc.access || stage != tc.stage {
			t.Errorf("layout %v got access %v stage %v, want %v and %v", tc.layout, access, stage, tc.access, tc.stage)
		}
	}
	img := TextureId{Layout: gpu_types.ImageLayoutUndefined, Access: gpu_types.AccessTransferWriteBit}
	if access, stage := imageBarrierSource(&img, gpu_types.ImageLayoutTransferDstOptimal); access != 0 || stage != gpu_types.PipelineStageTransferBit {
		t.Fatal("first blit must synchronize with the transfer-stage acquire wait")
	}
}

func TestFailedReadbackClearsQueuedCommands(t *testing.T) {
	device := &GPUDevice{}
	device.Painter.forceQueueCommand(CommandRecorder{}, false)
	submitter := device.queuedCommandSubmitter()
	if submitter.SubmitAndWaitForReadback() {
		t.Fatal("readback without a fence succeeded")
	}
	if submitter.QueuedCommandCount() != 0 {
		t.Fatal("failed readback left stale commands queued")
	}
}
