//go:build debug && editor

package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"time"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/materialbuild"
)

func init() { tests["lighting-cinematic"] = testCinematicLighting }

// A colonnade casts bands of shadow across matte, polished and emissive
// surfaces. Keep the camera, shadow settings and geometry fixed. Exercise
// toggling each subsystem on an existing view, including returning to the
// baseline after the GPU passes and temporal histories have been active.
func testCinematicLighting(host *engine.Host) {
	dir := capturePath("lighting")
	if err := os.MkdirAll(dir, 0755); err != nil {
		panic(err)
	}
	p, err := lighting.Preset("ultra")
	if err != nil {
		panic(err)
	}
	p.OverrideSun, p.Azimuth, p.Elevation = true, 22, 18
	p.Near, p.Distance = 22, 90
	p.Atmosphere.FogDensity, p.Atmosphere.FogStart = .017, 1
	p.Atmosphere.Shafts = .55
	p.Atmosphere.Volumes[0] = lighting.FogVolume{
		Center: matrix.Vec3{-5, 1, -7}, Radius: 5, Density: .18, Color: matrix.Vec3{.16, .29, .48},
	}
	p.Post.Bloom, p.Post.Vignette, p.Post.Exposure = .26, .4, .75
	p.Post.Contrast, p.Post.Saturation = 1.1, 1.06
	p.Reflections.Map = cinematicPanorama()
	p.Reflections.Probes[0] = lighting.ReflectionProbe{
		Center: matrix.Vec3{2.4, 1, 0}, Radius: 2, Intensity: 1.2, Rotation: 85, Map: p.Reflections.Map,
	}

	host.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 2, 8}, matrix.Vec3{0, 1.65, -1})
	sun := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase(), host.MaterialCache(), rendering.LightTypeDirectional)
	sun.SetDirection(p.Sun())
	sun.SetCastsShadows(true)
	env := rendering.SkyAtmosphere{AirDensity: 1, AerosolDensity: 1, OzoneDensity: 1, GroundAlbedo: .3}.Environment(p.Sun().Negative(), 1, 1)
	sun.SetDiffuse(env.SunRadiance)
	sun.SetIntensity(1)
	host.Lighting().Lights.Add(&host.NewEntity().Transform, sun)
	view, _ := host.RenderViews.Default()
	view.SetSkyEnvironment(env)
	view.SetClusteredLighting(true)
	view.SetTemporalAA(false)

	cube, sphere := rendering.NewMeshTexturableCube(host.MeshCache()), rendering.NewMeshSphere(host.MeshCache(), 1, 64, 64)
	add := func(mesh *rendering.Mesh, pos, scale matrix.Vec3, tint matrix.Color, metal, roughness, emission matrix.Float) {
		draw, data := newPBRTestSphereDrawing(host)
		draw.Mesh = mesh
		draw.Transform.SetPosition(pos)
		draw.Transform.SetScale(scale)
		tex := slices.Clone(draw.Material.Textures)
		tex[2], tex[3] = tex[0], tex[0]
		draw.Material = draw.Material.CreateInstance(tex)
		data.VertColors = tint
		data.MeRoEmAo = matrix.Vec4{metal, roughness, emission, 1}
		host.Drawings.AddDrawing(draw)
	}
	stone := matrix.Color{.32, .28, .23, 1}
	add(cube, matrix.Vec3{0, -.3, -12}, matrix.Vec3{46, .6, 46}, stone, 0, .8, 0)
	for i := -6; i <= 6; i++ {
		x := matrix.Float(i) * 3.5
		for j := range 3 {
			z := matrix.Float(-6 - 9*j)
			add(cube, matrix.Vec3{x, 3, z}, matrix.Vec3{1.2, 6, 1.2}, stone, 0, .78, 0)
			add(cube, matrix.Vec3{x, 5.8, z}, matrix.Vec3{1.65, .4, 1.65}, stone, 0, .78, 0)
			add(cube, matrix.Vec3{x, 6.35, z}, matrix.Vec3{3.5, .7, 1.5}, stone, 0, .78, 0)
		}
	}
	for i, tint := range [...]matrix.Color{{.15, .36, .42, 1}, {.91, .45, .12, 1}, {.82, .86, .9, 1}} {
		x := matrix.Float(i-1) * 2.4
		add(cube, matrix.Vec3{x, .12, 0}, matrix.Vec3{2.15, .24, 2.15}, matrix.Color{.08, .08, .08, 1}, .2, .35, 0)
		add(sphere, matrix.Vec3{x, 1.14, 0}, matrix.Vec3One().Scale(.9), tint, min(1, matrix.Float(i)), .8-.35*matrix.Float(i), 0)
	}
	for _, x := range []matrix.Float{-4.2, 4.2} {
		add(cube, matrix.Vec3{x, .5, 0}, matrix.Vec3{.5, 1, .5}, stone, 0, .7, 0)
		add(sphere, matrix.Vec3{x, 1.22, 0}, matrix.Vec3One().Scale(.22), matrix.ColorWhite(), 0, 1, 12)
	}

	base := p
	base.Reflections.Enabled, base.Atmosphere.Enabled, base.Post.Enabled = false, false, false
	reflections := base
	reflections.Reflections = p.Reflections
	fog := reflections
	fog.Atmosphere = p.Atmosphere
	fog.Atmosphere.Shafts = 0
	shafts := fog
	shafts.Atmosphere.Shafts = p.Atmosphere.Shafts
	manual := p
	manual.Post.AutoExposure, manual.Post.Bloom = false, 0
	metering, bloom := manual, manual
	metering.Post.AutoExposure, bloom.Post.Bloom = true, p.Post.Bloom
	lens := p
	lens.Post.Passes[0], _ = lighting.NewCameraPass("lens", "lensDistortion")
	grain := p
	grain.Post.Passes[0], _ = lighting.NewCameraPass("grain", "filmGrain")
	grain.Post.Passes[0].Values[2] = 0
	stack := lens
	stack.Post.Passes[1] = grain.Post.Passes[0]
	reverse := stack
	reverse.Post.Passes[0], reverse.Post.Passes[1] = reverse.Post.Passes[1], reverse.Post.Passes[0]
	bypass := stack
	bypass.Post.Passes[0].Disabled, bypass.Post.Passes[1].Disabled = true, true
	graph := func(id string) lighting.Profile {
		s, err := ms.FromPreset(id)
		if err != nil {
			panic(err)
		}
		if id == "camera-effect" {
			s.Doc.Nodes = append(s.Doc.Nodes, materials.Apply("invert", "one_minus", "current"))
			s.Doc.Outputs["color"] = "invert"
		}
		program, err := materialbuild.BuildCameraEffect(context.Background(), s.Doc)
		if err != nil {
			panic(err)
		}
		return program.PreviewProfile(p)
	}
	mixed := stack
	mixed.Post.Passes[2] = mixed.Post.Passes[1]
	mixed.Post.Passes[1] = graph("camera-effect").Post.Passes[0]
	shots := [...]struct {
		name    string
		profile lighting.Profile
		compare string
	}{
		{"baseline", base, ""}, {"reflections", reflections, "baseline"},
		{"fog", fog, "reflections"}, {"shafts", shafts, "fog"},
		{"manual", manual, "shafts"}, {"metering", metering, "manual"},
		{"bloom", bloom, "manual"}, {"ultra", p, "metering"},
		{"lens", lens, "ultra"}, {"grain", grain, "ultra"}, {"stack", stack, "lens"},
		{"reverse", reverse, "stack"}, {"bypass", bypass, "reverse"},
		{"mixed", mixed, "stack"}, {"echo", graph("camera-echo"), "ultra"},
		{"restored", base, "ultra"},
	}
	stop := host.Window.GpuInstance.PrimaryDevice().ObserveGPUTiming()
	frames := map[string]*image.RGBA{}
	var capture func(int)
	capture = func(i int) {
		s := shots[i]
		if err := view.SetLighting(s.profile); err != nil {
			panic(err)
		}
		measureCinematic(host, s.name, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			if err := writeScreenshotImage(img, filepath.Join(dir, "cinematic-"+s.name+".png")); err != nil {
				panic(err)
			}
			if s.compare != "" {
				diff := cinematicDelta(frames[s.compare], img)
				fmt.Printf("cinematic %s vs %s mean RGB change %.4f/255\n", s.name, s.compare, diff)
				if diff < .01 {
					panic("cinematic pass has no visible effect: " + s.name)
				}
			}
			if s.name == "bypass" && cinematicDelta(frames["ultra"], img) > .25 {
				panic("bypassed camera passes changed output")
			}
			frames[s.name] = img
			if i+1 < len(shots) {
				capture(i + 1)
				return
			}
			stop()
			if cinematicDelta(frames["baseline"], img) > .25 {
				panic("cinematic state leaked into disabled profile")
			}
			os.Exit(0)
		})
	}
	capture(0)
}

// Collect only distinct completed GPU frames after warmup. Read back the
// image after the timed interval so capture cost never enters the samples.
func measureCinematic(host *engine.Host, name string, done func()) {
	gpu := host.Window.GpuInstance.PrimaryDevice()
	host.RunAfterFrames(32, func() {
		start := gpu.GPUTiming()
		if !start.Supported {
			fmt.Printf("cinematic %s GPU timestamps unavailable\n", name)
			done()
			return
		}
		var durations [60]time.Duration
		last, count, polls := start.Sequence, 0, 0
		var collect func()
		collect = func() {
			s := gpu.GPUTiming()
			if s.Sequence > last && s.Duration > 0 {
				last = s.Sequence
				durations[count] = s.Duration
				count++
			}
			if count == len(durations) {
				slices.Sort(durations[:])
				fmt.Printf("cinematic %s GPU %d samples p50 %v p95 %v\n", name, count, durations[29], durations[56])
				done()
				return
			}
			polls++
			if polls > 300 {
				panic("cinematic GPU timestamps stalled: " + name)
			}
			host.RunAfterFrames(1, collect)
		}
		host.RunAfterFrames(1, collect)
	})
}

// A cool hemisphere with warm luminous panels in HDR, encoded in RGBE.
func cinematicPanorama() string {
	b := bytes.NewBufferString("#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n-Y 8 +X 16\n")
	for y := range 8 {
		for x := range 16 {
			rgbe := [4]byte{90, 145, 220, 127}
			if y >= 4 {
				rgbe = [4]byte{134, 99, 72, 125}
			}
			if (x == 2 || x == 13) && y >= 1 && y <= 3 {
				rgbe = [4]byte{245, 166, 106, 131}
			}
			b.Write(rgbe[:])
		}
	}
	baked, err := lighting.BakeHDR(b)
	if err != nil {
		panic(err)
	}
	return baked
}

func cinematicDelta(a, b *image.RGBA) matrix.Float {
	if a.Rect != b.Rect {
		panic("cinematic capture changed extent")
	}
	var total int64
	for i, v := range a.Pix {
		if i%4 != 3 {
			total += int64(max(v, b.Pix[i]) - min(v, b.Pix[i]))
		}
	}
	return matrix.Float(total) / matrix.Float(a.Rect.Dx()*a.Rect.Dy()*3)
}
