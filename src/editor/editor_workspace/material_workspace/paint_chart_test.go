package material_workspace

import (
	"encoding/json"
	"image"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestPaintConcaveChartAndWrappedSeam(t *testing.T) {
	// The two ends of a U are joined only by the bottom strip. A fast drag
	// from one tip to the other must not interpolate across the missing quad.
	var uv []matrix.Vec2
	for _, y := range []matrix.Float{0, .2, 1} {
		for _, x := range []matrix.Float{0, .48, .52, 1} {
			uv = append(uv, matrix.Vec2{x, y})
		}
	}
	var indices []uint32
	for _, i := range []uint32{0, 1, 2, 4, 6} {
		indices = append(indices, i, i+1, i+4, i+1, i+5, i+4)
	}
	atlas, warnings := ms.BuildUVAtlas(uv, indices)
	if atlas == nil || len(warnings) > 0 {
		t.Fatal(warnings)
	}
	hit := func(u matrix.Float) ms.ProbeResult { return ms.ProbeResult{Hit: true, UV: matrix.Vec2{u, .8}} }
	br := ms.Stroke{Radius: .01, Hardness: 1, Spacing: .25, Strength: 1}
	strokes := projectStrokes([]ms.ProbeResult{hit(.46), hit(.54)}, br, atlas)
	if len(strokes) != 2 || strokes[0].Chart != strokes[1].Chart {
		t.Fatal("interpolated over UV gap")
	}
	br.WrapU = true
	strokes = projectStrokes([]ms.ProbeResult{hit(.97), hit(.03)}, br, atlas)
	if len(strokes) != 1 {
		t.Fatal("split a wrapped gesture")
	}
	img, err := (ms.PaintMask{Strokes: strokes}).Rasterize()
	if err != nil || img.GrayAt(0, 204).Y != 255 || img.GrayAt(255, 204).Y != 255 || img.GrayAt(100, 204).Y != 0 {
		t.Fatal("seam wrap", err)
	}
}

func TestPaintCrossCornerAndClipVerticalSeam(t *testing.T) {
	hits := []ms.ProbeResult{{Hit: true, UV: matrix.Vec2{.975, .975}}, {Hit: true, UV: matrix.Vec2{.025, .025}}}
	brush := ms.Stroke{Radius: .01, Hardness: 1, Spacing: .25, Strength: 1, WrapU: true, WrapV: true}
	info := (&studioPreview{shape: &rendering.Mesh{}, meshID: "bottle"}).checkUV()
	info.prepare(ms.PaintMask{Resolution: 4096})
	first := info.atlas
	info.prepare(ms.PaintMask{Resolution: 512})
	if !info.available || first == nil || first != info.atlas {
		t.Fatal("unit tile lookup should be reusable across all brush resolutions")
	}
	strokes := projectStrokes(hits, brush, info.atlas)
	if len(strokes) != 1 {
		t.Fatal("split a diagonal seam crossing")
	}
	img, err := (ms.PaintMask{Resolution: 512, Strokes: strokes}).Rasterize()
	if err != nil || img.GrayAt(0, 0).Y == 0 || img.GrayAt(511, 511).Y == 0 || img.GrayAt(256, 256).Y != 0 {
		t.Fatal("diagonal seam crossing", err)
	}
	brush.WrapV = false
	if len(projectStrokes(hits, brush, info.atlas)) != 2 {
		t.Fatal("connected the vertical seam when Wrap V was off")
	}
	brush.WrapV = true
	// Top and bottom edges now belong to distinct islands.
	uv := []matrix.Vec2{{0, 0}, {0, .5}, {1, 0}, {1, .5}, {0, .5}, {0, 1}, {1, .5}, {1, 1}}
	atlas, warnings := ms.BuildUVAtlas(uv, []uint32{0, 1, 2, 1, 2, 3, 4, 5, 6, 5, 6, 7})
	brush.Radius = .06
	strokes = projectStrokes(hits, brush, atlas)
	if atlas == nil || len(strokes) != 2 {
		t.Fatal("connected different UV charts", warnings)
	}
	img, err = (ms.PaintMask{Strokes: strokes[:1]}).Rasterize()
	if err != nil || img.GrayAt(0, 0).Y != 0 || img.GrayAt(0, 255).Y == 0 {
		t.Fatal("wrapped paint leaked onto the other island", err)
	}
}

func TestPaintLongGestureCoalescing(t *testing.T) {
	x := explorationState{pressure: make([]matrix.Float, 0, 1024)}
	for i := range 1850 {
		x.addPoint(image.Pt(i, 0), matrix.Float(i)/1850)
	}
	if len(x.drag) > 1024 || x.drag[0].X != 0 || x.drag[len(x.drag)-1].X != 1849 || len(x.drag) != len(x.pressure) {
		t.Fatal("invalid stroke length")
	}
	for i, p := range x.drag {
		if matrix.Float(p.X)/1850 != x.pressure[i] || i > 0 && p.X-x.drag[i-1].X > 4 {
			t.Fatal("lost point or pressure", i)
		}
	}
}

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

func TestPaintFitAndSplitPressure(t *testing.T) {
	info := paintUVCheck{indices: []uint32{0, 1, 2, 1, 2, 3}, uv: []matrix.Vec2{{-1, 0}, {-1, 1}, {2, 0}, {2, 1}, {4, 9}}}
	mask, err := info.fit(ms.PaintMask{Resolution: 4096})
	if err != nil || mask.Resolution != 1024 || mask.Origin != [2]int{-1, 0} || mask.Tiles != [2]int{3, 1} {
		t.Fatal(mask, err)
	}
	mask.Resolution = 128
	atlas, warnings := ms.BuildMaskUVAtlas(info.uv, info.indices, mask)
	if atlas == nil || len(warnings) > 0 {
		t.Fatal(warnings)
	}
	brush := ms.Stroke{Radius: .08, Hardness: 1, Strength: 1, Spacing: .2}
	hits := []ms.ProbeResult{{Hit: true, UV: matrix.Vec2{-.25, .5}}, {}, {Hit: true, UV: matrix.Vec2{1.5, .5}}}
	v := pressureStrokes(hits, brush, atlas, []matrix.Float{.25, 0, .8})
	if len(v) != 2 || len(v[0].Pressure) != 1 || v[0].Pressure[0] != .25 || v[1].Pressure[0] != .8 {
		t.Fatal("pressure crossed stroke gap", v)
	}
	mask.Strokes = v
	img, err := mask.Rasterize()
	if err != nil || img.GrayAt(96, 64).Y != 64 || img.GrayAt(320, 64).Y != 204 || img.GrayAt(192, 64).Y != 0 {
		t.Fatal("wrong tile, pressure or gap", err)
	}
}
