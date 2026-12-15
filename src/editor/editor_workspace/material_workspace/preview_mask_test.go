// Copyright (c) 2015-present Brent Farris. MIT License.

package material_workspace

import (
	"bytes"
	"image"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
	"kaijuengine.com/rendering/textures"
)

func TestPreviewMaskGesturesReuseShaderAndRespectPins(t *testing.T) {
	state, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	mask := ms.PaintMask{Layer: "layer.highlight", Resolution: 512, Tiles: [2]int{9, 1}}
	painter := new(ms.MaskPainter)
	stamp := func(x, y matrix.Float) {
		t.Helper()
		mask.Strokes = append(mask.Strokes, ms.Stroke{Radius: .02, Hardness: 1, Spacing: .25, Strength: 1, Points: []matrix.Vec2{{x, y}}})
		if err := painter.SetMask(&state, mask); err != nil {
			t.Fatal(err)
		}
	}
	stamp(.5, .5)
	first := state.Doc
	pages := snapshotMasks(&first, 0, nil, nil)
	if len(pages) != 2 {
		t.Fatal("missing mask page")
	}
	active := make(map[maskBinding]string)
	for key, page := range pages {
		active[maskBinding{key, textures.TextureFilterLinear}] = page.asset
	}
	opt := materialbuild.Options{}
	before, _ := previewPlan(first, opt, 0)
	stamp(8.25, .75)
	next := state.Doc
	pages = snapshotMasks(&next, 0, active, painter.Updates())
	r, _ := previewPlan(next, opt, 0)
	if r.err != nil || before.key != r.key {
		t.Fatal("gesture invalidated the program", r.err)
	}
	if err := r.prepareMasks(t.Context(), pages, active); err != nil || len(r.writes) != 1 {
		t.Fatal("expected exactly one page update", err)
	}
	write := r.writes[0]
	if write.rect != image.Rect(96, 352, 160, 416) || len(write.pixels) != 64*64 || write.pixels[32*64+32] != 255 {
		t.Fatal("wrong page coordinates or stride", write.rect, len(write.pixels))
	}
	old, err := rendering.TexturePixelsFromAsset(nil, active[write.maskBinding])
	if err != nil {
		t.Fatal(err)
	}
	texture, err := rendering.NewMaskTexture(write.key, old.Width, old.Height, write.filter, old.Mem)
	if err != nil {
		t.Fatal(err)
	}
	if err := texture.WriteMask(nil, write.rect, write.pixels); err != nil {
		t.Fatal(err)
	}
	want, err := rendering.TexturePixelsFromAsset(nil, r.masks[write.maskBinding])
	if err != nil || !bytes.Equal(want.Mem, old.Mem) {
		t.Fatal("pending upload differs from saved PNG", err)
	}
	copyDoc := state.Doc
	pinned := snapshotMasks(&copyDoc, 1, active, painter.Updates())
	for key, page := range pinned {
		if _, shared := pages[key]; shared || page.pixels != nil {
			t.Fatal("comparison shares a live page")
		}
	}
	// A stale edit cannot be applied to an undo base.
	stamp(8.75, .25)
	latest := state.Doc
	lagged := snapshotMasks(&latest, 0, active, painter.Updates())
	var redo previewResult
	if err := redo.prepareMasks(t.Context(), lagged, active); err != nil || len(redo.writes) != 1 || redo.writes[0].rect != image.Rect(0, 0, 512, 512) {
		t.Fatal("stale base did not restore the complete page", err)
	}
}
