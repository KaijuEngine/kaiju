package authoring

import (
	"errors"
	"image/color"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

func TestPreviewViewReadback(t *testing.T) {
	if _, err := previewViewportImage([]byte{1, 2, 3, 0, 0, 0, 0, 0}, 2, 1, false); !errors.Is(err, errPreviewViewUnavailable) {
		t.Fatalf("transparent pixels must trigger a fresh frame, got %v", err)
	}
	if _, err := previewViewportImage([]byte{1, 2, 3, 255}, 2, 1, false); err == nil {
		t.Fatal("accepted truncated target")
	}
	for _, tc := range []struct {
		bgra bool
		want color.RGBA
	}{
		{false, color.RGBA{11, 22, 33, 255}},
		{true, color.RGBA{33, 22, 11, 255}},
	} {
		img, err := previewViewportImage([]byte{0, 0, 0, 255, 11, 22, 33, 255}, 1, 2, tc.bgra)
		if err != nil || img.RGBAAt(0, 1) != tc.want {
			t.Fatalf("wrong channel order or stride for bgra=%v: %v, %v", tc.bgra, img, err)
		}
	}
	if _, err := previewViewportImage([]byte{0, 0, 0, 255}, 1, 1, false); err != nil {
		t.Fatalf("rejected black studio before first birth: %v", err)
	}
}

func TestPreviewViewRequiresRequestedView(t *testing.T) {
	view := &rendering.RenderView{}
	frame := engine.RenderFrame{Views: []rendering.RenderViewFrame{
		{View: &rendering.RenderView{}, Enabled: true},
		{View: view, Enabled: false},
	}}
	if _, err := readPreviewView(nil, frame, view); !errors.Is(err, errPreviewViewUnavailable) {
		t.Fatal("accepted frame without enabled preview view", err)
	}
}
