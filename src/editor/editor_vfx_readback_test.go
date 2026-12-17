package editor

import (
	"context"
	"errors"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine"
)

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
