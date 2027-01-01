// Copyright (c) 2015-present Brent Farris. MIT License.
package material_workspace

import (
	"image"
	"image/color"
	"math"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/matrix"
)

// For lighting, each transition ends at its stop and can start no earlier
// than the previous stop. Intermediate hold keys reproduce the flat bands.
func lightingTrack(c ms.LightingCurve) ms.ResponseTrack {
	var track ms.ResponseTrack
	for i, stop := range c.Stops {
		k := ms.ResponseKey{Position: stop.Position, Mode: stop.Mode, Value: stop.Color[:]}
		if i > 0 {
			prev := c.Stops[i-1]
			start := max(prev.Position, stop.Position-stop.Width)
			if start >= stop.Position {
				k.Mode = "step"
			} else if start > prev.Position && k.Mode != "step" {
				track.Keys = append(track.Keys, ms.ResponseKey{Position: start, Mode: "step", Value: prev.Color[:]})
			}
		}
		track.Keys = append(track.Keys, k)
	}
	return track
}

func curvePlot(t ms.ResponseTrack, rgb bool, cursor matrix.Float) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 240, 134))
	lo, hi := matrix.Float(0), matrix.Float(1)
	for _, k := range t.Keys {
		for _, v := range k.Value {
			lo = min(lo, v)
			hi = max(hi, v)
		}
	}
	base := 125
	if rgb {
		base = 101
	}
	y := func(v matrix.Float) int {
		return base - int(math.Round((float64(v)-float64(lo))/(float64(hi)-float64(lo))*float64(base-9)))
	}
	x := func(v matrix.Float) int { return int(matrix.Round(v*223)) + 8 }
	channels := []color.RGBA{{242, 110, 104, 255}, {115, 219, 146, 255}, {113, 176, 252, 255}, {240, 228, 225, 255}}
	if len(t.Keys[0].Value) == 1 {
		channels[0] = color.RGBA{254, 186, 119, 255}
	}
	var prev [4]int
	for i := range 240 {
		for j := range 134 {
			c := color.RGBA{30, 28, 29, 255}
			if i >= 8 && i <= 231 && j >= 9 && j <= base && ((i-8)%56 == 0 || i == 231 || (j-9)%23 == 0 || j == base) {
				c = color.RGBA{57, 53, 54, 255}
			}
			img.SetRGBA(i, j, c)
		}
		if i < 8 || i > 231 {
			continue
		}
		v := t.Sample(matrix.Float(i-8) / 223)
		for j := range t.Keys[0].Value {
			end := y(v[j])
			if i == 8 {
				prev[j] = end
			}
			for k := min(prev[j], end); k <= max(prev[j], end)+1; k++ {
				img.SetRGBA(i, k, channels[j])
			}
			prev[j] = end
		}
		if rgb {
			channel := func(n int) uint8 {
				return uint8(255 * matrix.Sqrt(matrix.Clamp(v[n], matrix.Float(0), matrix.Float(1))))
			}
			c := color.RGBA{channel(0), channel(1), channel(2), 255}
			for j := 109; j < 128; j++ {
				img.SetRGBA(i, j, c)
			}
		}
	}
	if cursor >= 0 && cursor <= 1 {
		for i := 5; i <= base+3; i += 3 {
			img.SetRGBA(x(cursor), i, color.RGBA{241, 237, 224, 255})
		}
	}
	for _, k := range t.Keys {
		for j, v := range k.Value {
			u, w := x(k.Position), y(v)
			for a := -3; a <= 3; a++ {
				for b := -3; b <= 3; b++ {
					if a*a+b*b <= 9 {
						img.SetRGBA(u+a, w+b, channels[j])
					}
				}
			}
		}
	}
	return img
}

func (w *Workspace) plot(r controls, t ms.ResponseTrack, rgb bool, cursor matrix.Float, choose func(matrix.Float)) {
	if len(t.Keys) < 2 {
		return
	}
	if card := w.studyImage(r, curvePlot(t, rgb, cursor), 21); card != nil {
		help := w.messages().Label("editor.material.help.curve_plot.plot", "Click the plot to sample all tracks at this input position. The horizontal axis runs from the minimum to the maximum input.")
		if w.exploration.tool == "Sculpt" {
			help = w.messages().Label("editor.material.help.curve_plot.lightingPlot", "Click the lighting curve to select the closest color stop. The horizontal axis is the chosen lighting coordinate.")
		}
		r.help(card, help)
		click(card, func() {
			if pt, ok := card.UI.CursorPositionInBox(); ok {
				choose(matrix.Clamp((pt[0]*240-8)/223, matrix.Float(0), matrix.Float(1)))
			}
		})
	}
}
