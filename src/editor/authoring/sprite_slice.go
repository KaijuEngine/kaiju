package authoring

import (
	"errors"
	"fmt"
	"image"
	"uuid"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// SliceOptions uses top-left source pixels. Margin excludes a symmetric
// border. Offset shifts the first cell within it. Threshold is exclusive.
type SliceOptions struct {
	Mode      string       `json:"mode"`
	Rect      matrix.Vec4i `json:"rect"`
	Cell      matrix.Vec2i `json:"cell"`
	Margin    matrix.Vec2i `json:"margin"`
	Offset    matrix.Vec2i `json:"offset"`
	Spacing   matrix.Vec2i `json:"spacing"`
	Trim      bool         `json:"trim"`
	Threshold uint8        `json:"threshold"`
}

type SlicePreview struct {
	Regions     []visual2d.Region  `json:"regions"`
	Removed     []string           `json:"removed"`
	Conflicts   []SliceConflict    `json:"conflicts"`
	TileChanges []TileRegionChange `json:"tileChanges,omitempty"`
	revision    string
	blocked     bool
}

func sliceKey(texture string, f visual2d.Frame) SliceIdentity {
	return SliceIdentity{SourceID: texture, Rect: matrix.Vec4i{
		f.Source[0] - f.Trim[0], f.Source[1] - f.Trim[1], f.Size[0], f.Size[1],
	}}
}

// Preview never writes the source or changes the history. Adding a manual
// rectangle retains the other slices. All other modes propose a replacement.
func (e *SpriteEditor) Preview(o SliceOptions) (*SlicePreview, error) {
	frames, err := sliceFrames(e.img, o)
	if err != nil {
		return nil, err
	}
	p := &SlicePreview{revision: e.Revision()}
	if o.Mode == "rect" {
		p.Regions = e.Document().Regions
		if len(p.Regions) >= visual2d.MaxSpriteRegions {
			return nil, errors.New("region limit reached")
		}
	} else {
		before := make([]SliceMatch, len(e.doc.Regions))
		byID := make(map[string]visual2d.Region, len(before))
		for i, r := range e.Document().Regions {
			before[i] = SliceMatch{r.ID, sliceKey(e.doc.Texture, r.Frame)}
			byID[r.ID] = r
		}
		incoming := make([]SliceIdentity, len(frames))
		for i, f := range frames {
			incoming[i] = sliceKey(e.doc.Texture, f)
		}
		plan, err := PlanSliceReimport(before, incoming)
		if err != nil {
			return nil, err
		}
		p.Removed, p.Conflicts = plan.Removed, plan.Conflicts
		p.blocked = len(p.Conflicts) > 0
		for i, id := range plan.IDs {
			r := byID[id]
			if id != "" {
				frames[i].Pivot = r.Pivot
			}
			r.Frame = frames[i]
			p.Regions = append(p.Regions, r)
		}
	}
	if o.Mode == "rect" {
		p.Regions = append(p.Regions, visual2d.Region{Frame: frames[0]})
	}
	for i := range p.Regions {
		if p.Regions[i].ID == "" {
			p.Regions[i].ID = uuid.NewV7().String()
			p.Regions[i].Name = fmt.Sprintf("Region %d", i+1)
		}
	}
	p.TileChanges = tileChanges(e.doc, p.Regions)
	return p, nil
}

func (e *SpriteEditor) Apply(preview *SlicePreview) error {
	if preview == nil || preview.revision != e.Revision() {
		return errors.New("sprite changed, preview slices again")
	}
	if preview.blocked {
		return errors.New("ambiguous slice matches, resolve overlapping logical rectangles first")
	}
	d := e.doc
	d.Regions = preview.Regions
	return e.Edit(d)
}

func sliceFrames(img image.Image, o SliceOptions) ([]visual2d.Frame, error) {
	var frames []visual2d.Frame
	bounds := img.Bounds()
	visible := func(x, y int) bool {
		_, _, _, a := img.At(x, y).RGBA()
		return a>>8 > uint32(o.Threshold)
	}
	add := func(logical image.Rectangle) error {
		box := logical
		if o.Trim && o.Mode != "alpha" {
			box = image.Rectangle{}
			for y := logical.Min.Y; y < logical.Max.Y; y++ {
				for x := logical.Min.X; x < logical.Max.X; x++ {
					if visible(x, y) {
						box = box.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			if box.Empty() {
				return nil
			}
		}
		if len(frames) >= visual2d.MaxSpriteRegions {
			return errors.New("too many sprite regions")
		}
		frames = append(frames, visual2d.Frame{
			Source: matrix.Vec4i{int32(box.Min.X), int32(box.Min.Y), int32(box.Dx()), int32(box.Dy())},
			Size:   matrix.Vec2i{int32(logical.Dx()), int32(logical.Dy())},
			Trim:   matrix.Vec2i{int32(box.Min.X - logical.Min.X), int32(box.Min.Y - logical.Min.Y)},
			Pivot:  matrix.NewVec2(logical.Dx(), logical.Dy()).Scale(.5),
		})
		return nil
	}
	switch o.Mode {
	case "single":
		if err := add(bounds); err != nil {
			return nil, err
		}
	case "rect":
		x, y, w, h := o.Rect.X(), o.Rect.Y(), o.Rect.Width(), o.Rect.Height()
		if x < 0 || y < 0 || w <= 0 || h <= 0 || w > int32(bounds.Dx())-x || h > int32(bounds.Dy())-y {
			return nil, errors.New("expected a rectangle within the image")
		}
		if err := add(image.Rect(int(x), int(y), int(x+w), int(y+h))); err != nil {
			return nil, err
		}
	case "grid":
		for i := range 2 {
			if o.Cell[i] <= 0 || o.Spacing[i] < 0 || o.Margin[i] < 0 || o.Offset[i] < 0 {
				return nil, errors.New("grid requires positive cell sizes and nonnegative spacing, margin and offset")
			}
		}
		w, h := int64(o.Cell.X()), int64(o.Cell.Y())
		right, bottom := int64(bounds.Dx())-int64(o.Margin.X()), int64(bounds.Dy())-int64(o.Margin.Y())
		for y := int64(o.Margin.Y()) + int64(o.Offset.Y()); y+h <= bottom; y += h + int64(o.Spacing.Y()) {
			for x := int64(o.Margin.X()) + int64(o.Offset.X()); x+w <= right; x += w + int64(o.Spacing.X()) {
				if err := add(image.Rect(int(x), int(y), int(x+w), int(y+h))); err != nil {
					return nil, err
				}
			}
		}
	case "alpha":
		if err := alphaRegions(bounds, visible, add); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unknown slicing mode %q", o.Mode)
	}
	if len(frames) == 0 {
		return nil, errors.New("no regions found with these slice settings")
	}
	return frames, nil
}

// alphaRegions visits each texel at most once. Flood horizontal runs to avoid
// recursion and a full-image stack on solid sheets. Diagonal cells are separate.
func alphaRegions(bounds image.Rectangle, visible func(int, int) bool, add func(image.Rectangle) error) error {
	w, h := bounds.Dx(), bounds.Dy()
	seen := make([]bool, w*h)
	take := func(x, y int) bool {
		i := y*w + x
		if seen[i] {
			return false
		}
		seen[i] = true
		return visible(x, y)
	}
	var stack []image.Rectangle
	push := func(x, y int) {
		left, right := x, x+1
		for left > 0 && take(left-1, y) {
			left--
		}
		for right < w && take(right, y) {
			right++
		}
		stack = append(stack, image.Rect(left, y, right, y+1))
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !take(x, y) {
				continue
			}
			push(x, y)
			var box image.Rectangle
			for len(stack) > 0 {
				row := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				box = box.Union(row)
				for _, adj := range [2]int{row.Min.Y - 1, row.Min.Y + 1} {
					if adj < 0 || adj >= h {
						continue
					}
					for col := row.Min.X; col < row.Max.X; col++ {
						if take(col, adj) {
							push(col, adj)
						}
					}
				}
			}
			if err := add(box); err != nil {
				return err
			}
		}
	}
	return nil
}
