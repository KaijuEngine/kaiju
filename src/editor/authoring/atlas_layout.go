package authoring

import (
	"cmp"
	"fmt"
	"image"
	"image/draw"
	"slices"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/matrix"
)

// Keep prior placements first. If fragmentation prevents a fit, retry a
// deterministic fresh layout before reporting page overflow.
func placeAtlas(d *db.AtlasDocument, prior map[string]matrix.Vec4i) error {
	n := d.PageSize
	margin := d.Padding + d.Extrusion
	page := image.Rect(0, 0, n, n)
	order := make([]int, len(d.Inputs))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int {
		a, b := d.Inputs[i].Baseline, d.Inputs[j].Baseline
		return cmp.Or(cmp.Compare(b.Source[3], a.Source[3]), cmp.Compare(b.Source[2], a.Source[2]), cmp.Compare(a.ID, b.ID))
	})
	// Each occupied pixel records the exclusive right edge of its slot.
	// A failed candidate skips that entire run, including the reserved gap.
	occupancy := make([]uint16, n*n)
	collision := func(r image.Rectangle) int {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for _, edge := range occupancy[y*n+r.Min.X : y*n+r.Max.X] {
				if edge != 0 {
					return int(edge)
				}
			}
		}
		return 0
	}
	put := func(r image.Rectangle, i int) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				occupancy[y*n+x] = uint16(r.Max.X)
			}
		}
		s := &d.Inputs[i].Baseline.Source
		s[0], s[1] = int32(r.Min.X+margin), int32(r.Min.Y+margin)
	}
	attempt := func(keep bool) error {
		clear(occupancy)
		placed := make([]bool, len(order))
		if keep {
			for i, input := range d.Inputs {
				old, ok := prior[input.Baseline.ID]
				if !ok || old[2] != input.Baseline.Source[2] || old[3] != input.Baseline.Source[3] {
					continue
				}
				slot := atlasRect(old).Inset(-margin)
				if slot.In(page) && collision(slot) == 0 {
					put(slot, i)
					placed[i] = true
				}
			}
		}
		// Equal-sized rectangles cannot fill earlier rejected gaps.
		var last, offset image.Point
		for _, i := range order {
			if placed[i] {
				continue
			}
			r := d.Inputs[i].Baseline
			size := image.Pt(int(r.Source[2])+margin*2, int(r.Source[3])+margin*2)
			if size != last {
				last, offset = size, image.Point{}
			}
			for offset.Y+size.Y <= n {
				if offset.X+size.X > n {
					offset.X = 0
					offset.Y++
					continue
				}
				slot := image.Rectangle{Min: offset, Max: offset.Add(size)}
				if edge := collision(slot); edge > 0 {
					offset.X = edge
					continue
				}
				put(slot, i)
				placed[i] = true
				offset.X = slot.Max.X
				break
			}
			if !placed[i] {
				return fmt.Errorf("atlas page %dx%d cannot fit %s (%dx%d including margin), increase pageSize or split the inputs", n, n, r.Name, size.X, size.Y)
			}
		}
		return nil
	}
	if len(prior) > 0 && attempt(true) == nil {
		return nil
	}
	return attempt(false)
}

func atlasRect(s matrix.Vec4i) image.Rectangle {
	x, y := int(s[0]), int(s[1])
	return image.Rect(x, y, x+int(s[2]), y+int(s[3]))
}

// Duplicate the nearest straight-alpha edge pixels, including the corners.
// The outer padding remains transparent. The visible UVs exclude both bands.
func blitAtlas(dst *image.NRGBA, to image.Rectangle, src image.Image, from image.Point, extrude int) {
	draw.Draw(dst, to, src, from, draw.Src)
	for y := to.Min.Y; y < to.Max.Y; y++ {
		a, b := dst.NRGBAAt(to.Min.X, y), dst.NRGBAAt(to.Max.X-1, y)
		for i := range extrude {
			dst.SetNRGBA(to.Min.X-1-i, y, a)
			dst.SetNRGBA(to.Max.X+i, y, b)
		}
	}
	for i := range extrude {
		for _, pair := range [][2]int{{to.Min.Y - i - 1, to.Min.Y}, {to.Max.Y + i, to.Max.Y - 1}} {
			x := to.Min.X - extrude
			a, b := dst.PixOffset(x, pair[0]), dst.PixOffset(x, pair[1])
			size := 4 * (to.Dx() + extrude*2)
			copy(dst.Pix[a:a+size], dst.Pix[b:b+size])
		}
	}
}
