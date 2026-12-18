/******************************************************************************/
/* sprite_detect.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package textures

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
)

type DetectMode string

const (
	DetectAlpha           DetectMode = "alpha"
	DetectBackgroundColor DetectMode = "color"
)

type DetectOptions struct {
	Mode             DetectMode
	AlphaThreshold   uint8
	BackgroundColor  color.NRGBA
	AutoSampleCorner bool
	ColorTolerance   uint8
	MinWidth         int
	MinHeight        int
	MergeDistance    int
	Padding          int
	EightConnected   bool
	NamePrefix       string
}

func DefaultDetectOptions() DetectOptions {
	return DetectOptions{
		Mode:             DetectAlpha,
		AlphaThreshold:   1,
		AutoSampleCorner: true,
		ColorTolerance:   12,
		MinWidth:         2,
		MinHeight:        2,
		MergeDistance:    0,
		Padding:          0,
		EightConnected:   true,
		NamePrefix:       "sprite",
	}
}

type GridSliceOptions struct {
	CellWidth  int
	CellHeight int
	Cols       int
	Rows       int
	OffsetX    int
	OffsetY    int
	PaddingX   int
	PaddingY   int
	SkipEmpty  bool
	Mode       DetectMode
	AlphaMin   uint8
	BgColor    color.NRGBA
	Tolerance  uint8
	NamePrefix string
}

func toNRGBA(src image.Image) *image.NRGBA {
	if nrgba, ok := src.(*image.NRGBA); ok {
		return nrgba
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.SetNRGBA(x, y, color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
	return dst
}

func absDiffU8(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

func isForegroundPixel(c color.NRGBA, mode DetectMode, alphaMin uint8, bg color.NRGBA, tol uint8) bool {
	if mode == DetectBackgroundColor {
		if c.A == 0 && bg.A == 0 {
			return false
		}
		return absDiffU8(c.R, bg.R) > tol ||
			absDiffU8(c.G, bg.G) > tol ||
			absDiffU8(c.B, bg.B) > tol ||
			absDiffU8(c.A, bg.A) > tol
	}
	return c.A >= alphaMin
}

// DetectSprites scans an image and extracts tight bounding boxes for distinct
// sprites based on either alpha transparency or a background color.
func DetectSprites(img image.Image, opts DetectOptions) []SpriteRect {
	if img == nil {
		return nil
	}
	rgba := toNRGBA(img)
	w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	mode := opts.Mode
	if mode == "" {
		mode = DetectAlpha
	}
	alphaMin := opts.AlphaThreshold
	if alphaMin == 0 {
		alphaMin = 1
	}
	bg := opts.BackgroundColor
	if mode == DetectBackgroundColor && opts.AutoSampleCorner {
		bg = rgba.NRGBAAt(rgba.Bounds().Min.X, rgba.Bounds().Min.Y)
	}
	minW := max(1, opts.MinWidth)
	minH := max(1, opts.MinHeight)
	prefix := strings.TrimSpace(opts.NamePrefix)
	if prefix == "" {
		prefix = "sprite"
	}

	fg := make([]bool, w*h)
	baseX, baseY := rgba.Bounds().Min.X, rgba.Bounds().Min.Y
	for y := 0; y < h; y++ {
		rowOff := y * w
		pixOff := (y+baseY-rgba.Rect.Min.Y)*rgba.Stride + (baseX-rgba.Rect.Min.X)*4
		for x := 0; x < w; x++ {
			i := pixOff + x*4
			c := color.NRGBA{
				R: rgba.Pix[i],
				G: rgba.Pix[i+1],
				B: rgba.Pix[i+2],
				A: rgba.Pix[i+3],
			}
			if isForegroundPixel(c, mode, alphaMin, bg, opts.ColorTolerance) {
				fg[rowOff+x] = true
			}
		}
	}

	visited := make([]bool, w*h)
	queue := make([]int, 0, 256)
	var boxes []image.Rectangle

	neighbors4 := [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	neighbors8 := [8][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			if !fg[idx] || visited[idx] {
				continue
			}
			visited[idx] = true
			queue = append(queue[:0], idx)
			minX, maxX := x, x
			minY, maxY := y, y
			for head := 0; head < len(queue); head++ {
				cur := queue[head]
				cx, cy := cur%w, cur/w
				if cx < minX {
					minX = cx
				}
				if cx > maxX {
					maxX = cx
				}
				if cy < minY {
					minY = cy
				}
				if cy > maxY {
					maxY = cy
				}
				if opts.EightConnected {
					for _, d := range neighbors8 {
						nx, ny := cx+d[0], cy+d[1]
						if nx >= 0 && nx < w && ny >= 0 && ny < h {
							nIdx := ny*w + nx
							if fg[nIdx] && !visited[nIdx] {
								visited[nIdx] = true
								queue = append(queue, nIdx)
							}
						}
					}
				} else {
					for _, d := range neighbors4 {
						nx, ny := cx+d[0], cy+d[1]
						if nx >= 0 && nx < w && ny >= 0 && ny < h {
							nIdx := ny*w + nx
							if fg[nIdx] && !visited[nIdx] {
								visited[nIdx] = true
								queue = append(queue, nIdx)
							}
						}
					}
				}
			}
			boxes = append(boxes, image.Rect(minX, minY, maxX+1, maxY+1))
		}
	}

	// Optional proximity merge before size filtering so small detached parts
	// (e.g. eyebrows or floating dots) attach to their parent sprite.
	if opts.MergeDistance > 0 && len(boxes) > 1 {
		boxes = mergeNearbyRects(boxes, opts.MergeDistance)
	}

	filtered := boxes[:0]
	for _, r := range boxes {
		if r.Dx() < minW || r.Dy() < minH {
			continue
		}
		if opts.Padding > 0 {
			r = image.Rect(
				max(0, r.Min.X-opts.Padding),
				max(0, r.Min.Y-opts.Padding),
				min(w, r.Max.X+opts.Padding),
				min(h, r.Max.Y+opts.Padding),
			)
		}
		filtered = append(filtered, r)
	}
	boxes = sortRectsReadingOrder(filtered)

	out := make([]SpriteRect, len(boxes))
	for i, r := range boxes {
		name := fmt.Sprintf("%s_%d", prefix, i)
		out[i] = SpriteRect{
			Key:    name,
			Name:   name,
			X:      r.Min.X,
			Y:      r.Min.Y,
			Width:  r.Dx(),
			Height: r.Dy(),
		}
	}
	return out
}

func rectsWithinDistance(a, b image.Rectangle, dist int) bool {
	return a.Max.X+dist >= b.Min.X && b.Max.X+dist >= a.Min.X &&
		a.Max.Y+dist >= b.Min.Y && b.Max.Y+dist >= a.Min.Y
}

func mergeNearbyRects(rects []image.Rectangle, dist int) []image.Rectangle {
	out := append([]image.Rectangle(nil), rects...)
	merged := true
	for merged {
		merged = false
		for i := 0; i < len(out); i++ {
			for j := i + 1; j < len(out); j++ {
				if rectsWithinDistance(out[i], out[j], dist) {
					out[i] = out[i].Union(out[j])
					out = slices.Delete(out, j, j+1)
					j--
					merged = true
				}
			}
		}
	}
	return out
}

// sortRectsReadingOrder groups sprites into horizontal rows by vertical overlap
// and orders rows top-to-bottom, sprites left-to-right within each row.
func sortRectsReadingOrder(rects []image.Rectangle) []image.Rectangle {
	if len(rects) <= 1 {
		return rects
	}
	sorted := append([]image.Rectangle(nil), rects...)
	slices.SortFunc(sorted, func(a, b image.Rectangle) int {
		if a.Min.Y != b.Min.Y {
			return a.Min.Y - b.Min.Y
		}
		return a.Min.X - b.Min.X
	})
	type row struct {
		minY, maxY int
		items      []image.Rectangle
	}
	var rows []row
	for _, r := range sorted {
		placed := false
		for i := range rows {
			overlap := min(rows[i].maxY, r.Max.Y) - max(rows[i].minY, r.Min.Y)
			minH := min(rows[i].maxY-rows[i].minY, r.Dy())
			if overlap > 0 && overlap*2 >= minH {
				rows[i].items = append(rows[i].items, r)
				if r.Min.Y < rows[i].minY {
					rows[i].minY = r.Min.Y
				}
				if r.Max.Y > rows[i].maxY {
					rows[i].maxY = r.Max.Y
				}
				placed = true
				break
			}
		}
		if !placed {
			rows = append(rows, row{minY: r.Min.Y, maxY: r.Max.Y, items: []image.Rectangle{r}})
		}
	}
	out := make([]image.Rectangle, 0, len(sorted))
	for i := range rows {
		slices.SortFunc(rows[i].items, func(a, b image.Rectangle) int {
			if a.Min.X != b.Min.X {
				return a.Min.X - b.Min.X
			}
			return a.Min.Y - b.Min.Y
		})
		out = append(out, rows[i].items...)
	}
	return out
}

// SliceGrid divides an image into uniform cells by cell size or column/row counts.
func SliceGrid(img image.Image, imgW, imgH int, opts GridSliceOptions) []SpriteRect {
	var rgba *image.NRGBA
	if img != nil {
		rgba = toNRGBA(img)
		imgW = rgba.Bounds().Dx()
		imgH = rgba.Bounds().Dy()
	}
	if imgW <= 0 || imgH <= 0 {
		return nil
	}
	cellW, cellH := opts.CellWidth, opts.CellHeight
	if cellW <= 0 && opts.Cols > 0 {
		avail := imgW - opts.OffsetX - max(0, opts.Cols-1)*opts.PaddingX
		cellW = avail / opts.Cols
	}
	if cellH <= 0 && opts.Rows > 0 {
		avail := imgH - opts.OffsetY - max(0, opts.Rows-1)*opts.PaddingY
		cellH = avail / opts.Rows
	}
	if cellW <= 0 || cellH <= 0 {
		return nil
	}
	prefix := strings.TrimSpace(opts.NamePrefix)
	if prefix == "" {
		prefix = "sprite"
	}
	mode := opts.Mode
	if mode == "" {
		mode = DetectAlpha
	}
	alphaMin := opts.AlphaMin
	if alphaMin == 0 {
		alphaMin = 1
	}

	var out []SpriteRect
	idx := 0
	for y := opts.OffsetY; y+cellH <= imgH; y += cellH + max(0, opts.PaddingY) {
		for x := opts.OffsetX; x+cellW <= imgW; x += cellW + max(0, opts.PaddingX) {
			if opts.SkipEmpty && rgba != nil && !rectHasForeground(rgba, x, y, cellW, cellH, mode, alphaMin, opts.BgColor, opts.Tolerance) {
				continue
			}
			name := fmt.Sprintf("%s_%d", prefix, idx)
			out = append(out, SpriteRect{
				Key:    name,
				Name:   name,
				X:      x,
				Y:      y,
				Width:  cellW,
				Height: cellH,
			})
			idx++
		}
	}
	return out
}

func rectHasForeground(rgba *image.NRGBA, rx, ry, rw, rh int, mode DetectMode, alphaMin uint8, bg color.NRGBA, tol uint8) bool {
	baseX, baseY := rgba.Bounds().Min.X, rgba.Bounds().Min.Y
	for y := ry; y < ry+rh; y++ {
		pixOff := (y+baseY-rgba.Rect.Min.Y)*rgba.Stride + (baseX-rgba.Rect.Min.X)*4
		for x := rx; x < rx+rw; x++ {
			i := pixOff + x*4
			c := color.NRGBA{
				R: rgba.Pix[i],
				G: rgba.Pix[i+1],
				B: rgba.Pix[i+2],
				A: rgba.Pix[i+3],
			}
			if isForegroundPixel(c, mode, alphaMin, bg, tol) {
				return true
			}
		}
	}
	return false
}

// MergeWithExisting preserves existing keys, names, pivots, and per-sprite
// nine-slices when re-detecting sprites on the same sheet.
func MergeWithExisting(existing, detected []SpriteRect) []SpriteRect {
	if len(existing) == 0 {
		return detected
	}
	used := make([]bool, len(existing))
	usedKeys := make(map[string]struct{}, len(existing)+len(detected))
	out := make([]SpriteRect, len(detected))
	for i, d := range detected {
		dr := image.Rect(d.X, d.Y, d.X+d.Width, d.Y+d.Height)
		bestIdx := -1
		bestIoU := 0.5
		for j, e := range existing {
			if used[j] {
				continue
			}
			er := image.Rect(e.X, e.Y, e.X+e.Width, e.Y+e.Height)
			inter := dr.Intersect(er)
			if inter.Empty() {
				continue
			}
			interArea := float64(inter.Dx() * inter.Dy())
			unionArea := float64(dr.Dx()*dr.Dy()+er.Dx()*er.Dy()) - interArea
			if unionArea > 0 && interArea/unionArea >= bestIoU {
				bestIoU = interArea / unionArea
				bestIdx = j
			}
		}
		if bestIdx >= 0 {
			used[bestIdx] = true
			e := existing[bestIdx]
			d.Key = e.Key
			d.Name = e.Name
			if e.Pivot != nil {
				p := *e.Pivot
				d.Pivot = &p
			}
			d.NineSlice = e.NineSlice.Clone()
			usedKeys[d.Key] = struct{}{}
		}
		out[i] = d
	}
	// Ensure any unmatched newly-detected sprite keys don't collide with preserved keys.
	for i := range out {
		if _, dup := usedKeys[out[i].Key]; dup && i < len(detected) {
			// Check if this entry was itself the owner of that key or a collision.
			owner := false
			for j := range existing {
				if used[j] && existing[j].Key == out[i].Key && existing[j].Name == out[i].Name {
					owner = true
					break
				}
			}
			if !owner {
				base := out[i].Key
				for suffix := 1; ; suffix++ {
					cand := fmt.Sprintf("%s_%d", base, suffix)
					if _, exists := usedKeys[cand]; !exists {
						out[i].Key = cand
						out[i].Name = cand
						usedKeys[cand] = struct{}{}
						break
					}
				}
			}
		} else {
			usedKeys[out[i].Key] = struct{}{}
		}
	}
	return out
}

// CombineSprites merges the sprites at the given indices into a single sprite
// whose bounding box encompasses all of them, preserving the earliest selected
// sprite's key, name, pivot, and nine-slice. Returns the updated slice, the
// kept sprite index, and the removed sprite keys.
func CombineSprites(sprites []SpriteRect, indices []int) ([]SpriteRect, int, []string) {
	if len(indices) < 2 || len(sprites) < 2 {
		return sprites, -1, nil
	}
	unique := make([]int, 0, len(indices))
	seen := make(map[int]bool, len(indices))
	for _, idx := range indices {
		if idx >= 0 && idx < len(sprites) && !seen[idx] {
			seen[idx] = true
			unique = append(unique, idx)
		}
	}
	if len(unique) < 2 {
		return sprites, -1, nil
	}
	slices.Sort(unique)
	keepIdx := unique[0]
	first := sprites[keepIdx]
	minX, minY := first.X, first.Y
	maxX, maxY := first.X+first.Width, first.Y+first.Height
	removeSet := make(map[int]bool, len(unique)-1)
	removedKeys := make([]string, 0, len(unique)-1)
	for _, idx := range unique[1:] {
		sp := sprites[idx]
		if sp.X < minX {
			minX = sp.X
		}
		if sp.Y < minY {
			minY = sp.Y
		}
		if sp.X+sp.Width > maxX {
			maxX = sp.X + sp.Width
		}
		if sp.Y+sp.Height > maxY {
			maxY = sp.Y + sp.Height
		}
		removeSet[idx] = true
		removedKeys = append(removedKeys, sp.Key)
	}
	combined := first.Clone()
	combined.X = minX
	combined.Y = minY
	combined.Width = maxX - minX
	combined.Height = maxY - minY

	out := make([]SpriteRect, 0, len(sprites)-len(removeSet))
	newKeepIdx := keepIdx
	for i, sp := range sprites {
		if removeSet[i] {
			continue
		}
		if i == keepIdx {
			newKeepIdx = len(out)
			out = append(out, combined)
		} else {
			out = append(out, sp)
		}
	}
	return out, newKeepIdx, removedKeys
}
