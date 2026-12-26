// Copyright (c) 2015-present Brent Farris. MIT License.
package gameplay

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// A process runs one arm. Neither scene nor lighting history crosses arms.
type options struct {
	Mode, Variant, Action, Output string
	FullShadows                   bool
}

var run = options{Mode: "on", Variant: "medium", Action: "interactive"}

func Prepare(host *engine.Host) {
	if runtime.GOOS == "android" {
		const root = "/sdcard/Android/data/org.kaiju.afterlight.research/files"
		data, err := os.ReadFile(filepath.Join(root, "scgi.json"))
		if err == nil {
			if err := json.Unmarshal(data, &run); err != nil {
				panic(err)
			}
			if run.Output != "" {
				if !filepath.IsLocal(run.Output) || filepath.Clean(run.Output) == "." {
					panic("expected relative output directory")
				}
				run.Output = filepath.Join(root, run.Output)
			}
		} else if !os.IsNotExist(err) {
			panic(err)
		}
	} else {
		run.FullShadows = os.Getenv("SCGI_FULL_SHADOWS") == "1"
		for key, value := range map[string]*string{"MODE": &run.Mode, "VARIANT": &run.Variant, "ACTION": &run.Action, "OUTPUT": &run.Output} {
			if s := os.Getenv("SCGI_" + key); s != "" {
				*value = s
			}
		}
	}
	if run.Mode != "off" && run.Mode != "on" {
		panic("invalid GI mode or variant")
	}
	switch run.Variant {
	case "one", "filter", "raw", "medium", "low", "black", "steady":
	default:
		panic("invalid variant")
	}
	switch run.Action {
	case "capture", "measure", "still":
		if run.Output == "" {
			panic("missing SCGI output directory")
		}
		if err := os.MkdirAll(run.Output, 0755); err != nil {
			panic(err)
		}
	case "interactive":
	default:
		panic("invalid SCGI action")
	}
	logging.ExtPlatformLogInfo(fmt.Sprintf("SCGI_START %+v", run))
	if run.Mode == "on" {
		host.RunOnRenderThread((*rendering.GPUDevice).EnableSurfaceGIInputs)
	}
}

//kaiju:component alcove-camera
type CameraRoute struct {
	Travel    matrix.Float `field:"travel" default:"0.15"`
	Period    int          `field:"period" default:"24" clamp:"1,3600"`
	PatchSize matrix.Float `field:"patchSize" default:"0.125"`
	Rays      int          `field:"rays" default:"2"`
	origin    matrix.Vec3
	frame     int
}

func (c *CameraRoute) Start(ctx engine.Context) {
	c.origin = ctx.Entity.Transform.Position()
	v, _ := ctx.Host.RenderViews.Default()
	if run.FullShadows {
		p := v.Lighting()
		p.Cache = false
		if err := v.SetLighting(p); err != nil {
			panic(err)
		}
	}
	var s rendering.SurfaceGISettings
	if run.Mode == "on" {
		s = patchSettings(c)
	}
	v.SetSurfaceGI(s)
	if run.Action != "interactive" {
		observe(ctx.Host, v, s)
	}
}

func (c *CameraRoute) Update(ctx engine.Context, dt matrix.Float) {
	p := c.origin
	phase := matrix.Float(c.frame) / matrix.Float(max(c.Period, 1))
	p[0] += c.Travel * matrix.Sin(matrix.Deg2Rad(360)*phase)
	ctx.Entity.Transform.SetPosition(p)
	c.frame = (c.frame + 1) % max(c.Period, 1)
}

//kaiju:component alcove-reflector
type ReflectorFinish struct {
	Absorber matrix.Vec3 `field:"absorber" default:"0,0,0"`
}

func (f *ReflectorFinish) Start(ctx engine.Context) {
	if run.Variant != "black" {
		return
	}
	sd, ok := ctx.Entity.ShaderData().(*rendering.PropertyDrawInstance)
	if !ok {
		panic("reflector needs Studio PBR")
	}
	rgb := f.Absorber
	if err := sd.SetProperty("tint", matrix.NewColor(rgb[0], rgb[1], rgb[2], 1)); err != nil {
		panic(err)
	}
}

//kaiju:component alcove-sun
type SunSwitch struct {
	Delay      int `field:"delay" default:"48" clamp:"0,3600"`
	OnFrames   int `field:"onFrames" default:"48" clamp:"1,3600"`
	DarkFrames int `field:"darkFrames" default:"24" clamp:"1,3600"`
	module     *light.LightModule
	power      float32
	frame      int
}

func (s *SunSwitch) Start(ctx engine.Context) {
	for _, data := range ctx.Entity.NamedData("LightModule") {
		if m, ok := data.(*light.LightModule); ok {
			s.module, s.power = m, m.Data.Intensity
			return
		}
	}
	panic("sun needs a light component")
}

func (s *SunSwitch) Update(ctx engine.Context, dt matrix.Float) {
	n := s.frame - s.Delay
	s.frame++
	on := max(1, s.OnFrames)
	if run.Variant == "steady" || n >= 0 && n%(on+max(1, s.DarkFrames)) < on {
		s.module.Data.Intensity = s.power
	} else {
		s.module.Data.Intensity = 0
	}
}
