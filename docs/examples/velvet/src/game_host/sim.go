package game_host

import (
	"kaijuengine.com/engine"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	"kaijuengine.com/matrix"
)

type point = matrix.Vec2
type scalar = matrix.Float
type pickup struct {
	pos            point
	height, radius scalar
	entity         *engine.Entity
}
type layout struct {
	spawn, exit  point
	vault        matrix.Vec3
	guards       [2]patrol
	walls        []gameplay.Box
	hasDoor      bool
	keys, rubies []pickup
	opal         pickup
}

func location(e *engine.Entity) point {
	v := e.Transform.WorldPosition()
	return point{v[0], v[2]}
}

func (g *GameHost) readLayout(entities []*engine.Entity) layout {
	l := layout{spawn: location(g.scene["Velvet"]), exit: location(g.scene["Exit"]), vault: g.scene["Vault"].Transform.WorldPosition()}
	var door gameplay.Box
	for _, e := range entities {
		if c, ok := engine.GetComponent[gameplay.Cover](e); ok {
			box := c.Box(&e.Transform)
			if e == g.scene["Vault"] {
				door = box
				l.hasDoor = true
			} else {
				l.walls = append(l.walls, box)
			}
		}
		if item, ok := engine.GetComponent[gameplay.Pickup](e); ok {
			p := pickup{location(e), e.Transform.WorldPosition()[1], scalar(item.Radius), e}
			switch item.Kind {
			case "ruby":
				l.rubies = append(l.rubies, p)
			case "key":
				l.keys = append(l.keys, p)
			case "opal":
				l.opal = p
			}
		}
	}
	if l.hasDoor {
		l.walls = append(l.walls, door)
	}
	for i, name := range []string{"Sentry1", "Sentry2"} {
		e := g.scene[name]
		a := patrol{pos: location(e), dir: point{0, 1}, route: gameplay.Route(e)}
		if settings, ok := engine.GetComponent[gameplay.Patrol](e); ok {
			a.settings = *settings
		}
		if len(a.route) > 0 && a.route[0].Position != a.pos {
			a.dir = a.route[0].Position.Subtract(a.pos).Normal()
		}
		l.guards[i] = a
	}
	return l
}

type patrol struct {
	settings     gameplay.Patrol
	spotting     bool
	pos, dir     point
	route        []gameplay.Stop
	next         int
	wait, stride scalar
}

func (g *patrol) advance(dt, speed scalar) {
	if len(g.route) == 0 {
		return
	}
	stop := g.route[g.next]
	delta := stop.Position.Subtract(g.pos)
	desired := g.dir
	if delta.Length() > 0 {
		desired = delta.Normal()
	}
	// Turn visibly before crossing the next aisle.
	if g.wait > 0 {
		g.wait = max(0, g.wait-dt)
		turn := matrix.Atan2(desired[0], desired[1]) - matrix.Atan2(g.dir[0], g.dir[1])
		angle := matrix.Atan2(g.dir[0], g.dir[1]) + matrix.Clamp(matrix.Atan2(matrix.Sin(turn), matrix.Cos(turn)), -dt*4, dt*4)
		g.dir = point{matrix.Sin(angle), matrix.Cos(angle)}
		return
	}
	g.dir = desired
	g.stride += dt * speed * 5
	if delta.Length() <= dt*speed {
		g.pos = stop.Position
		g.next = (g.next + 1) % len(g.route)
		g.wait = stop.Wait
	} else {
		g.pos = g.pos.Add(g.dir.Scale(dt * speed))
	}
}

type phase int

const (
	ready phase = iota
	playing
	paused
	caught
	escaped
)

type run struct {
	state                                       phase
	player, face                                point
	guards                                      [2]patrol
	keys, rubies                                []bool
	walls                                       []gameplay.Box
	hasDoor                                     bool
	treasure                                    bool
	elapsed, walk, door, alarm, smoke, cooldown scalar
	uses                                        int
	burstAt                                     point
	burst                                       scalar
	cue                                         string
}

func fresh(l layout) run {
	return run{player: l.spawn, face: point{0, 1}, guards: l.guards, walls: l.walls, hasDoor: l.hasDoor, keys: make([]bool, len(l.keys)), rubies: make([]bool, len(l.rubies))}
}
func (r *run) solid() []gameplay.Box {
	if r.hasDoor && r.door >= .97 {
		return r.walls[:len(r.walls)-1]
	}
	return r.walls
}
func (r *run) move(v point) {
	for i := range 2 {
		p := r.player
		p[i] += v[i]
		hit := false
		walls := r.solid()
		for j := range walls {
			if walls[j].Contains(p, .31) {
				hit = true
				break
			}
		}
		if !hit {
			r.player = p
		}
	}
}

func (r *run) effect(name string) {
	r.cue = name
	r.burstAt = r.player
	r.burst = .57
}
func (r *run) tick(dt scalar, dir point, vanish bool, level layout) {
	if r.state == ready && (dir.Length() > 0 || vanish) {
		r.state = playing
	}
	if r.state != playing {
		return
	}
	r.elapsed += dt
	r.cooldown = max(0, r.cooldown-dt)
	r.smoke = max(0, r.smoke-dt)
	r.burst = max(0, r.burst-dt)
	if vanish && r.cooldown == 0 {
		r.smoke = 1.25
		r.cooldown = 5
		r.uses++
		r.effect("smoke")
	}
	speed := scalar(4.4)
	if r.smoke > 0 {
		speed = 6.25
	}
	if dir.Length() > 0 {
		r.face = dir.Normal()
		r.walk += dt * speed * 3.6
		r.move(r.face.Scale(dt * speed))
	}
	seen := false
	for i := range r.guards {
		g := &r.guards[i]
		pace := max(0, scalar(g.settings.Speed))
		if r.treasure {
			pace *= 1.28
		}
		g.advance(dt, pace)
		g.spotting = r.smoke == 0 && g.settings.Sees(g.pos, g.dir, r.player, r.solid())
		if g.spotting {
			seen = true
		}
	}
	if seen {
		if r.alarm == 0 {
			r.cue = "alert"
		}
		r.alarm += dt * 1.35
	} else {
		r.alarm = max(0, r.alarm-dt*1.9)
	}
	if r.alarm >= 1 {
		r.alarm = 1
		r.state = caught
		r.cue = "caught"
		return
	}
	for i, p := range level.keys {
		if !r.keys[i] && p.pos.Subtract(r.player).Length() < p.radius {
			r.keys[i] = true
			r.effect("key")
		}
	}
	for i, p := range level.rubies {
		if !r.rubies[i] && p.pos.Subtract(r.player).Length() < p.radius {
			r.rubies[i] = true
			r.effect("ruby")
		}
	}
	if count(r.keys) == len(r.keys) {
		r.door = min(1, r.door+dt*1.38)
	}
	if !r.treasure && r.door >= .97 && r.player.Subtract(level.opal.pos).Length() < level.opal.radius {
		r.treasure = true
		r.effect("opal")
	}
	if r.treasure && r.player[1] > level.exit[1]-.57 && matrix.Abs(r.player[0]-level.exit[0]) < 1.48 {
		r.state = escaped
		r.cue = "won"
	}
}
func count(found []bool) int {
	n := 0
	for _, v := range found {
		if v {
			n++
		}
	}
	return n
}
func (r *run) score() int {
	return 1000 + count(r.rubies)*250 + max(0, 600-int(r.elapsed*10)) + max(0, 300-r.uses*100)
}
