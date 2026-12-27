package terrainvt

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// The fake uses reference rasterization to compare preparation, tile reuse,
// fallbacks, budget accounting and publication independently of the device.
type mockBatchRenderer struct {
	sizes     []int
	fail      bool
	shared    *Triangle
	atlas     *image.NRGBA
	published []image.Rectangle
}

func (m *mockBatchRenderer) RenderRVTPages(jobs []RenderPage) error {
	m.sizes = append(m.sizes, len(jobs))
	for _, job := range jobs {
		layers := 1
		if job.Surface != nil {
			layers++
		}
		if job.Extended != nil {
			layers++
		}
		if m.atlas == nil {
			m.atlas = image.NewNRGBA(image.Rect(0, 0, job.LayerHeight, job.LayerHeight*layers))
		}
		rect := job.Tile.Rect.Add(job.AtlasOffset)
		if m.fail {
			draw.Draw(m.atlas, rect, image.White, image.Point{}, draw.Src)
			return errors.New("simulated GPU error")
		}
		if m.shared == nil {
			m.shared = job.Triangles[0]
		}
		var dst [3]*image.NRGBA
		for i := range layers {
			dst[i] = image.NewNRGBA(job.Tile.Rect)
		}
		rasterSamples(len(job.Triangles), func(i int) *Triangle { return job.Triangles[i] }, job.Lo, job.Hi, dst[0], dst[1], dst[2], nil)
		for i := range layers {
			if !rect.In(m.atlas.Rect) {
				panic("out of range direct slot")
			}
			draw.Draw(m.atlas, rect, dst[i], image.Point{}, draw.Src)
			m.published = append(m.published, rect)
			rect = rect.Add(image.Pt(0, job.LayerHeight))
		}
	}
	return nil
}

// Simulate the post-dispatch CPU patch list. A full stale atlas upload or
// a merged region spanning direct slots would overwrite GPU-only texels.
func (m *mockBatchRenderer) publish(t *testing.T, c *Cache) []byte {
	t.Helper()
	if m.atlas == nil {
		m.atlas = image.NewNRGBA(c.Atlas.Rect)
	}
	for _, region := range c.AtlasChanges {
		for _, direct := range m.published {
			if region.Overlaps(direct) {
				t.Fatal("CPU patch overlaps GPU slot", region, direct)
			}
		}
		draw.Draw(m.atlas, region, c.Atlas, region.Min, draw.Src)
	}
	total := 0
	for i, region := range m.published {
		for _, other := range m.published[:i] {
			if region.Overlaps(other) {
				t.Fatal("duplicate direct destination", region, other)
			}
		}
		total += region.Dx() * region.Dy() * 4
	}
	if c.Stats().DirectBytes != total {
		t.Fatal("wrong direct byte count", c.Stats())
	}
	m.published = nil
	return m.atlas.Pix
}

func TestRVTBatchRenderer(t *testing.T) {
	for _, layout := range []string{vt.LayoutColorHeight, vt.LayoutSurface, vt.LayoutExtended} {
		cfg := vt.DefaultAsset()
		cfg.VirtualSide, cfg.PhysicalSide, cfg.TileSize, cfg.Border, cfg.Layout = 8, 4, 8, 2, layout
		src := cachePlane(0, 0, 8)
		makeCache := func() *Cache {
			c, err := NewRVT(matrix.Vec3{}, matrix.Vec3{8, 2, 8}, src, cfg)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		c, reference := makeCache(), makeCache()
		mock := &mockBatchRenderer{}
		c.SetBatchRenderer(mock)
		verify := func(budget int) {
			t.Helper()
			if a, b := c.Update(matrix.Vec3{}, budget), reference.Update(matrix.Vec3{}, budget); a != b ||
				!bytes.Equal(c.Table.Pix, reference.Table.Pix) || !bytes.Equal(mock.publish(t, c), reference.Atlas.Pix) ||
				!slices.Equal(c.TableChanges, reference.TableChanges) {
				t.Fatalf("%s published incorrect output, %+v", layout, c.Stats())
			}
		}
		verify(0)
		if len(mock.sizes) != 0 {
			t.Fatal("zero budget scheduled GPU work")
		}
		verify(8)
		if len(c.AtlasChanges) != 0 || c.Stats().DirectResident != 8 || !bytes.Equal(c.Atlas.Pix, make([]byte, len(c.Atlas.Pix))) {
			t.Fatal("GPU pages wrote the CPU atlas")
		}
		if !slices.Equal(mock.sizes, []int{8}) || c.Stats().GPULoaded != 8 || c.Stats().GPUBatches != 1 || c.Stats().CPUPages != 0 {
			t.Fatal(c.Stats(), mock.sizes)
		}
		if mock.shared != &c.sources[0].triangles[0] {
			t.Fatal("batch copied source triangles")
		}
		mock.fail = true
		verify(4)
		if c.Stats().DirectResident != 8 || c.Stats().DirectPages != 0 {
			t.Fatal("failed batch counted as direct")
		}
		if s := c.Stats(); s.GPUFallbacks != 4 || s.CPUPages != 4 || s.GPUPages != 0 || s.GPUError == "" {
			t.Fatal(s)
		}
		mock.fail = false
		verify(16)
		if s := c.Stats(); s.GPULoaded != 12 || s.GPUError != "" || s.GPUPages != 4 {
			t.Fatal(s)
		}
		verify(16)
		if s := c.Stats(); s.GPUBatches != 0 || s.GPUPages != 0 || s.GPULoaded != 12 {
			t.Fatal(s)
		}
		// Immediate receiver demand evicts one previously rendered tile.
		c.RequestPage(0, 7, 7)
		reference.RequestPage(0, 7, 7)
		verify(8)
		if c.Stats().Evicted != 1 || c.Stats().GPUPages != 1 {
			t.Fatal("receiver miss", c.Stats())
		}
	}
}
func TestRVTBatchFallbacks(t *testing.T) {
	src := cachePlane(0, 0, 8)
	c := rvtFixture(t, src, 3)
	mock := &mockBatchRenderer{}
	c.SetBatchRenderer(mock)
	data, err := c.Bake(1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetBake(data, nil); err != nil {
		t.Fatal(err)
	}
	c.Update(matrix.Vec3{}, 5)
	mock.publish(t, c)
	if c.Stats().DirectResident != 4 || len(c.AtlasChanges) != 2 {
		t.Fatal("bake should only upload the two layers of one tile")
	}
	if s := c.Stats(); s.BakedPages != 1 || s.GPUPages != 4 || s.CPUPages != 0 || !slices.Equal(mock.sizes, []int{4}) {
		t.Fatal(s, mock.sizes)
	}
	for i := range src {
		src[i].Writer = func(s Sample) Sample { return s }
		src[i].GPUWriter = &GPUWriter{Unsupported: "unsupported sample"}
	}
	if err := c.SetWriter(0, src); err != nil {
		t.Fatal(err)
	}
	c.Update(matrix.Vec3{}, 8)
	if s := c.Stats(); s.GPUBatches != 0 || s.CPUPages != 8 || s.GPUError != "unsupported sample" || s.GPUFallbacks != 8 {
		t.Fatal(s)
	}
	c.config.WriterMode = vt.WriterCPU
	c.SetBatchRenderer(mock)
	c.Update(matrix.Vec3{}, 8)
	if s := c.Stats(); s.GPUBatches != 0 || s.CPUPages != 1 || s.GPUFallbacks != 0 || c.UsesGPUWriter() {
		t.Fatal(s)
	}
}

func TestRVTMultipleBatches(t *testing.T) {
	c := rvtFixture(t, cachePlane(0, 0, 8), 9)
	mock := &mockBatchRenderer{}
	c.SetBatchRenderer(mock)
	c.Update(matrix.Vec3{}, 75)
	if s := c.Stats(); s.GPUBatches != 2 || s.GPUPages != 75 || !slices.Equal(mock.sizes, []int{64, 11}) {
		t.Fatal(s, mock.sizes)
	}
}

func TestRVTBetweenFeedbackFences(t *testing.T) {
	c := rvtFixture(t, cachePlane(0, 0, 8), 2)
	mock := &mockBatchRenderer{}
	c.SetBatchRenderer(mock)
	c.RequestPage(0, 7, 7)
	c.Update(matrix.Vec3{}, 4)
	for range 2 {
		if changed := c.Update(matrix.Vec3{}, 4); changed || c.Stats().Evicted != 0 || c.Stats().FeedbackRequests != 0 {
			t.Fatal("cache churn without a new feedback fence", c.Stats())
		}
	}
	if !c.Update(matrix.Vec3{}, 4) || c.Stats().Evicted == 0 {
		t.Fatal("stale requests survived fallback", c.Stats())
	}
}

func TestRVTBatchMixedMaterials(t *testing.T) {
	ground := cachePlane(0, 0, 8)
	overlay := cachePlane(0, 0, 1)
	for i := range overlay {
		overlay[i].Priority = 4
		overlay[i].Writer = func(s Sample) Sample { s.Color = matrix.Color{1, 0, 1, 1}; return s }
	}
	makeCache := func() *Cache {
		c := rvtFixture(t, ground, 3)
		if err := c.TakeWriterWithSettings(2, slices.Clone(overlay), WriterSettings{SortPriority: 4}); err != nil {
			t.Fatal(err)
		}
		return c
	}
	actual, reference := makeCache(), makeCache()
	mock := &mockBatchRenderer{}
	actual.SetBatchRenderer(mock)
	eye := matrix.Vec3{7.5, 0, 7.5}
	actual.Update(eye, 8)
	reference.Update(eye, 8)
	if s := actual.Stats(); s.GPUPages == 0 || s.GPUFallbacks == 0 || s.CPUPages != s.GPUFallbacks || s.GPUPages+s.CPUPages != 8 {
		t.Fatal(s)
	}
	if !bytes.Equal(mock.publish(t, actual), reference.Atlas.Pix) || !bytes.Equal(actual.Table.Pix, reference.Table.Pix) {
		t.Fatal("unsupported material changed surrounding pages")
	}
}
