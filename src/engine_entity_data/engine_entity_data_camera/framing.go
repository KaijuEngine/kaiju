/******************************************************************************/
/* framing.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_camera

import (
	"errors"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

type CameraFit int32

const (
	FitLegacy CameraFit = iota
	FitExpand
	FitHeight
	FitWidth
	FitCrop
	FitLetterbox
)

// Framing describes the world visible inside a top-left output rectangle.
// Scale measures output pixels per design pixel.
type Framing struct {
	Width, Height float32
	Viewport      matrix.Vec4
	Scale         float32
}

func (c CameraEntityData) ValidateFraming() error {
	if c.Type != CameraTypeOrthographic {
		return nil
	}
	if c.ReferenceWidth < 0 || c.ReferenceHeight < 0 || (c.ReferenceWidth == 0) != (c.ReferenceHeight == 0) {
		return errors.New("set both reference dimensions to positive pixels or leave both zero")
	}
	if c.FitMode < FitLegacy || c.FitMode > FitLetterbox {
		return errors.New("camera FitMode must be 0 through 5")
	}
	for _, v := range []float32{c.Width, c.Height, c.PixelsPerUnit, c.SafeArea} {
		if matrix.IsInf(v, 0) || matrix.IsNaN(v) || v < 0 {
			return errors.New("camera extents, pixels per unit and safe area must be finite and non-negative")
		}
	}
	if c.SafeArea >= .5 {
		return errors.New("camera SafeArea must be less than 0.5")
	}
	return nil
}

func (c CameraEntityData) ppu() float32 {
	if c.PixelsPerUnit > 0 && !matrix.IsInf(c.PixelsPerUnit, 0) {
		return c.PixelsPerUnit
	}
	return 100
}

func (c CameraEntityData) CameraPosition(pos matrix.Vec3) matrix.Vec3 {
	if c.Type == CameraTypeOrthographic && c.PixelPerfect && c.SnapCamera {
		ppu := c.ppu()
		for i := 0; i < 2; i++ {
			pos[i] = matrix.Round(pos[i]*ppu) / ppu
		}
	}
	return pos
}

func (c CameraEntityData) SpritePPU() matrix.Float {
	if c.Type == CameraTypeOrthographic && c.PixelPerfect && c.SnapSprites {
		return c.ppu()
	}
	return 0
}

func (c CameraEntityData) layout(vw, vh float32) (float32, float32, cameras.Presentation) {
	vw, vh = max(vw, 1), max(vh, 1)
	f := c.Framing(vw, vh)
	return f.Width, f.Height, cameras.Presentation{Target: matrix.Vec2{vw, vh}, Area: f.Viewport, PixelPerfect: c.PixelPerfect, SpritePPU: c.SpritePPU()}
}

func (c CameraEntityData) Framing(vw, vh float32) Framing {
	vw, vh = max(1, vw), max(1, vh)
	f := Framing{Viewport: matrix.Vec4{0, 0, vw, vh}}
	w, h := c.Width, c.Height
	if c.Type != CameraTypeOrthographic {
		if w <= 0 {
			w = vw
		}
		if h <= 0 {
			h = vh
		}
		f.Width, f.Height = w, h
		return f
	}
	mode, ppu := c.FitMode, c.ppu()
	if mode == FitLegacy && c.FitViewport {
		mode = FitExpand
	}
	rw, rh := float32(c.ReferenceWidth), float32(c.ReferenceHeight)
	if rw > 0 && rh > 0 {
		switch {
		case c.PixelPerfect || (w <= 0 && h <= 0):
			w, h = rw/ppu, rh/ppu
		case w <= 0:
			w = h * rw / rh
		case h <= 0:
			h = w * rh / rw
		}
	}
	if mode == FitLegacy && c.PixelPerfect {
		mode = FitLetterbox
	}
	// Match FitViewport's one-sided reference and automatic viewport fallback.
	if mode != FitLegacy && (w > 0 || h > 0) {
		if w <= 0 {
			w = h * vw / vh
		}
		if h <= 0 {
			h = w * vh / vw
		}
	}
	if w <= 0 {
		w = vw
		if c.PixelPerfect {
			w /= ppu
		}
	}
	if h <= 0 {
		h = vh
		if c.PixelPerfect {
			h /= ppu
		}
	}
	// Divide by the original integer resolution when available. Converting
	// through world units first can turn an exact 3x fit into 2.9999998x.
	sx, sy := vw/w/ppu, vh/h/ppu
	if c.PixelPerfect && rw > 0 && rh > 0 {
		sx, sy = vw/rw, vh/rh
	}
	scale := min(sx, sy)
	switch mode {
	case FitHeight:
		scale = sy
	case FitWidth:
		scale = sx
	case FitCrop:
		scale = max(sx, sy)
	}
	if c.PixelPerfect && c.IntegerScale {
		f.Scale = max(1, matrix.Floor(scale))
		if c.Overscan || mode == FitCrop {
			f.Scale = max(1, matrix.Ceil(max(sx, sy)))
		}
	} else {
		f.Scale = scale
	}
	scale = f.Scale * ppu
	if mode == FitLetterbox {
		pw, ph := min(vw, max(1, matrix.Round(w*scale))), min(vh, max(1, matrix.Round(h*scale)))
		f.Viewport = matrix.Vec4{matrix.Floor((vw - pw) / 2), matrix.Floor((vh - ph) / 2), pw, ph}
	}
	if mode == FitLegacy || (mode == FitLetterbox && !(c.PixelPerfect && c.IntegerScale)) {
		f.Width, f.Height = w, h
	} else {
		f.Width, f.Height = f.Viewport[2]/scale, f.Viewport[3]/scale
	}
	return f
}
