package rendering

import (
	"bytes"
	"testing"

	"kaijuengine.com/matrix"
)

func TestAndroidRenderScreenshot(t *testing.T) {
	s := GPUSwapChain{Extent: matrix.Vec2i{4, 2}, renderPercent: 50}
	source := []byte{20, 0, 0, 255, 180, 0, 0, 255}
	frame, err := s.scaleScreenshot(source, s.renderExtent())
	if err != nil || len(frame) != 4*2*4 || frame[4] <= 20 || frame[4] >= frame[8] || frame[8] >= 180 {
		t.Fatalf("unexpected filtered screenshot %v %v", frame, err)
	}
	s.presentNearest = true
	frame, err = s.scaleScreenshot(source, s.renderExtent())
	row := []byte{20, 0, 0, 255, 20, 0, 0, 255, 180, 0, 0, 255, 180, 0, 0, 255}
	if err != nil || !bytes.Equal(frame, bytes.Repeat(row, 2)) {
		t.Fatalf("unexpected nearest screenshot %v %v", frame, err)
	}
}

func TestAndroidRenderScale(t *testing.T) {
	for _, test := range []struct {
		percent       int
		surface, want matrix.Vec2i
	}{
		{0, matrix.Vec2i{1344, 1892}, matrix.Vec2i{1344, 1892}},
		{50, matrix.Vec2i{1344, 1892}, matrix.Vec2i{672, 946}},
		{25, matrix.Vec2i{1892, 1344}, matrix.Vec2i{473, 336}},
		{75, matrix.Vec2i{999, 601}, matrix.Vec2i{749, 451}},
		{100, matrix.Vec2i{555, 777}, matrix.Vec2i{555, 777}},
	} {
		s := GPUSwapChain{Extent: test.surface, renderPercent: test.percent}
		s.CopyAndReset()
		if size := s.renderExtent(); size != test.want || s.Extent != test.surface {
			t.Fatalf("surface=%v scale=%d%% internal=%v want %v", s.Extent, test.percent, size, test.want)
		}
		blit, ok := colorBlitRegion(&TextureId{Width: int(test.want[0]), Height: int(test.want[1])}, s.Extent.Width(), s.Extent.Height())
		if !ok || blit.SrcOffsets[1].X != test.want[0] || blit.SrcOffsets[1].Y != test.want[1] || blit.DstOffsets[1].X != test.surface[0] || blit.DstOffsets[1].Y != test.surface[1] {
			t.Fatalf("invalid final blit: %+v", blit)
		}
	}
}
