/******************************************************************************/
/* sprite_detect_test.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package textures

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func fillRect(img *image.NRGBA, x, y, w, h int, c color.NRGBA) {
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			img.SetNRGBA(px, py, c)
		}
	}
}

func TestDetectSpritesAlphaAndReadingOrder(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	red := color.NRGBA{R: 255, G: 40, B: 40, A: 255}
	// Row 1 (two sprites, slightly staggered vertically)
	fillRect(img, 4, 6, 10, 12, red)
	fillRect(img, 24, 4, 14, 14, red)
	// Row 2
	fillRect(img, 6, 32, 16, 16, red)
	// 1x1 noise pixel (should be filtered by default MinWidth/MinHeight=2)
	img.SetNRGBA(60, 60, red)

	sprites := DetectSprites(img, DefaultDetectOptions())
	if len(sprites) != 3 {
		t.Fatalf("expected 3 sprites, got %d: %+v", len(sprites), sprites)
	}
	if sprites[0].X != 4 || sprites[0].Y != 6 || sprites[0].Width != 10 || sprites[0].Height != 12 {
		t.Fatalf("unexpected sprite[0]: %+v", sprites[0])
	}
	if sprites[1].X != 24 || sprites[1].Y != 4 || sprites[1].Width != 14 || sprites[1].Height != 14 {
		t.Fatalf("unexpected sprite[1]: %+v", sprites[1])
	}
	if sprites[2].X != 6 || sprites[2].Y != 32 || sprites[2].Width != 16 || sprites[2].Height != 16 {
		t.Fatalf("unexpected sprite[2]: %+v", sprites[2])
	}
}

func TestDetectSpritesBackgroundColorAndMerge(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 48, 32))
	magenta := color.NRGBA{R: 255, G: 0, B: 255, A: 255}
	fillRect(img, 0, 0, 48, 32, magenta)
	fg := color.NRGBA{R: 20, G: 180, B: 220, A: 255}
	// Two close islands 2px apart (should merge when MergeDistance >= 2)
	fillRect(img, 4, 4, 6, 6, fg)
	fillRect(img, 12, 4, 6, 6, fg)
	// Separate sprite further away
	fillRect(img, 30, 10, 10, 10, fg)

	opts := DefaultDetectOptions()
	opts.Mode = DetectBackgroundColor
	opts.AutoSampleCorner = true
	opts.MergeDistance = 2
	sprites := DetectSprites(img, opts)
	if len(sprites) != 2 {
		t.Fatalf("expected 2 merged sprites, got %d: %+v", len(sprites), sprites)
	}
	if sprites[0].X != 4 || sprites[0].Width != 14 {
		t.Fatalf("expected merged width 14 at x=4, got %+v", sprites[0])
	}
	if sprites[1].X != 30 || sprites[1].Width != 10 {
		t.Fatalf("unexpected second sprite: %+v", sprites[1])
	}
}

func TestSliceGridSkipEmpty(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	fillRect(img, 2, 2, 10, 10, color.NRGBA{R: 255, A: 255})
	fillRect(img, 18, 18, 10, 10, color.NRGBA{G: 255, A: 255})

	sprites := SliceGrid(img, 32, 32, GridSliceOptions{
		Cols:      2,
		Rows:      2,
		SkipEmpty: true,
	})
	if len(sprites) != 2 {
		t.Fatalf("expected 2 non-empty grid cells, got %d", len(sprites))
	}
	if sprites[0].X != 0 || sprites[0].Y != 0 || sprites[1].X != 16 || sprites[1].Y != 16 {
		t.Fatalf("unexpected grid rects: %+v", sprites)
	}
}

func TestNineSliceDisplayScale(t *testing.T) {
	ns := NineSlice{Left: 8, Top: 8, Right: 8, Bottom: 8}
	if ns.EffectiveDisplayScale() != 1 {
		t.Fatal("existing textures should keep their source corner size")
	}
	ns.DisplayScale = 0.44
	if ns.EffectiveDisplayScale() != 0.44 || ns.BorderImageSliceCSS() != "8 8 8 8 fill" {
		t.Fatal("display scale should leave border-image source cuts unchanged")
	}
	for _, invalid := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
		ns.DisplayScale = invalid
		if err := ns.Validate(); err == nil {
			t.Errorf("accepted invalid scale %v", invalid)
		}
	}
}

func TestTextureMetaValidationAndAnimationEval(t *testing.T) {
	meta := &TextureMeta{
		IsSprite:      true,
		PixelsPerUnit: 64,
		NineSlice:     &NineSlice{Left: 4, Top: 4, Right: 4, Bottom: 4},
		Sprites: []SpriteRect{
			{Key: "idle_0", Name: "Idle 0", X: 0, Y: 0, Width: 16, Height: 16},
			{Key: "idle_1", Name: "Idle 1", X: 16, Y: 0, Width: 16, Height: 16},
		},
		Animations: []SpriteAnimation{
			{
				Name: "idle",
				FPS:  10,
				Loop: "pingpong",
				Frames: []SpriteAnimationFrame{
					{SpriteKey: "idle_0", Hold: 1},
					{SpriteKey: "idle_1", Hold: 2},
				},
			},
		},
	}
	if err := meta.Validate(); err != nil {
		t.Fatalf("valid meta failed: %v", err)
	}
	raw, err := meta.MarshalCompact()
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	roundTrip, err := ParseTextureMeta(raw)
	if err != nil || roundTrip == nil || len(roundTrip.Sprites) != 2 || len(roundTrip.Animations) != 1 {
		t.Fatalf("round-trip failed: %v %+v", err, roundTrip)
	}
	anim := roundTrip.Animations[0]
	if anim.FrameIndexAt(0.0) != 0 || anim.FrameIndexAt(0.15) != 1 || anim.FrameIndexAt(0.25) != 1 {
		t.Fatalf("unexpected animation frame evaluation")
	}
	if got := meta.NineSlice.BorderImageSliceCSS(); got != "4 4 4 4 fill" {
		t.Fatalf("unexpected border-image-slice CSS: %q", got)
	}
}

func TestCombineSprites(t *testing.T) {
	sprites := []SpriteRect{
		{Key: "a", Name: "Head", X: 10, Y: 5, Width: 8, Height: 8},
		{Key: "b", Name: "Other", X: 40, Y: 5, Width: 10, Height: 10},
		{Key: "c", Name: "Body", X: 8, Y: 14, Width: 14, Height: 12},
	}
	combined, keepIdx, removed := CombineSprites(sprites, []int{2, 0})
	if len(combined) != 2 || keepIdx != 0 || len(removed) != 1 || removed[0] != "c" {
		t.Fatalf("unexpected combine result: len=%d keepIdx=%d removed=%v", len(combined), keepIdx, removed)
	}
	got := combined[0]
	if got.Key != "a" || got.Name != "Head" || got.X != 8 || got.Y != 5 || got.Width != 14 || got.Height != 21 {
		t.Fatalf("unexpected combined bounds: %+v", got)
	}
}
