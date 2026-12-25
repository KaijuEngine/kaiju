package gameplay

import (
	"os"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
)

// Override these defaults at link time on devices with no environment.
var Mode = "live"
var Route = "tour"
var sessionID string

// Separate pixel diagnostic. The ordinary lamp route remains continuous.
var lampCheck = os.Getenv("AFTERLIGHT_LAMP_CHECK") == "1" &&
	os.Getenv("AFTERLIGHT_ROUTE") == "lamp" && os.Getenv("AFTERLIGHT_CAPTURE") != ""

const lampCheckFrames = 90

func init() {
	if m := os.Getenv("AFTERLIGHT_MODE"); m != "" {
		Mode = m
	}
	if r := os.Getenv("AFTERLIGHT_ROUTE"); r != "" {
		Route = r
	}
}

// Keep driver, capture and benchmark poses deterministic. In the playable
// release, a 360-tick tour should take 12 seconds even on an uncapped GPU.
var desktopReplay = os.Getenv("AFTERLIGHT_MEASURE") != "" || os.Getenv("AFTERLIGHT_CAPTURE") != "" || os.Getenv("AFTERLIGHT_SUSTAIN") != ""
var fixedStep = build.Debug || desktopReplay || Measure != "" || Sustain != ""

func playable() bool { return !desktopReplay && Sustain == "" && Measure == "" }

func phase(tick *matrix.Float, period int, dt matrix.Float) matrix.Float {
	length := matrix.Float(max(period, 1))
	u := *tick / length
	if fixedStep {
		*tick++
	} else {
		*tick += dt * 30
	}
	*tick -= matrix.Floor(*tick/length) * length
	return u
}

// Top left, centre and right switch manual control, room and lamp. In manual
// mode the remainder of the screen acts like a two-axis stick.
func touchControls(host *engine.Host) (button int, turn, walk matrix.Float) {
	w := host.Window
	t := &w.Touch
	if !t.Pressed() && !t.Held() {
		return
	}
	p := t.Pointer(0)
	x := p.SX / float32(max(1, w.Width()))
	y := p.SY / float32(max(1, w.Height()))
	if y < .2 {
		if t.Pressed() {
			button = 1 + min(2, int(3*x))
		}
	} else {
		turn, walk = matrix.Float(1-2*x), matrix.Float((.6-y)*2.5)
	}
	return
}

//kaiju:component gallery-camera
type GalleryCamera struct {
	Travel          matrix.Float `field:"travel" default:"0.8"`
	Turn            matrix.Float `field:"turn" default:"155"`
	WalkSpeed       matrix.Float `field:"walkSpeed" default:"2.5"`
	Period          int          `field:"period" default:"360"`
	start, rotation matrix.Vec3
	tick            matrix.Float
	manual, vault   bool
	trial           *sustainedTrial
}

func (c *GalleryCamera) Start(ctx engine.Context) {
	c.start, c.rotation = ctx.Entity.Transform.Position(), ctx.Entity.Transform.Rotation()
	configure(ctx.Host)
	if Sustain == "log" {
		c.trial = startMobileTrial(ctx.Host)
	} else if file := os.Getenv("AFTERLIGHT_SUSTAIN"); file != "" {
		c.trial = startTrial(ctx.Host, file)
	} else {
		startMeasurement(ctx.Host)
	}
}

func (c *GalleryCamera) Update(ctx engine.Context, dt matrix.Float) {
	if c.trial != nil {
		c.trial.sample(ctx.Host)
	}
	t := &ctx.Entity.Transform
	in := ctx.Host.Input
	button, turn, walk := touchControls(ctx.Host)
	if playable() && (in.Pressed("manual") || button == 1) {
		c.manual = !c.manual
	}
	if playable() && (in.Pressed("vault") || button == 2) {
		c.vault = !c.vault
		if !c.vault {
			t.SetPosition(c.start)
			t.SetRotation(c.rotation)
		}
	}
	p, r := c.start, c.rotation
	u := phase(&c.tick, c.Period, dt)
	if c.vault || Route == "vault" || Route == "door" {
		p = matrix.Vec3{5.7, 1.55, 2.6}
	} else if c.manual {
		p, r = t.Position(), t.Rotation()
		r[1] += turn * 80 * dt
		p = p.Subtract(t.Forward().Scale(dt * c.WalkSpeed * walk))
		if in.Held("left") {
			r[1] += 80 * dt
		}
		if in.Held("right") {
			r[1] -= 80 * dt
		}
		if in.Held("forward") {
			p = p.Subtract(t.Forward().Scale(dt * c.WalkSpeed))
		}
		if in.Held("back") {
			p = p.Add(t.Forward().Scale(dt * c.WalkSpeed))
		}
		p[1] = c.start[1]
	} else if Route == "tour" {
		p[0] += c.Travel * matrix.Sin(u*2*matrix.Deg2Rad(180))
		p[2] -= c.Travel * (1 - matrix.Cos(u*2*matrix.Deg2Rad(180)))
		if u > .34 && u < .84 {
			r[1] += c.Turn * (1 - matrix.Cos((u-.34)*4*matrix.Deg2Rad(180))) * .5
		}
	}
	t.SetPosition(p)
	t.SetRotation(r)
}

//kaiju:component gallery-lamp
type GalleryLamp struct {
	Stroke matrix.Float `field:"stroke" default:"1.25"`
	Period int          `field:"period" default:"360"`
	start  matrix.Vec3
	module *light.LightModule
	power  matrix.Float
	tick   matrix.Float
	off    bool
}

func (l *GalleryLamp) Start(ctx engine.Context) {
	l.start = ctx.Entity.Transform.Position()
	for _, data := range ctx.Entity.NamedData("LightModule") {
		if mod, ok := data.(*light.LightModule); ok {
			l.module = mod
			l.power = mod.Data.Intensity
		}
	}
}

func (l *GalleryLamp) Update(ctx engine.Context, dt matrix.Float) {
	button, _, _ := touchControls(ctx.Host)
	if Route != "door" && playable() && (ctx.Host.Input.Pressed("switch") || button == 3) {
		l.off = !l.off
	}
	p := l.start
	u := phase(&l.tick, l.Period, dt)
	if lampCheck {
		// Hold each pose for 5% of the authored cycle. Change power
		// alone in the middle so a static camera cannot hide stale GI.
		if u >= .05 && u < .20 {
			p[2] -= l.Stroke
		}
	} else if Route == "tour" || Route == "lamp" || Route == "vault" {
		p[2] += l.Stroke * matrix.Sin(4*matrix.Deg2Rad(180)*u)
	}
	ctx.Entity.Transform.SetPosition(p)
	if l.module != nil {
		lightOn := !l.off
		if Route == "tour" && u >= .90 || lampCheck && u >= .10 && u < .15 {
			lightOn = !lightOn
		}
		if lightOn {
			l.module.Data.Intensity = l.power
		} else {
			l.module.Data.Intensity = 0
		}
	}
}
