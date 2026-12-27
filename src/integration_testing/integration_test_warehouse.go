//go:build (debug || rendererbench) && editor

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"strconv"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/lighting"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	profiles "kaijuengine.com/rendering/lighting"
)

func init() { tests["warehouse-lights"] = checkWarehouseLights }

const (
	warehouseRoute  = 1200
	warehouseCols   = 32
	warehouseRows   = 16
	warehouseCount  = warehouseCols * warehouseRows
	warehouseHeight = 2.5
	warehouseCone   = .28
)

type warehouseConfig struct {
	name      string
	count     int
	footprint matrix.Float
	movers    int
	shadows   bool
}

func warehousePreset(name string) warehouseConfig {
	c := warehouseConfig{name: "busy", count: warehouseCount, footprint: 4.22, movers: 16, shadows: true}
	switch name {
	case "", "busy":
	case "facility":
		c.name, c.footprint, c.movers = name, 2.55, 4
	case "stress":
		c.name, c.footprint, c.movers = name, 7.8, 64
	default:
		panic("KAIJU_WAREHOUSE_MODE must be busy, facility or stress")
	}
	return c
}

func (c warehouseConfig) radius() matrix.Float {
	return matrix.Sqrt(c.footprint*c.footprint + warehouseHeight*warehouseHeight)
}

func warehousePatch(i int) matrix.Vec3 {
	return matrix.Vec3{matrix.Float(2*(i%warehouseCols) - warehouseCols + 1), 0, matrix.Float(2*(i/warehouseCols) - warehouseRows + 1)}
}

func (c warehouseConfig) moves(i int) bool {
	x, z := i%warehouseCols, i/warehouseCols
	switch c.movers {
	case 4:
		return x%16 == 1 && z%8 == 1
	case 16:
		return x%8 == 1 && z%4 == 1
	default:
		return x%4 == 1 && z%2 == 1
	}
}

func (c warehouseConfig) casts(i int) bool {
	return c.shadows && (c.moves(i) || (i%8 == 4 && (i/warehouseCols)%4 == 2))
}

func warehouseKind(i int) rendering.LightType {
	if (i%warehouseCols+i/warehouseCols/8)%2 == 0 {
		return rendering.LightTypeSpot
	}
	return rendering.LightTypePoint
}

func warehousePosition(i int, moving bool, phase matrix.Float) matrix.Vec3 {
	p := warehousePatch(i)
	p[1] = warehouseHeight
	if moving {
		t := phase*4 + matrix.Float(i)
		p[0] += .35 * matrix.Sin(t)
		p[2] += .35 * matrix.Cos(t)
	}
	return p
}

func warehouseCamera(cam *cameras.StandardCamera, phase matrix.Float) {
	// A high view keeps even the corner fixtures in frame for every pose.
	cam.SetPositionAndLookAtWithUp(matrix.Vec3{3 * matrix.Sin(phase), 39, 4 + 2*matrix.Cos(phase)}, matrix.Vec3{}, matrix.Vec3Forward())
}

// Independent count at actual floor receivers, before any occlusion by props.
// Clip to the spot cone as well as the sphere, never to the renderer's lists.
func (c warehouseConfig) overlap(phase matrix.Float) (int, int) {
	lo, hi := c.count, 0
	var lamps [warehouseCount]matrix.Vec3
	for i := range c.count {
		lamps[i] = warehousePosition(i, c.moves(i), phase)
	}
	r := c.radius()
	for z := 4; z < warehouseRows-4; z++ {
		for x := 4; x < warehouseCols-4; x++ {
			n := 0
			p := warehousePatch(z*warehouseCols + x)
			for i, lamp := range lamps[:c.count] {
				d2 := lamp.Subtract(p).LengthSquared()
				if d2 < r*r && (warehouseKind(i) == rendering.LightTypePoint || warehouseHeight*warehouseHeight > warehouseCone*warehouseCone*d2) {
					n++
				}
			}
			lo, hi = min(lo, n), max(hi, n)
		}
	}
	return lo, hi
}

type warehouseScene struct {
	cam             *cameras.StandardCamera
	lights          []*lighting.LightEntry
	moving, flicker []int
	carts           []*matrix.Transform
}

func (s *warehouseScene) advance(frame int) {
	phase := matrix.Float(frame%warehouseRoute) * (360 * matrix.DegToRadVal / warehouseRoute)
	warehouseCamera(s.cam, phase)
	for _, i := range s.moving {
		p := warehousePosition(i, true, phase)
		s.lights[i].Transform.SetPosition(p)
		s.lights[i].SetPosition(p)
	}
	for _, i := range s.flicker {
		s.lights[i].SetIntensity(float32(1 + .18*matrix.Sin(phase*19+matrix.Float(i))))
	}
	for i, cart := range s.carts {
		cart.SetPosition(matrix.Vec3{18 * matrix.Sin(2*phase+matrix.Float(i)), .35, matrix.Float(i*8 - 12)})
	}
}

func buildWarehouse(host *engine.Host, c warehouseConfig) *warehouseScene {
	s := &warehouseScene{cam: host.PrimaryCamera().(*cameras.StandardCamera)}
	s.cam.SetFOV(60)
	view, _ := host.RenderViews.Default()
	if err := view.SetLighting(profiles.Default().Default); err != nil {
		panic(err)
	}
	cube := rendering.NewMeshTexturableCube(host.MeshCache())
	box := func(pos, size matrix.Vec3, color matrix.Color) *matrix.Transform {
		d, sd := newPBRTestSphereDrawing(host)
		d.Mesh = cube
		d.Transform.SetPosition(pos)
		d.Transform.SetScale(size)
		sd.MeRoEmAo = matrix.Vec4{0, .82, 0, 1}
		sd.VertColors = color
		host.Drawings.AddDrawing(d)
		return d.Transform
	}
	box(matrix.Vec3{0, -.1, 0}, matrix.Vec3{66, .2, 34}, matrix.Color{.54, .57, .59, 1})
	for _, sign := range []matrix.Float{-1, 1} {
		box(matrix.Vec3{0, 1, sign * 16.8}, matrix.Vec3{66, 2, .2}, matrix.Color{.34, .38, .4, 1})
		box(matrix.Vec3{sign * 32.8, 1, 0}, matrix.Vec3{.2, 2, 34}, matrix.Color{.34, .38, .4, 1})
	}
	// Stacks sit on even coordinates and leave all odd floor probes clear.
	for z := -14; z <= 14; z += 2 {
		if z%8 == 4 || z%8 == -4 {
			continue
		}
		for x := -30; x <= 30; x += 4 {
			h := matrix.Float(7+(x+z+48)%8) * .1
			box(matrix.Vec3{matrix.Float(x), h * .5, matrix.Float(z)}, matrix.Vec3{1.05, h, 1.05}, matrix.Color{.46, .28, .16, 1})
		}
	}
	for range 4 {
		s.carts = append(s.carts, box(matrix.Vec3{}, matrix.Vec3{1.9, .7, .8}, matrix.Color{.92, .52, .08, 1}))
	}
	dev := host.Window.GpuInstance.PrimaryDevice()
	casters := 0
	for i := range c.count {
		e := engine.NewEntity(host.WorkGroup())
		pos := warehousePosition(i, c.moves(i), 0)
		e.Transform.SetPosition(pos)
		l := rendering.NewLight(dev, host.AssetDatabase(), host.MaterialCache(), warehouseKind(i))
		l.SetPosition(pos)
		l.SetDirection(matrix.Vec3Down())
		l.SetAmbient(matrix.Vec3{})
		l.SetCutoff(.65)
		l.SetOuterCutoff(warehouseCone)
		l.SetClusterRange(float32(c.radius()))
		l.SetLinear(0)
		l.SetQuadratic(.16)
		if i%2 == 0 {
			l.SetDiffuse(matrix.Vec3{1, .74, .50})
		} else {
			l.SetDiffuse(matrix.Vec3{.52, .76, 1})
		}
		cast := c.casts(i)
		l.SetCastsShadows(cast)
		if cast {
			casters++
		}
		if c.moves(i) {
			s.moving = append(s.moving, i)
		} else if i%17 == 0 {
			s.flicker = append(s.flicker, i)
		}
		s.lights = append(s.lights, host.Lighting().Lights.Add(&e.Transform, l))
	}
	s.advance(0)
	lo, hi := c.overlap(0)
	fmt.Printf("WAREHOUSE mode=%s lights=%d moving=%d casters=%d shadows=%t overlap_min=%d overlap_max=%d\n", c.name, c.count, len(s.moving), casters, c.shadows, lo, hi)
	return s
}

func benchmarkWarehouse(host *engine.Host) func(int) {
	c := warehousePreset(os.Getenv("KAIJU_WAREHOUSE_MODE"))
	if count := os.Getenv("KAIJU_WAREHOUSE_LIGHTS"); count != "" {
		n, err := strconv.Atoi(count)
		if err != nil || n < 0 || n > warehouseCount {
			panic("KAIJU_WAREHOUSE_LIGHTS must be 0–512")
		}
		c.count = n
	}
	c.shadows = os.Getenv("KAIJU_WAREHOUSE_SHADOWS") != "0"
	return buildWarehouse(host, c).advance
}

// Sample the latest published plan each host interval. This avoids a queue
// drain per frame. With threaded submission individual samples can repeat.
type warehouseShadowSamples struct {
	last                                          rendering.LocalShadowStats
	draws, cached, deferred, evictions, worstWait int
}

func (s *warehouseShadowSamples) add(p rendering.LocalShadowStats) {
	s.last = p
	s.draws += p.Draws
	s.cached += p.Cached
	s.deferred += p.Deferred
	s.evictions += p.Evictions
	s.worstWait = max(s.worstWait, p.MaxWaitFrames)
}

func (s warehouseShadowSamples) report(n int) {
	fmt.Printf("BENCH warehouse shadows lights=%d faces=%d tile=%d atlas_bytes=%d budget=%d mean_draws=%.2f mean_cached=%.2f mean_deferred=%.2f evictions=%d max_wait_frames=%d\n",
		s.last.Lights, s.last.Faces, s.last.TileSize, s.last.AtlasBytes, s.last.Budget,
		float64(s.draws)/float64(n), float64(s.cached)/float64(n), float64(s.deferred)/float64(n), s.evictions, s.worstWait)
}

// Compare all lights with one sparse group dimmed at a time. Nominal lamp
// positions in a group are eight metres apart, beyond any lamp's reach.
// Keep every light active to exercise the full 512-light list.
func checkWarehouseLights(host *engine.Host) {
	c := warehousePreset("busy")
	c.shadows = false
	s := buildWarehouse(host, c)
	view, _ := host.RenderViews.Default()
	for _, l := range s.lights {
		l.SetIntensity(1)
	}
	capture := func() *image.RGBA {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		return img
	}
	group := func(i int) int { return i%4 + 4*((i/warehouseCols)%4) }
	// Cross the camera's previous nearest-light sort boundary in both
	// directions, with new lamp positions and a new caster layout.
	poses := [...]int{0, 317, 877}
	pose := 0
	var reference *image.RGBA
	var check func(int)
	verifyCache := func() {
		p := view.LocalShadowStats()
		// 16 points (six faces each) and 16 spots. No geometry or
		// projections change during the brightness comparisons.
		if p.Lights != 32 || p.Faces != 112 || p.Cached != p.Faces || p.Draws != 0 || p.Deferred != 0 {
			panic(fmt.Sprintf("warehouse shadows did not settle: %+v", p))
		}
	}
	referencePose := func() {
		if c.shadows {
			verifyCache()
		}
		reference = capture()
		check(0)
	}
	check = func(k int) {
		if k == 16 {
			fmt.Printf("WAREHOUSE verified all 512 direct lights shadows=%t frame=%d\n", c.shadows, poses[pose])
			if c.shadows {
				pose++
				if pose == len(poses) {
					os.Exit(0)
				}
				s.advance(poses[pose])
			}
			c.shadows = !c.shadows
			for i, l := range s.lights {
				l.SetIntensity(1)
				l.SetCastsShadows(c.casts(i))
			}
			host.RunAfterFrames(48, referencePose)
			return
		}
		for i, l := range s.lights {
			if group(i) == k {
				l.SetIntensity(.01)
			}
		}
		host.RunAfterFrames(8, func() {
			if c.shadows {
				verifyCache()
			}
			dim := capture()
			for i, l := range s.lights {
				if group(i) != k {
					continue
				}
				p, ok := matrix.Mat4ToScreenSpace(warehousePatch(i), s.cam.View(), s.cam.Projection(), s.cam.Viewport())
				x, y := int(p[0]), int(p[1])
				a, b := reference.RGBAAt(x, y), dim.RGBAAt(x, y)
				if !ok || !image.Pt(x, y).In(dim.Bounds()) || int(a.R)+int(a.G)+int(a.B)-int(b.R)-int(b.G)-int(b.B) < 6 {
					panic(fmt.Sprintf("warehouse light %d failed at (%d,%d): bright %v, dim %v", i, x, y, a, b))
				}
				l.SetIntensity(1)
			}
			check(k + 1)
		})
	}
	host.RunAfterFrames(24, referencePose)
}
