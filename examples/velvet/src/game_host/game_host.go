package game_host

import (
	"fmt"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type GameHost struct {
	host          *engine.Host
	scene         map[string]*engine.Entity
	SightMaterial string
	looks         velvetLooks
	sight         [2]cone
	level         layout
	run
	clock scalar
	hud   hud
	band  sound
	best  int
}

func NewGameHost(h *engine.Host) *GameHost {
	return &GameHost{host: h, scene: map[string]*engine.Entity{}}
}
func (g *GameHost) MainLoaded(h *engine.Host, stage stages.LoadResult) {
	if h.Window == nil {
		return
	}
	for _, e := range stage.Entities {
		g.scene[e.Name()] = e
		if data := e.ShaderData(); data != nil {
			e.OnActivate.Add(data.Activate)
			e.OnDeactivate.Add(data.Deactivate)
		}
	}
	if g.scene["Velvet"] == nil {
		return
	}
	h.SetSwapChainClearColor(matrix.Color{.085, .094, .19, 1})
	h.Window.SetTitle("Velvet  /  The Jade Job")
	g.level = g.readLayout(stage.Entities)
	g.run = fresh(g.level)
	g.hud.init(h)
	g.band.init(h, stage.Entities)
	g.looks.init(g.scene)
	g.initSight()
	g.update(0)
	h.Updater.AddUpdate(g.update)
}
func (g *GameHost) update(delta float64) {
	k := &g.host.Window.Keyboard
	pressed := func(key hid.KeyboardKey) bool {
		if k.KeyDown(key) {
			return true
		}
		for _, tap := range k.KeyPresses() {
			if tap.Key == key {
				return true
			}
		}
		return false
	}
	if pressed(hid.KeyboardKeyM) {
		g.band.toggle()
	}
	if pressed(hid.KeyboardKeyR) {
		g.run = fresh(g.level)
	}
	if pressed(hid.KeyboardKeyP) || pressed(hid.KeyboardKeyEscape) {
		if g.state == paused {
			g.state = playing
		} else if g.state == playing {
			g.state = paused
		}
	}
	var v point
	if k.KeyHeld(hid.KeyboardKeyW) || k.KeyHeld(hid.KeyboardKeyUp) {
		v[1]--
	}
	if k.KeyHeld(hid.KeyboardKeyS) || k.KeyHeld(hid.KeyboardKeyDown) {
		v[1]++
	}
	if k.KeyHeld(hid.KeyboardKeyA) || k.KeyHeld(hid.KeyboardKeyLeft) {
		v[0]--
	}
	if k.KeyHeld(hid.KeyboardKeyD) || k.KeyHeld(hid.KeyboardKeyRight) {
		v[0]++
	}
	dt := min(scalar(delta), .12)
	if g.state == playing || g.state == ready {
		g.clock += dt
	}
	vanish := pressed(hid.KeyboardKeySpace)
	for dt > 0 {
		step := min(dt, scalar(1.0/90))
		g.tick(step, v, vanish, g.level)
		vanish = false
		dt -= step
	}
	if g.cue != "" {
		g.band.play(g.cue)
		g.cue = ""
	}
	if g.state == escaped {
		g.best = max(g.best, g.score())
	}
	w, h := scalar(g.host.Window.Width()), scalar(g.host.Window.Height())
	if w <= 0 || h <= 0 {
		return
	}
	g.hud.resize(w, h)
	g.pose(v.Length() > 0 && g.state == playing)
	g.hud.draw(g)
}
func (g *GameHost) place(name string, p point, y, yaw scalar) {
	t := &g.scene[name].Transform
	t.SetPosition(matrix.Vec3{p[0], y, p[1]})
	t.SetRotation(matrix.Vec3{0, yaw, 0})
}
func yaw(v point) scalar { return matrix.Rad2Deg(matrix.Atan2(v[0], v[1])) }
func (g *GameHost) pose(moving bool) {
	r := &g.run
	bob := scalar(.018) * matrix.Sin(g.clock*4)
	if moving {
		bob = .13 * matrix.Abs(matrix.Sin(r.walk))
	}
	g.place("Velvet", r.player, .081+bob, yaw(r.face))
	g.place("Halo", r.player, 0, 0)
	g.place("Shade0", r.player, 0, 0)
	g.looks.vanish(g.smoke > 0)
	for i, a := range r.guards {
		g.place(fmt.Sprint("Sentry", i+1), a.pos, .08+.091*matrix.Abs(matrix.Sin(a.stride)), yaw(a.dir))
		g.place(fmt.Sprint("Shade", i+1), a.pos, 0, 0)
		g.looks.alert(i, a.spotting)
		g.sight[i].update(g, i)
	}
	door := g.level.vault
	door[1] -= 3.24 * g.door
	g.scene["Vault"].Transform.SetWorldPosition(door)
	for i, p := range g.level.keys {
		p.entity.SetActive(!g.keys[i])
		p.animate(p.pos, .18*matrix.Sin(3*g.clock+scalar(i)), 30*matrix.Sin(g.clock*2))
	}
	for i, p := range g.level.rubies {
		p.entity.SetActive(!g.rubies[i])
		p.animate(p.pos, .121*matrix.Sin(3*g.clock+scalar(i)), g.clock*108)
	}
	if opal := g.level.opal; opal.entity != nil {
		if g.treasure {
			opal.entity.Transform.SetScale(matrix.Vec3{.52, .52, .52})
			opal.animate(g.player, 1.82-opal.height+.09*matrix.Sin(g.clock*4), g.clock*130)
		} else {
			opal.entity.Transform.SetScale(matrix.Vec3One())
			opal.animate(opal.pos, .10+.12*matrix.Sin(g.clock*3), g.clock*70)
		}
	}
	g.scene["Exit"].SetActive(g.treasure)
	for i := range 10 {
		n := fmt.Sprint("Glint", i+1)
		a := scalar(i)*.628319 + g.clock
		p := g.burstAt
		t := 1 - g.burst/.57
		y := .57 + 3.8*t*(1-t) + .28*matrix.Sin(a*3)
		if g.burst <= 0 {
			if g.treasure {
				p = g.level.exit
				y = .28 + .22*matrix.Sin(a*4)
			} else if g.door > .95 {
				p = g.level.opal.pos
				y = 1.39 + .6*matrix.Sin(a*3)
			} else if len(g.keys) > 0 {
				p = g.level.keys[i%len(g.keys)].pos
				y = 1 + .62*matrix.Sin(a*3)
			}
			t = .53
		}
		visible := g.door > .95 && i%2 == 0
		if g.door <= .95 && len(g.keys) > 0 {
			visible = !g.keys[i%len(g.keys)]
		}
		g.scene[n].SetActive(g.burst > 0 || visible)
		g.place(n, p.Add(point{matrix.Sin(a), matrix.Cos(a)}.Scale(t*1.38)), y, 0)
		scale := .53 + .42*matrix.Sin(a*4)
		g.scene[n].Transform.SetScale(matrix.Vec3{scale, scale, scale})
	}
}

func (p pickup) animate(pos point, bob, yaw scalar) {
	p.entity.Transform.SetWorldPosition(matrix.Vec3{pos[0], p.height + bob, pos[1]})
	p.entity.Transform.SetRotation(matrix.Vec3{0, yaw, 0})
}
