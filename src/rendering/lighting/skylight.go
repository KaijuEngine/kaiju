package lighting

import (
	"errors"
	"fmt"
	"math"

	"kaijuengine.com/matrix"
)

// Skylight describes the two world-space visibility cascades. Distances are metres.
type Skylight struct {
	Mode           string      `json:"mode"`
	Color          matrix.Vec3 `json:"color"`
	Intensity      float32     `json:"intensity"`
	Strength       float32     `json:"strength"`
	Distance       float32     `json:"distance"`
	Resolution     int         `json:"resolution"`
	Indoor         float32     `json:"indoor"`
	Outdoor        float32     `json:"outdoor"`
	Transmission   float32     `json:"transmission"`
	Interval       int         `json:"interval"`
	ScreenRadius   float32     `json:"screenRadius"`
	ScreenStrength float32     `json:"screenStrength"`
	Debug          string      `json:"debug"`
}

func SkyPreset(name string) Skylight {
	s := Skylight{Mode: "dynamic", Color: matrix.Vec3One(), Intensity: 1, Strength: .85, Distance: 24, Resolution: 32, Indoor: .18, Outdoor: 1, Transmission: .72, Interval: 1, ScreenRadius: 1.2, ScreenStrength: .9, Debug: "off"}
	switch name {
	case "performance":
		s.Resolution, s.Distance, s.Interval, s.ScreenStrength = 16, 16, 4, 0
	case "ultra":
		s.Resolution, s.Distance = 48, 32
	case "off", "2d":
		s.Mode = "off"
	}
	return s
}
func (s Skylight) Active() bool { return s.Mode != "" && s.Mode != "off" }
func (s Skylight) Cells() int   { return 2 * s.Resolution * s.Resolution * s.Resolution }
func (s Skylight) SlotBytes() int {
	if !s.Active() {
		return 0
	}
	if s.Mode == "baked" {
		return 64 + 4*s.Cells()
	}
	return (8 * s.Cells()) + 64
}
func (s Skylight) Validate() error {
	if s == (Skylight{}) {
		return nil
	}
	switch s.Mode {
	case "off", "dynamic", "static", "baked":
	default:
		return errors.New("skylight mode must be off, dynamic, static or baked")
	}
	switch s.Debug {
	case "off", "sky_visibility", "bent_normals", "occlusion":
	default:
		return errors.New("unknown skylight debug view")
	}
	if s.Resolution < 16 || s.Resolution > 48 || s.Resolution%8 != 0 || s.Interval < 1 || s.Interval > 120 {
		return errors.New("use resolution 16, 24, 32, 40 or 48 and interval 1 to 120")
	}
	for _, x := range []struct {
		key       string
		v, lo, hi float32
	}{
		{"distance", s.Distance, 2, 128}, {"intensity", s.Intensity, 0, 16}, {"strength", s.Strength, 0, 1}, {"indoor", s.Indoor, 0, 2}, {"outdoor", s.Outdoor, 0, 2}, {"transmission", s.Transmission, 0, 1}, {"screenRadius", s.ScreenRadius, 0, 10}, {"screenStrength", s.ScreenStrength, 0, 2},
		{"red", float32(s.Color[0]), 0, 4}, {"green", float32(s.Color[1]), 0, 4}, {"blue", float32(s.Color[2]), 0, 4},
	} {
		if !(x.v >= x.lo && x.v <= x.hi) {
			return fmt.Errorf("%s must be %g to %g", x.key, x.lo, x.hi)
		}
	}
	return nil
}

// Bake is immutable and shared by project snapshots. Each probe holds a packed
// first moment of unblocked skylight and a sky visibility fraction.
type Bake struct {
	Center                 matrix.Vec3
	Resolution             int
	Distance, Transmission float32
	Probes                 []byte
}

func (b *Bake) Matches(s Skylight) bool {
	return b != nil && b.Distance == s.Distance && b.Resolution == s.Resolution && b.Transmission == s.Transmission && len(b.Probes) == 4*s.Cells()
}
func (c Config) BakeFor(stage, platform string) *Bake {
	if b := c.Bakes[stage+"@"+platform]; b != nil {
		return b
	}
	return c.Bakes[stage+"@"]
}
func (c Config) WithBake(stage, platform string, b *Bake) Config {
	id := stage + "@" + platform
	m := make(map[string]*Bake, len(c.Bakes)+1)
	for k, v := range c.Bakes {
		if k != id {
			m[k] = v
		}
	}
	if b != nil {
		m[id] = b
	}
	if len(m) == 0 {
		m = nil
	}
	c.Bakes = m
	return c
}
func (b *Bake) valid() bool {
	if b == nil || b.Center.IsNaN() || b.Center.IsInf(0) {
		return false
	}
	s := SkyPreset("balanced")
	s.Distance, s.Resolution, s.Transmission = b.Distance, b.Resolution, b.Transmission
	return s.Validate() == nil && b.Matches(s)
}

type Grid struct {
	Origin matrix.Vec3
	Cell   float32
	N      int
}

func (s Skylight) Grid(center matrix.Vec3, level int) Grid {
	cell := s.Distance / float32(s.Resolution)
	if level == 1 {
		cell *= 4
	}
	g := Grid{N: s.Resolution, Cell: cell}
	for i, v := range center {
		g.Origin[i] = (matrix.Float(math.Floor(float64(v/matrix.Float(cell)/4+.5)))*4 - matrix.Float(g.N)/2) * matrix.Float(cell)
	}
	return g
}
func (g Grid) End() matrix.Vec3 {
	return g.Origin.Add(matrix.Vec3One().Scale(matrix.Float(g.Cell) * matrix.Float(g.N)))
}
