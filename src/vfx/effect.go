// Package vfx compiles effect assets into immutable plans shared by pooled players.
// It has no dependency on the host, graphics device or editor.
package vfx

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"kaijuengine.com/matrix"
)

//go:embed campfire.vfx
var campfire []byte

func Campfire() (*Plan, error) { return Parse(campfire) }

const (
	Version      = 1
	MaxParticles = 1 << 20
	maxLayers    = 128
	samples      = 256
)

type Effect struct {
	Version int         `json:"version"`
	Name    string      `json:"name"`
	Seed    uint64      `json:"seed"`
	Wind    matrix.Vec3 `json:"wind"`
	Layers  []Layer     `json:"layers"`
}

// All times are seconds. Radius is measured in the horizontal XZ plane.
// Curves use evenly spaced keys over normalized age.
type Layer struct {
	Name         string       `json:"name"`
	Capacity     int          `json:"capacity"`
	Rate         matrix.Float `json:"rate"`
	Lifetime     matrix.Vec2  `json:"lifetime"`
	Offset       matrix.Vec3  `json:"offset"`
	Radius       matrix.Float `json:"radius"`
	Velocity     matrix.Vec3  `json:"velocity"`
	Spread       matrix.Vec3  `json:"spread"`
	Acceleration matrix.Vec3  `json:"acceleration"`
	WindResponse matrix.Float `json:"windResponse"`
	Emission     Emission     `json:"emission,omitzero"`
	Motion       []Motion     `json:"motion,omitempty"`
	Appearance   Appearance   `json:"appearance"`
}

type Appearance struct {
	Shape        string         `json:"shape"`
	Blend        string         `json:"blend,omitempty"`
	SoftDistance matrix.Float   `json:"softDistance,omitempty"`
	Texture      string         `json:"texture,omitempty"`
	Flipbook     Flipbook       `json:"flipbook,omitzero"`
	Size         []matrix.Float `json:"size"`
	Aspect       matrix.Float   `json:"aspect,omitempty"`
	Color        []string       `json:"color"`
	Opacity      []matrix.Float `json:"opacity,omitempty"`
	Emission     matrix.Float   `json:"emission,omitempty"`
}

// Flipbook plays a row-major sprite sheet once over each particle's lifetime.
type Flipbook struct {
	Columns int `json:"columns"`
	Rows    int `json:"rows"`
}

// Render mode occupies the existing Shape lane, an exact 24-bit integer
// even in float32. Keep in sync with vfx.vert. No per-frame packing.
const (
	glowShape = iota
	flameShape
	smokeShape
	sparkShape
	sigilShape
	orbShape
	spriteShape
	arcShape
	shardShape
	shockwaveShape
)

func (a Appearance) renderMode() (matrix.Float, error) {
	if a.Blend != "" && a.Blend != "weighted" && a.Blend != "additive" {
		return 0, fmt.Errorf("unknown appearance.blend %q", a.Blend)
	}
	var mode int
	switch a.Shape {
	case "glow":
		mode = glowShape
	case "flame":
		mode = flameShape
	case "smoke":
		mode = smokeShape
	case "spark":
		mode = sparkShape
	case "sigil":
		mode = sigilShape
	case "orb":
		mode = orbShape
	case "arc":
		mode = arcShape
	case "shard":
		mode = shardShape
	case "shockwave":
		mode = shockwaveShape
	case "sprite":
		if a.Texture == "" {
			return 0, fmt.Errorf("appearance.shape sprite requires a texture")
		}
		mode = spriteShape
	default:
		return 0, fmt.Errorf("unknown appearance.shape %q", a.Shape)
	}
	if a.Texture != "" {
		mode |= 1 << 4
	}
	if d := a.SoftDistance; d != 0 {
		if !(d >= 0.0001 && d <= 1000) {
			return 0, fmt.Errorf("appearance.softDistance must be zero or in [0.0001,1000]")
		}
		// 20 steps per octave, relative quantization error below 1.8%.
		mode |= int(matrix.Round(matrix.Log2(d)*20+280)) << 5
	}
	if f := a.Flipbook; f != (Flipbook{}) {
		if a.Texture == "" || f.Columns < 1 || f.Columns > 32 || f.Rows < 1 || f.Rows > 32 {
			return 0, fmt.Errorf("appearance.flipbook requires a texture and 1..32 columns and rows")
		}
		mode |= (f.Columns-1)<<14 | (f.Rows-1)<<19
	}
	return matrix.Float(mode), nil
}

type sample struct {
	color         matrix.Color
	width, height matrix.Float
}

type layerPlan struct {
	name, texture                          string
	additive                               bool
	capacity                               int
	rate                                   float64
	lifetime                               matrix.Vec2
	offset, velocity, spread, acceleration matrix.Vec3
	radius, windResponse, aspect, shape    matrix.Float
	seed                                   uint64
	emission                               emissionPlan
	motion                                 []motionPlan
	curve                                  [samples]sample
}

// Plan owns its baked curves and never retains the author's slices.
type Plan struct {
	name     string
	layers   []layerPlan
	wind     matrix.Vec3
	capacity int
}

func (p *Plan) Name() string           { return p.name }
func (p *Plan) Layers() int            { return len(p.layers) }
func (p *Plan) LayerName(i int) string { return p.layers[i].name }
func (p *Plan) Texture(i int) string   { return p.layers[i].texture }
func (p *Plan) Additive(i int) bool    { return p.layers[i].additive }

// FullQuad selects the four-vertex mesh for rectangular artwork and tiny
// streaks. Other shapes can trim the transparent corners of the quad.
func (p *Plan) FullQuad(i int) bool {
	shape := int(p.layers[i].shape) & 15
	return shape == spriteShape || shape == sparkShape || shape == arcShape
}

func (p *Plan) Shard(i int) bool  { return int(p.layers[i].shape)&15 == shardShape }
func (p *Plan) Capacity() int     { return p.capacity }
func (p *Plan) Wind() matrix.Vec3 { return p.wind }

func Parse(data []byte) (*Plan, error) {
	var e Effect
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&e); err != nil {
		return nil, fmt.Errorf("vfx: %w", err)
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("vfx: trailing data")
	}
	return Compile(e)
}

func validVector(v matrix.Vec3) bool { return !v.IsNaN() && !v.IsInf(0) }
func finite(n matrix.Float) bool     { return !matrix.IsNaN(n) && !matrix.IsInf(n, 0) }

func Compile(e Effect) (*Plan, error) {
	if e.Version != Version {
		return nil, fmt.Errorf("vfx: unsupported version %d (expected %d)", e.Version, Version)
	}
	if strings.TrimSpace(e.Name) == "" || len(e.Layers) == 0 || len(e.Layers) > maxLayers || !validVector(e.Wind) {
		return nil, fmt.Errorf("vfx: expected a name, finite wind and 1..%d layers", maxLayers)
	}
	p := &Plan{name: e.Name, wind: e.Wind, layers: make([]layerPlan, len(e.Layers))}
	names := make(map[string]bool, len(e.Layers))
	for i, l := range e.Layers {
		if strings.TrimSpace(l.Name) == "" || names[l.Name] {
			return nil, fmt.Errorf("vfx: layers[%d] needs a unique name", i)
		}
		names[l.Name] = true
		if l.Capacity < 1 || l.Capacity > MaxParticles-p.capacity {
			return nil, fmt.Errorf("vfx: layer %q invalid capacity (effect limit %d)", l.Name, MaxParticles)
		}
		if err := p.layers[i].compile(l, e.Seed); err != nil {
			return nil, fmt.Errorf("vfx: layer %q: %w", l.Name, err)
		}
		p.capacity += l.Capacity
	}
	return p, nil
}

func (p *layerPlan) compile(l Layer, seed uint64) error {
	if !(l.Lifetime[0] > 0 && l.Lifetime[1] >= l.Lifetime[0] && l.Lifetime[1] <= 3600) {
		return fmt.Errorf("lifetime must be an ordered pair in (0,3600]")
	}
	emission, err := compileEmission(l)
	if err != nil {
		return err
	}
	motion, err := compileMotion(l.Motion)
	if err != nil {
		return err
	}
	if !validVector(l.Velocity) || !validVector(l.Spread) || !validVector(l.Offset) || !validVector(l.Acceleration) || !finite(l.WindResponse) || !finite(l.Radius) || l.Radius < 0 || min(l.Spread[0], l.Spread[1], l.Spread[2]) < 0 {
		return fmt.Errorf("invalid motion, radius or spread")
	}
	// Stable independent random streams when unrelated layers move in the file.
	for i := 0; i < len(l.Name); i++ {
		seed = (seed ^ uint64(l.Name[i])) * 1099511628211
	}
	a := l.Appearance
	*p = layerPlan{
		name: l.Name, capacity: l.Capacity, rate: float64(l.Rate), lifetime: l.Lifetime,
		offset: l.Offset, radius: l.Radius, velocity: l.Velocity, spread: l.Spread,
		acceleration: l.Acceleration, windResponse: l.WindResponse,
		texture: a.Texture, aspect: a.Aspect, seed: seed,
		emission: emission, motion: motion,
	}
	p.additive = a.Blend == "additive"
	if p.shape, err = a.renderMode(); err != nil {
		return err
	}
	if a.Texture != "" && (strings.ContainsAny(a.Texture, "/\\:") || a.Texture == ".." || a.Texture == ".") {
		return fmt.Errorf("texture must be a project content ID")
	}
	if !finite(a.Aspect) || a.Aspect < 0 || !finite(a.Emission) || a.Emission < 0 {
		return fmt.Errorf("invalid aspect or emission")
	}
	if p.aspect == 0 {
		p.aspect = 1
	}
	if a.Emission == 0 {
		a.Emission = 1
	}
	if len(a.Opacity) == 0 {
		a.Opacity = []matrix.Float{1}
	}
	if len(a.Size) == 0 || len(a.Color) == 0 || max(len(a.Color), len(a.Size), len(a.Opacity)) > samples {
		return fmt.Errorf("size, color and opacity need 1..%d keys", samples)
	}
	for _, s := range a.Size {
		if !finite(s) || s < 0 {
			return fmt.Errorf("invalid size key")
		}
	}
	for _, s := range a.Opacity {
		if !(s >= 0 && s <= 1) {
			return fmt.Errorf("invalid opacity key")
		}
	}
	colors := make([]matrix.Color, len(a.Color))
	for i, key := range a.Color {
		if len(key) != 7 || key[0] != '#' {
			return fmt.Errorf("expected #RRGGBB at color[%d]", i)
		}
		rgb, err := strconv.ParseUint(key[1:], 16, 24)
		if err != nil {
			return fmt.Errorf("invalid color[%d]: %w", i, err)
		}
		colors[i] = matrix.ColorFromColor8(matrix.Color8{byte(rgb >> 16), byte(rgb >> 8), byte(rgb), 255})
	}
	for i := range p.curve {
		t := matrix.Float(i) / (samples - 1)
		lo, hi, f := segment(len(colors), t)
		c := matrix.Color{}
		for k := range 3 {
			c[k] = float32(matrix.Lerp(matrix.Float(colors[lo][k]), matrix.Float(colors[hi][k]), f) * a.Emission)
		}
		c[3] = float32(scalar(a.Opacity, t))
		width := scalar(a.Size, t)
		p.curve[i] = sample{color: c, width: width, height: width * p.aspect}
	}
	return nil
}

func segment(n int, t matrix.Float) (int, int, matrix.Float) {
	x := t * matrix.Float(n-1)
	i := int(x)
	return i, min(i+1, n-1), x - matrix.Float(i)
}
func scalar(keys []matrix.Float, t matrix.Float) matrix.Float {
	i, j, f := segment(len(keys), t)
	return matrix.Lerp(keys[i], keys[j], f)
}
