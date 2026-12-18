/******************************************************************************/
/* texture_preview_test.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package texture_preview

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

func approxEqual(a, b, tol float32) bool {
	return float32(math.Abs(float64(a-b))) <= tol
}

func TestViewStateAspectRatioFit(t *testing.T) {
	cases := []struct {
		name               string
		vpW, vpH, pad      float32
		texW, texH         float32
		wantZoom           float32
		wantW, wantH       float32
		wantX, wantY       float32
		wantZoomPercentage int
	}{
		{
			name:               "landscape texture in landscape viewport",
			vpW:                1000, vpH: 600, pad: 50,
			texW:               1800, texH: 900,
			wantZoom:           0.5,
			wantW:              900, wantH: 450,
			wantX:              50, wantY: 75,
			wantZoomPercentage: 50,
		},
		{
			name:               "portrait texture constrained by height",
			vpW:                1000, vpH: 600, pad: 50,
			texW:               400, texH: 1000,
			wantZoom:           0.5,
			wantW:              200, wantH: 500,
			wantX:              400, wantY: 50,
			wantZoomPercentage: 50,
		},
		{
			name:               "square texture scaled up to fit",
			vpW:                864, vpH: 664, pad: 32,
			texW:               100, texH: 100,
			wantZoom:           6.0,
			wantW:              600, wantH: 600,
			wantX:              132, wantY: 32,
			wantZoomPercentage: 600,
		},
		{
			name:               "tiny viewport falls back without negative available size",
			vpW:                40, vpH: 20, pad: 32,
			texW:               80, texH: 40,
			wantZoom:           0.5,
			wantW:              40, wantH: 20,
			wantX:              0, wantY: 0,
			wantZoomPercentage: 50,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var v viewState
			v.SetViewport(tc.vpW, tc.vpH, tc.pad)
			v.SetTextureSize(tc.texW, tc.texH)
			x, y, w, h := v.ImageRect()
			if !approxEqual(v.zoom, tc.wantZoom, 1e-4) {
				t.Fatalf("zoom = %v, want %v", v.zoom, tc.wantZoom)
			}
			if !approxEqual(w, tc.wantW, 1e-3) || !approxEqual(h, tc.wantH, 1e-3) {
				t.Fatalf("size = (%v, %v), want (%v, %v)", w, h, tc.wantW, tc.wantH)
			}
			if !approxEqual(w/h, tc.texW/tc.texH, 1e-4) {
				t.Fatalf("aspect ratio = %v, want %v", w/h, tc.texW/tc.texH)
			}
			if !approxEqual(x, tc.wantX, 1e-3) || !approxEqual(y, tc.wantY, 1e-3) {
				t.Fatalf("origin = (%v, %v), want (%v, %v)", x, y, tc.wantX, tc.wantY)
			}
			if got := v.ZoomPercent(); got != tc.wantZoomPercentage {
				t.Fatalf("ZoomPercent = %d, want %d", got, tc.wantZoomPercentage)
			}
		})
	}
}

func TestViewStateCursorCenteredWheelZoom(t *testing.T) {
	var v viewState
	v.SetViewport(800, 600, 0)
	v.SetTextureSize(400, 300)

	// Start at 200% fit zoom (800x600).
	if !approxEqual(v.zoom, 2.0, 1e-4) {
		t.Fatalf("initial fit zoom = %v, want 2.0", v.zoom)
	}

	// Zoom in 1 wheel notch anchored at an off-center point.
	anchor := matrix.NewVec2(560, 210)
	x0, y0, _, _ := v.ImageRect()
	u0 := (anchor.X() - x0) / v.zoom
	vv0 := (anchor.Y() - y0) / v.zoom

	if !v.ZoomWheel(1, anchor) {
		t.Fatal("expected ZoomWheel(1) to change zoom")
	}
	wantZoom := float32(2.0) * WheelZoomFactor
	if !approxEqual(v.zoom, wantZoom, 1e-4) {
		t.Fatalf("zoom after +1 notch = %v, want %v", v.zoom, wantZoom)
	}
	x1, y1, _, _ := v.ImageRect()
	u1 := (anchor.X() - x1) / v.zoom
	vv1 := (anchor.Y() - y1) / v.zoom
	if !approxEqual(u1, u0, 1e-3) || !approxEqual(vv1, vv0, 1e-3) {
		t.Fatalf("texel under cursor shifted from (%v, %v) to (%v, %v)", u0, vv0, u1, vv1)
	}

	// Wheel down 1 notch returns to fit zoom and recenters.
	if !v.ZoomWheel(-1, anchor) {
		t.Fatal("expected ZoomWheel(-1) to change zoom")
	}
	if !approxEqual(v.zoom, 2.0, 1e-3) {
		t.Fatalf("zoom after -1 notch = %v, want 2.0", v.zoom)
	}
	if !approxEqual(v.pan.X(), 0, 1e-3) || !approxEqual(v.pan.Y(), 0, 1e-3) {
		t.Fatalf("expected pan reset near fit zoom, got %v", v.pan)
	}

	// Scrolling further out clamps at fit zoom.
	if v.ZoomWheel(-2, anchor) {
		t.Fatal("expected ZoomWheel below fit zoom to be clamped with no change")
	}
	if !approxEqual(v.zoom, v.fitZoom, 1e-5) {
		t.Fatalf("zoom = %v, want fitZoom %v", v.zoom, v.fitZoom)
	}

	// Large scroll burst clamps to 4 wheel steps per event.
	if !v.ZoomWheel(10, matrix.NewVec2(400, 300)) {
		t.Fatal("expected ZoomWheel(10) to change zoom")
	}
	wantBurst := v.fitZoom * float32(math.Pow(float64(WheelZoomFactor), 4))
	if !approxEqual(v.zoom, wantBurst, 1e-3) {
		t.Fatalf("burst zoom = %v, want %v", v.zoom, wantBurst)
	}

	// Zooming all the way in reaches at least 1600% (16.0x).
	for range 64 {
		v.ZoomWheel(4, matrix.NewVec2(400, 300))
	}
	if v.ZoomPercent() < 1600 {
		t.Fatalf("max zoom = %d%%, want >= 1600%%", v.ZoomPercent())
	}
	if !approxEqual(v.zoom, 16.0, 1e-4) {
		t.Fatalf("max zoom = %v, want 16.0", v.zoom)
	}
	if v.ZoomWheel(1, matrix.NewVec2(400, 300)) {
		t.Fatal("expected ZoomWheel above max zoom to be a no-op")
	}
}

func TestViewStateMaxZoomSupportsSmallTextureFit(t *testing.T) {
	var v viewState
	v.SetViewport(1000, 1000, 0)
	v.SetTextureSize(10, 10)
	if !approxEqual(v.fitZoom, 100.0, 1e-4) {
		t.Fatalf("fitZoom = %v, want 100.0", v.fitZoom)
	}
	if !approxEqual(v.zoom, 100.0, 1e-4) {
		t.Fatalf("zoom = %v, want 100.0", v.zoom)
	}
	if v.ZoomPercent() < 1600 {
		t.Fatalf("ZoomPercent = %d, want >= 1600", v.ZoomPercent())
	}
}

func TestViewStatePanBoundsAndReset(t *testing.T) {
	var v viewState
	v.SetViewport(800, 600, 0)
	v.SetTextureSize(1000, 500)

	// Fit zoom is 0.8 -> displayed size is 800x400; neither axis overflows viewport.
	if v.PanBy(matrix.NewVec2(200, 200)) {
		t.Fatal("expected panning to be blocked when image fits viewport")
	}
	if v.pan != matrix.Vec2Zero() {
		t.Fatalf("pan = %v, want zero", v.pan)
	}

	// Zoom to 1.0 -> displayed size is 1000x500; X overflows by 200 (±100), Y still fits.
	v.ZoomAt(1.0, matrix.NewVec2(400, 300))
	if !v.PanBy(matrix.NewVec2(500, 500)) {
		t.Fatal("expected horizontal pan when width exceeds viewport")
	}
	if !approxEqual(v.pan.X(), 100, 1e-4) || !approxEqual(v.pan.Y(), 0, 1e-4) {
		t.Fatalf("pan = %v, want (100, 0)", v.pan)
	}
	if !v.PanBy(matrix.NewVec2(-999, -999)) {
		t.Fatal("expected pan to clamp to opposite horizontal edge")
	}
	if !approxEqual(v.pan.X(), -100, 1e-4) || !approxEqual(v.pan.Y(), 0, 1e-4) {
		t.Fatalf("pan = %v, want (-100, 0)", v.pan)
	}

	// Zoom to 2.0 -> displayed size is 2000x1000; X limit ±600, Y limit ±200.
	v.ZoomAt(2.0, matrix.NewVec2(400, 300))
	v.PanBy(matrix.NewVec2(2000, 2000))
	if !approxEqual(v.pan.X(), 600, 1e-4) || !approxEqual(v.pan.Y(), 200, 1e-4) {
		t.Fatalf("pan = %v, want (600, 200)", v.pan)
	}

	// Fit resets zoom and pan back to centered fitted dimensions.
	v.Fit()
	if !approxEqual(v.zoom, 0.8, 1e-4) {
		t.Fatalf("zoom after Fit = %v, want 0.8", v.zoom)
	}
	if v.pan != matrix.Vec2Zero() {
		t.Fatalf("pan after Fit = %v, want zero", v.pan)
	}
	if !v.atFit {
		t.Fatal("expected atFit to be true after Fit")
	}
}

func TestViewStateResizeRecalculatesFitAndClampsManualView(t *testing.T) {
	var v viewState
	v.SetViewport(1000, 600, 0)
	v.SetTextureSize(1000, 500)

	// While fitted, resizing automatically refits.
	if !v.SetViewport(500, 500, 0) {
		t.Fatal("expected SetViewport to report change")
	}
	if !approxEqual(v.fitZoom, 0.5, 1e-4) || !approxEqual(v.zoom, 0.5, 1e-4) {
		t.Fatalf("after resize fitZoom=%v zoom=%v, want 0.5", v.fitZoom, v.zoom)
	}

	// When manually zoomed and panned, resizing keeps manual zoom if valid and clamps pan.
	v.ZoomAt(2.0, matrix.NewVec2(250, 250)) // 2000x1000 in 500x500 -> maxPan (750, 250)
	v.PanBy(matrix.NewVec2(750, 250))
	v.SetViewport(1200, 800, 0) // 2000x1000 in 1200x800 -> maxPan (400, 100)
	if !approxEqual(v.zoom, 2.0, 1e-4) {
		t.Fatalf("expected manual zoom 2.0 preserved across resize, got %v", v.zoom)
	}
	if !approxEqual(v.pan.X(), 400, 1e-4) || !approxEqual(v.pan.Y(), 100, 1e-4) {
		t.Fatalf("expected pan clamped to (400, 100), got %v", v.pan)
	}

	// Growing viewport past the manual zoom raises zoom up to the new fit zoom.
	v.SetViewport(3000, 2000, 0) // fitZoom = 3.0
	if !approxEqual(v.zoom, 3.0, 1e-4) || v.pan != matrix.Vec2Zero() {
		t.Fatalf("expected zoom=3.0 pan=0 after growing viewport, got zoom=%v pan=%v", v.zoom, v.pan)
	}
	if !v.atFit {
		t.Fatal("expected atFit true when resize brings zoom to fitZoom")
	}
}

func TestFilterFromName(t *testing.T) {
	if got := FilterFromName("Nearest"); got != textures.TextureFilterNearest {
		t.Fatalf("Nearest -> %v", got)
	}
	if got := FilterFromName("nearest"); got != textures.TextureFilterNearest {
		t.Fatalf("nearest -> %v", got)
	}
	if got := FilterFromName("Linear"); got != textures.TextureFilterLinear {
		t.Fatalf("Linear -> %v", got)
	}
	if got := FilterFromName(""); got != textures.TextureFilterLinear {
		t.Fatalf("empty -> %v", got)
	}
}
