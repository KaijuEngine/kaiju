// Package physics2d implements fixed-step XY body motion over authored outlines.
// The zero World is ready for use. All mutations belong on the simulation thread.
package physics2d

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

type Contour struct {
	Points []matrix.Vec2
	Closed bool
}

type Settings struct {
	Kind                                      string
	Layer, Mask                               uint32
	Trigger, OneWay                           bool
	GravityScale, Mass, Friction, Restitution matrix.Float
	Velocity                                  matrix.Vec2
}

func DefaultSettings() Settings {
	return Settings{Kind: "static", Layer: 1, Mask: ^uint32(0), GravityScale: 1, Mass: 1, Friction: .3}
}

func finite(v matrix.Float) bool { return !matrix.IsNaN(v) && !matrix.IsInf(v, 0) }
func valid(v matrix.Vec2) bool   { return finite(v[0]) && finite(v[1]) }
func (s Settings) Validate() error {
	switch s.Kind {
	case "", "static", "kinematic", "dynamic":
	default:
		return fmt.Errorf("invalid 2D body kind %q", s.Kind)
	}
	if s.Layer == 0 {
		return errors.New("2D body needs at least one collision layer bit")
	}
	if !valid(s.Velocity) || !finite(s.GravityScale) || !finite(s.Mass) || s.Mass < 0 || s.Kind == "dynamic" && s.Mass <= 0 {
		return errors.New("2D body needs finite velocity, gravity scale and positive dynamic mass")
	}
	if !finite(s.Friction) || s.Friction < 0 || !(s.Restitution >= 0 && s.Restitution <= 1) {
		return errors.New("friction must be nonnegative and restitution between zero and one")
	}
	if s.OneWay && (s.Trigger || s.Kind == "dynamic") {
		return errors.New("one-way surfaces require a solid static or kinematic body")
	}
	return nil
}

type Contact struct {
	Other   string      `json:"other"`
	Point   matrix.Vec2 `json:"point"`
	Normal  matrix.Vec2 `json:"normal"`
	Trigger bool        `json:"trigger"`
}

type Body struct {
	ID string
	Settings
	Position              matrix.Vec2
	Enabled               bool
	BeforeStep, AfterStep func()
	previous              matrix.Vec2
	contacts              []Contact
	shapes                []shape
	bounds                box
	boundary              bool
}

func (b *Body) Contacts() []Contact { return slices.Clone(b.contacts) }
func (b *Body) ContourCount() int   { return len(b.shapes) }
func (b *Body) Grounded() bool {
	for _, c := range b.contacts {
		if !c.Trigger && c.Normal[1] > .5 {
			return true
		}
	}
	return false
}

type Stats struct {
	Bodies   int    `json:"bodies"`
	Contacts int    `json:"contacts"`
	Triggers int    `json:"triggers"`
	Ticks    uint64 `json:"ticks"`
	Pairs    int    `json:"pairs"`
	Substeps int    `json:"substeps"`
}

type World struct {
	bodies        []*Body
	byID          map[string]*Body
	stats         Stats
	gravity       matrix.Vec2
	customGravity bool
}

func (w *World) Stats() Stats         { out := w.stats; out.Bodies = len(w.bodies); return out }
func (w *World) Active() bool         { return len(w.bodies) > 0 }
func (w *World) Body(id string) *Body { return w.byID[id] }
func (w *World) Clear()               { *w = World{} }
func (w *World) Gravity() matrix.Vec2 {
	if w.customGravity {
		return w.gravity
	}
	return matrix.Vec2{0, -9.81}
}
func (w *World) SetGravity(v matrix.Vec2) {
	if valid(v) {
		w.gravity = v
		w.customGravity = true
	}
}
func (w *World) Add(id string, s Settings, contours []Contour) (*Body, error) {
	if id == "" || w.byID[id] != nil {
		return nil, fmt.Errorf("missing or duplicate 2D body ID %q", id)
	}
	if s.Kind == "" {
		s.Kind = "static"
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	b := &Body{ID: id, Settings: s, Enabled: true}
	if err := b.Replace(contours); err != nil {
		return nil, err
	}
	if w.byID == nil {
		w.byID = make(map[string]*Body)
	}
	w.byID[id] = b
	i, _ := slices.BinarySearchFunc(w.bodies, id, func(b *Body, id string) int { return cmp.Compare(b.ID, id) })
	w.bodies = slices.Insert(w.bodies, i, b)
	return b, nil
}
func (w *World) Remove(id string) {
	b := w.byID[id]
	if b == nil {
		return
	}
	delete(w.byID, id)
	i := slices.Index(w.bodies, b)
	w.bodies = slices.Delete(w.bodies, i, i+1)
	for _, other := range w.bodies {
		other.contacts = slices.DeleteFunc(other.contacts, func(c Contact) bool { return c.Other == id })
	}
}
