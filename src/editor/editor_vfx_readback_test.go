package editor

import (
	"context"
	"errors"
	"image/color"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

func TestVFXViewportReadback(t *testing.T) {
	if _, err := vfxViewportImage([]byte{1, 2, 3, 0, 0, 0, 0, 0}, 2, 1, false); !errors.Is(err, errVFXViewportUnavailable) {
		t.Fatalf("transparent pixels must trigger a fresh frame, got %v", err)
	}
	if _, err := vfxViewportImage([]byte{1, 2, 3, 255}, 2, 1, false); err == nil {
		t.Fatal("accepted truncated target")
	}
	for _, tc := range []struct {
		bgra bool
		want color.RGBA
	}{
		{false, color.RGBA{11, 22, 33, 255}},
		{true, color.RGBA{33, 22, 11, 255}},
	} {
		img, err := vfxViewportImage([]byte{0, 0, 0, 255, 11, 22, 33, 255}, 1, 2, tc.bgra)
		if err != nil || img.RGBAAt(0, 1) != tc.want {
			t.Fatalf("wrong channel order or stride for bgra=%v: %v, %v", tc.bgra, img, err)
		}
	}
	if _, err := vfxViewportImage([]byte{0, 0, 0, 255}, 1, 1, false); err != nil {
		t.Fatalf("rejected black studio before first birth: %v", err)
	}
}

func TestVFXViewportRequiresRequestedView(t *testing.T) {
	view := &rendering.RenderView{}
	frame := engine.RenderFrame{Views: []rendering.RenderViewFrame{
		{View: &rendering.RenderView{}, Enabled: true},
		{View: view, Enabled: false},
	}}
	if _, err := readVFXViewport(nil, frame, view); !errors.Is(err, errVFXViewportUnavailable) {
		t.Fatal("accepted frame without enabled VFX view", err)
	}
}

func TestVFXViewportCancelledBeforeRender(t *testing.T) {
	l := &liveAdapter{ed: &Editor{host: &engine.Host{}}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := l.capturePreviewViewport(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatal("expected cancelled readback", err)
	}
}

func TestVFXViewportSettleFrames(t *testing.T) {
	if o, err := automation.VFXSamples(nil, true); err != nil || o.Settle != 3 {
		t.Fatal("lost default settle", err)
	}
	for _, n := range []int{-1, 0, 300, 301} {
		o, err := automation.VFXSamples(automation.Args{"settle": n}, true)
		if (err == nil) != (n >= 0 && n <= 300) || err == nil && o.Settle != n {
			t.Fatalf("settle %d got %d, %v", n, o.Settle, err)
		}
	}
}
