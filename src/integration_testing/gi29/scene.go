// Package gi29 drives the same opt-in integration fixture on both platforms.
// No game project or authored assets are modified.
package gi29

import (
	"kaijuengine.com/integration_testing/gi28"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

type scalar = matrix.Float
type vec = matrix.Vec3

const (
	Gem = 1 << iota
	Shutter
	Second
	Emissive
	Sun
	Sky
	Paint
	MoveLamp
	MoveGem
	Bend
	Rebuild
	NoPrimary
)
const (
	Default    = Gem | Shutter | Second | Emissive | Sun | Sky | MoveLamp | MoveGem | Bend
	N          = 8
	Directions = 32
	Width      = gi28.Width
	Height     = gi28.Height
	FovY       = gi28.FovY
	Warm       = 32
	Frames     = 120
)

type Pose struct {
	Mode              int
	Yaw, Pitch, Phase scalar
	Flags, Bounces    int
}

func Start() Pose                 { return Pose{Flags: Default, Bounces: 3} }
func (p Pose) Camera() (vec, vec) { return gi28.Camera(p.Yaw, p.Pitch) }

type Scene struct {
	base, Triangles []gi.Triangle
	Fixed           int
	Lights          gi.Lighting
}

func NewScene() *Scene {
	// Keep the E28 wall, floor and plinths. The last 16 faces form its gem.
	room := gi28.Room()
	fixed := len(room) - 16
	tris := append([]gi.Triangle{}, room[:fixed]...)
	// A warm area emitter set just in front of the back wall.
	a, b, c, e := vec{-2.53, 1.32, -2.47}, vec{.38, 1.32, -2.47}, vec{.38, 3.35, -2.47}, vec{-2.53, 3.35, -2.47}
	for _, p := range [][3]vec{{a, b, c}, {a, c, e}} {
		tris = append(tris, gi.Triangle{P: p, Albedo: vec{.36, .30, .21}})
	}
	fixed = len(tris)
	tris = append(tris, room[len(room)-16:]...)
	tris = append(tris, make([]gi.Triangle, 12)...)
	scene := &Scene{base: tris, Triangles: make([]gi.Triangle, len(tris)), Fixed: fixed}
	scene.Lights = gi.Lighting{Points: make([]gi.Light, 0, 2), Emission: make([]vec, len(tris))}
	scene.Set(Start())
	return scene
}

func (s *Scene) Set(p Pose) {
	copy(s.Triangles, s.base)
	f := p.Flags
	l := &s.Lights
	l.Points = l.Points[:0]
	clear(l.Emission)
	l.Sun, l.Sky = vec{}, vec{}
	if f&NoPrimary == 0 {
		phase := scalar(0)
		if f&MoveLamp != 0 {
			phase = p.Phase
		}
		light := gi28.Lamp(phase)
		light.Power = light.Power.Scale(.59)
		l.Points = append(l.Points, light)
	}
	if f&Second != 0 {
		l.Points = append(l.Points, gi.Light{Position: vec{2.18, 2.05, 1.22}, Power: vec{.42, 1.5, 2.65}})
	}
	if f&Emissive != 0 {
		for i := s.Fixed - 2; i < s.Fixed; i++ {
			l.Emission[i] = vec{3.8, 1.39, .35}
		}
	}
	if f&Sun != 0 {
		l.SunDirection = vec{-.45, .39, 1}
		l.Sun = vec{.42, .36, .26}
	}
	if f&Sky != 0 {
		l.Sky = vec{.19, .32, .58}
	}
	if f&Paint != 0 {
		for i := range s.Fixed {
			t := &s.Triangles[i]
			if t.P[0][0] == -3 && t.P[1][0] == -3 && t.P[2][0] == -3 {
				t.Albedo = vec{.06, .76, .29}
			}
		}
	}
	if f&Gem == 0 {
		clear(s.Triangles[s.Fixed : s.Fixed+16])
	} else {
		angle := scalar(0)
		if f&MoveGem != 0 {
			angle = p.Phase
		}
		sn, cs := matrix.Sin(angle), matrix.Cos(angle)
		center := vec{-.84 + .91*sn, 1.87 + .18*matrix.Sin(angle*2), .56 + .39*cs}
		for i := s.Fixed; i < s.Fixed+16; i++ {
			t := &s.Triangles[i]
			for j, pos := range t.P {
				v := pos.Subtract(vec{-1.23, 1.59, .34})
				t.P[j] = center.Add(vec{cs*v[0] + sn*v[2], v[1], cs*v[2] - sn*v[0]})
			}
			if f&Paint != 0 {
				t.Albedo = vec{.83, .068, .24}
			}
		}
	}
	if f&Shutter != 0 {
		phase := scalar(0)
		if f&Bend != 0 {
			phase = p.Phase
		}
		// Unfold the slats at the bottom and top at different rates. Faces
		// bend in world space and cast shadows on both the panel and room.
		edge := func(i int, top bool) vec {
			u := scalar(i) / 6
			y, w := scalar(1.18), scalar(.08)
			if top {
				y, w = 3.48, 0
			}
			spread := 1.65 + 1.06*matrix.Sin(phase+w)
			z := -2.18 + scalar(i%2)*(.28-.05*spread) + w*matrix.Cos(phase+4*u)
			return vec{-2.62 + u*spread, y, z}
		}
		for i := 0; i < 6; i++ {
			a, b, c, d := edge(i, false), edge(i+1, false), edge(i+1, true), edge(i, true)
			for j, q := range [][3]vec{{a, b, c}, {a, c, d}} {
				s.Triangles[s.Fixed+16+i*2+j] = gi.Triangle{P: q, Albedo: vec{.14, .28, .31}}
			}
		}
	}
}

// World holds at most one solver. Switching controls happens during warm-up.
type World struct {
	*Scene
	Solver  *gi.Dynamic
	rebuild bool
}

func NewWorld() (*World, error) {
	s := NewScene()
	solver, err := gi.NewDynamic(s.Triangles, s.Fixed, N, Directions, false)
	if err != nil {
		return nil, err
	}
	return &World{Scene: s, Solver: solver}, nil
}
func (w *World) Step(p Pose) ([]gi.Sample, bool, error) {
	w.Set(p)
	if full := p.Flags&Rebuild != 0; full != w.rebuild {
		solver, err := gi.NewDynamic(w.Triangles, w.Fixed, N, Directions, full)
		if err != nil {
			return nil, false, err
		}
		w.Solver, w.rebuild = solver, full
	}
	orders := p.Bounces
	if p.Mode == 1 {
		orders = 0
	}
	samples, dirty, err := w.Solver.Update(w.Triangles, w.Lights, orders)
	if err == nil && orders != 0 {
		samples = w.Solver.Filtered()
	}
	return samples, dirty, err
}
