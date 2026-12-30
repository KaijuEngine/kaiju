package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

func init() { tests["motion"] = integrationTestMotion }

// The matching Lua example is docs/examples/automation/motion.lua.
// The numbers illustrate a frame budget, not a measured benchmark.
func motionProfile() *motion.Canvas {
	const (
		mint   = "#64F5CE"
		orange = "#FF966B"
		violet = "#A99AFF"
		paper  = "#F2F6FF"
		muted  = "#9AABC6"
		hair   = "#304058"
	)
	c := motion.New(1280, 720)
	label := func(x, y, size matrix.Float, text, color string) *motion.Shape {
		return c.Text(text, size).Align("left").At(x, y).Fill(color)
	}
	mono := func(x, y matrix.Float, text, color string) *motion.Shape {
		return label(x, y, 16, text, color).Font("JetBrainsMono-Regular")
	}
	c.Rect(0, 0, 1280, 720).FillPaint(motion.Linear("#101B30", "#0A1020"))
	c.Ellipse(1070, 315, 460, 420).FillPaint(motion.Radial("#32488445", "#131D3600")).Blend(motion.Additive)
	c.Image("kaiju-icon.png", 54, 35, 46, 46)
	label(114, 57, 19, "KAIJU ENGINE", paper).Bold().Tracking(2)
	mono(1224, 57, "MOTION    /    SAMPLE DATA", muted).Align("right")
	c.Line(56, 103, 1224, 103).Stroke(hair, 1)
	label(53, 162, 54, "Frame budget", paper).Bold()
	mono(58, 221, "60 FPS TARGET    /    LAST 10 SECONDS", muted)
	// Sparkline grid, chart and marker.
	for i := range 5 {
		y := matrix.Float(288 + i*74)
		mono(58, y, fmt.Sprintf("%2d", 20-i*5), muted)
		c.Line(105, y, 795, y).Stroke(hair, 1)
	}
	for i := range 6 {
		x := matrix.Float(105 + i*138)
		mono(x, 617, fmt.Sprintf("%ds", 2*i), muted).Align("center")
	}
	for i := range 46 {
		x := matrix.Float(105 + i*15)
		c.Line(x, 337, x+8, 337).Stroke(orange, 1.5)
	}
	mono(795, 315, "16.7 ms", orange).Align("right")
	heights := []matrix.Float{477, 457, 466, 421, 445, 452, 421, 387, 409, 398, 452, 469, 441, 435, 396, 376, 388, 369, 420, 430, 407, 421, 410}
	curve := new(motion.Path).MoveTo(105, heights[0])
	for j, y := range heights[1:] {
		x := 105 + matrix.Float(j+1)*690/22
		curve.CubicTo(x-16, heights[j], x-16, y, x, y)
	}
	c.Group(func() {
		area := curve.Trim(0, 1).LineTo(795, 584).LineTo(105, 584).Close()
		c.Path(area).Stroke(mint, 0).FillPaint(motion.Linear("#607DFF18", "#52FFC531"))
		c.Path(curve).StrokePaint(motion.Linear("#928BFF", mint), 4).RoundJoins().Glow("#64F5CE30", 5)
	}).Clip(105, 338, 690, 246)
	end := curve.PointAt(1)
	c.Circle(end[0], end[1], 7).Fill(mint).Glow("#48FAD477", 9).Stroke("#0E1628", 3)
	// The arcs encode 7.4, 4.4 and 4.9 ms of a 16.7 ms budget.
	c.Rect(857, 142, 367, 500).Radius(24).Fill("#162137").Stroke(hair, 1).Shadow("#050A1666", 0, 10, 14)
	c.Save().At(1040, 313)
	for i := range 60 {
		c.Group(func() { c.Rect(-1, -140, 2, 6).Fill("#53617C") }).Rotate(matrix.Float(i * 6))
	}
	for i, part := range [][2]matrix.Float{{-88, 155}, {71, 91}, {166, 100}} {
		c.Arc(0, 0, 112, part[0], part[1]).Stroke([]string{mint, violet, orange}[i], 20)
	}
	c.Text("11.8", 52).At(0, -13).Bold().Fill(paper)
	mono(0, 31, "ms / frame", muted).Align("center")
	c.Restore()
	for i, name := range []string{"Rendering", "Simulation", "Available"} {
		y := matrix.Float(496 + i*49)
		c.Circle(897, y, 6).Fill([]string{mint, violet, orange}[i])
		label(920, y, 19, name, paper)
		mono(1187, y, []string{"7.4 ms", "4.4 ms", "4.9 ms"}[i], paper).Align("right")
	}
	c.Line(56, 667, 1224, 667).Stroke(hair, 1)
	mono(56, 692, "01    /    FRAME TIME (ms)", muted)
	mono(1224, 692, "1280 x 720    /    LOGICAL CANVAS", muted).Align("right")
	return c
}

func integrationTestMotion(h *engine.Host) {
	c := motionProfile()
	c.SetAssets(h.AssetDatabase())
	time.AfterFunc(40*time.Second, func() { panic("motion resize timeout") })
	sizes := [][2]int{{1280, 720}, {800, 600}}
	var check func()
	check = func() {
		w, ht := sizes[0][0], sizes[0][1]
		if h.Window.Width() != w || h.Window.Height() != ht {
			h.RunAfterFrames(1, check)
			return
		}
		if err := c.Draw(h); err != nil {
			panic(err)
		}
		h.RunAfterFrames(5, func() {
			gpu, err := captureScreenshotImage(h)
			if err != nil {
				panic(err)
			}
			// A window resize can precede swapchain recreation by several frames.
			if gpu.Bounds().Dx() != w || gpu.Bounds().Dy() != ht {
				h.RunAfterFrames(2, check)
				return
			}
			name := fmt.Sprintf("motion-%dx%d.png", w, ht)
			if err := writeScreenshotImage(gpu, filepath.Join(os.Getenv("KAIJU_MOTION_OUTPUT"), name)); err != nil {
				panic(err)
			}
			cpu, err := c.Preview(context.Background(), w, ht)
			if err != nil {
				panic(err)
			}
			bad, pixels := 0, 0
			for i := 0; i < len(cpu.Pix); i += 4 {
				if cpu.Pix[i+3] < 255 {
					continue
				}
				pixels++
				for channel := range 3 {
					d := int(cpu.Pix[i+channel]) - int(gpu.Pix[i+channel])
					if d > 12 || d < -12 {
						bad++
						break
					}
				}
			}
			fmt.Printf("%s: %d of %d opaque pixels differ by more than 12\n", name, bad, pixels)
			if pixels < w*ht/2 || bad > pixels/500 {
				panic("motion GPU/CPU mismatch")
			}
			sizes = sizes[1:]
			if len(sizes) == 0 {
				checkMotionBatches(h, c)
				return
			}
			h.Window.SetSize(sizes[0][0], sizes[0][1])
			h.RunAfterFrames(4, check)
		})
	}
	h.Window.SetSize(sizes[0][0], sizes[0][1])
	h.RunAfterFrames(4, check)
}

// Replace the mixed image, shape and glyph runs with several full batches,
// then shorten the list. Check both ends to catch stale draws or indices.
func checkMotionBatches(h *engine.Host, c *motion.Canvas) {
	check := func(draws int, done func()) {
		c.Reset()
		c.Rect(0, 0, 1280, 720).Fill("#101B30")
		for i := range draws {
			x, y := matrix.Float(i%64)*20+10, matrix.Float(i/64)*11+12
			c.Circle(x, y, 4).Fill("#64F5CE")
		}
		if err := c.Draw(h); err != nil {
			panic(err)
		}
		h.RunAfterFrames(5, func() {
			img, err := captureScreenshotImage(h)
			if err != nil {
				panic(err)
			}
			for _, i := range []int{0, 1023, 1024, 2047, 4095} {
				x, y := (i%64*20+10)*800/1280, 75+(i/64*11+12)*800/1280
				if (img.RGBAAt(x, y).G > 150) != (i < draws) {
					panic(fmt.Sprintf("motion: missing or stale circle %d of %d", i, draws))
				}
			}
			done()
		})
	}
	check(4096, func() {
		check(1, func() {
			c.Close()
			checkMotionImageAlpha(h)
		})
	})
}

// The middle pixel interpolates between opaque red and transparent blue.
// It must match a generated premultiplied image even after tinting.
func checkMotionImageAlpha(h *engine.Host) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	copy(src.Pix, []byte{255, 0, 0, 255, 0, 0, 255, 0})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		panic(err)
	}
	key := textures.EmbedBaked(buf.Bytes())
	raw, err := h.TextureCache().InsertRawTexture("motion-edge", []byte{255, 0, 0, 255, 0, 0, 0, 0}, 2, 1, textures.TextureFilterLinear)
	if err != nil {
		panic(err)
	}
	c := motion.New(800, 600)
	c.SetAssets(h.AssetDatabase())
	c.Rect(0, 0, 800, 600).Fill("#386898")
	c.Image(key, 100, 100, 201, 100).Fill("#80ffff")
	cpu, err := c.Preview(context.Background(), 800, 600)
	if err != nil {
		panic(err)
	}
	c.Image(raw.Key, 100, 300, 201, 100).Fill("#80ffff")
	if err := c.Draw(h); err != nil {
		panic(err)
	}
	h.RunAfterFrames(5, func() {
		gpu, err := captureScreenshotImage(h)
		if err != nil {
			panic(err)
		}
		for _, got := range []color.RGBA{cpu.RGBAAt(200, 150), gpu.RGBAAt(200, 150), gpu.RGBAAt(200, 350)} {
			if got.R < 90 || got.R > 94 || got.G < 50 || got.G > 54 || got.B < 74 || got.B > 78 {
				panic(fmt.Sprintf("motion: tinted edge %v, expected RGB (92, 52, 76)", got))
			}
		}
		c.Close()
		h.RunAfterFrames(3, func() { os.Exit(0) })
	})
}
