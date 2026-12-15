package material_workspace

import (
	"encoding/json"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestPaintUVChartClip(t *testing.T) {
	uv := []matrix.Vec2{{0, 0}, {0, .95}, {.49, .95}, {.49, 0}, {.51, 0}, {.51, .95}, {1, .95}, {1, 0}}
	atlas, warnings := ms.BuildUVAtlas(uv, []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7})
	if atlas == nil || len(warnings) != 0 {
		t.Fatal(warnings)
	}
	brush := ms.Stroke{Radius: .25, Hardness: 1, Strength: 1, Spacing: .25}
	samples := []ms.ProbeResult{{Hit: true, UV: matrix.Vec2{.48, .5}}, {Hit: true, UV: matrix.Vec2{.52, .5}}}
	strokes := projectStrokes(samples, brush, atlas)
	if len(strokes) != 2 || strokes[0].Chart == "" || strokes[0].Chart == strokes[1].Chart {
		t.Fatal("did not split adjacent charts")
	}
	mask := ms.PaintMask{Layer: "layer.highlight", Strokes: strokes[:1]}
	check := func(m ms.PaintMask, left, right byte) {
		t.Helper()
		img, err := m.Rasterize()
		if err != nil {
			t.Fatal(err)
		}
		if img.GrayAt(120, 128).Y != left || img.GrayAt(136, 128).Y != right || img.GrayAt(128, 128).Y != 0 {
			t.Fatal("stamp escaped chart")
		}
	}
	check(mask, 255, 0)
	raw, err := json.Marshal(mask)
	if err != nil {
		t.Fatal(err)
	}
	var reopened ms.PaintMask
	if err := json.Unmarshal(raw, &reopened); err != nil {
		t.Fatal(err)
	}
	reopened.Strokes[0].Radius = .5
	check(reopened, 255, 0)
	reopened.Strokes = append(reopened.Strokes, strokes[1])
	erase := reopened.Strokes[0]
	erase.Erase = true
	reopened.Strokes = append(reopened.Strokes, erase)
	check(reopened, 0, 255)
	reopened.Strokes[0].Chart = "corrupted"
	if _, err := reopened.Rasterize(); err == nil {
		t.Fatal("accepted malformed footprint")
	}
	p := studioPreview{shape: &rendering.Mesh{}, meshID: "bottle"}
	if !p.checkUV().available {
		t.Fatal("bottle should not require a project mesh")
	}
}
