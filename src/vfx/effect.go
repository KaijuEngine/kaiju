// Package vfx compiles effect assets into immutable plans shared by pooled players.
// It has no dependency on the host, graphics device or editor.
package vfx

import (
	"bytes"
	_ "embed"
	"strconv"
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

//go:embed campfire.vfx
var campfire []byte

func Campfire() (*Plan, error) { return Parse(campfire) }

// CampfireSource returns an editable copy with the original recipe references.
func CampfireSource() []byte { return bytes.Clone(campfire) }

const (
	Version      = 1
	MaxParticles = 4 << 20
	maxLayers    = 128
	samples      = 256
)

type Effect struct {
	Version int         `json:"version"`
	Name    string      `json:"name"`
	Seed    uint64      `json:"seed"`
	Wind    matrix.Vec3 `json:"wind"`
	// Markers are named times in seconds, resolved when the effect is compiled.
	Markers    map[string]matrix.Float `json:"markers,omitempty"`
	Parameters []Parameter             `json:"parameters,omitempty"`
	Layers     []Layer                 `json:"layers"`
}

// Layer timing uses seconds. Radius controls round shapes and box half extent.
// Curves use normalized age and default to evenly spaced linear keys.
type Layer struct {
	Name             string       `json:"name"`
	Group            string       `json:"group,omitempty"`
	Locked           bool         `json:"locked,omitempty"`
	Bindings         []Binding    `json:"bindings,omitempty"`
	Attach           string       `json:"attach,omitempty"`
	Aim              string       `json:"aim,omitempty"`
	Space            string       `json:"space,omitempty"`
	InheritTransform bool         `json:"inheritTransform,omitempty"`
	InheritVelocity  matrix.Float `json:"inheritVelocity,omitempty"`
	RatePerUnit      matrix.Float `json:"ratePerUnit,omitempty"`
	Collision        Collision    `json:"collision,omitzero"`
	Events           []Event      `json:"events,omitempty"`
	EventBudget      int          `json:"eventBudget,omitempty"`
	Capacity         int          `json:"capacity"`
	QualityPriority  string       `json:"qualityPriority,omitempty"`
	Rate             matrix.Float `json:"rate"`
	Lifetime         matrix.Vec2  `json:"lifetime"`
	Offset           matrix.Vec3  `json:"offset"`
	Radius           matrix.Float `json:"radius"`
	Velocity         matrix.Vec3  `json:"velocity"`
	Spread           matrix.Vec3  `json:"spread"`
	Acceleration     matrix.Vec3  `json:"acceleration"`
	WindResponse     matrix.Float `json:"windResponse"`
	Emission         Emission     `json:"emission,omitzero"`
	Motion           []Motion     `json:"motion,omitempty"`
	Appearance       Appearance   `json:"appearance"`
}

type Appearance struct {
	Shape        string         `json:"shape"`
	Cinematic    Cinematic      `json:"cinematic,omitzero"`
	Blend        string         `json:"blend,omitempty"`
	SoftDistance matrix.Float   `json:"softDistance,omitempty"`
	Texture      string         `json:"texture,omitempty"`
	Mesh         string         `json:"mesh,omitempty"` // project mesh ID, or the built-in gem when empty
	Flipbook     Flipbook       `json:"flipbook,omitzero"`
	Size         []matrix.Float `json:"size"`
	Aspect       matrix.Float   `json:"aspect,omitempty"`
	Color        []string       `json:"color"`
	Opacity      []matrix.Float `json:"opacity,omitempty"`
	SizeKeys     []CurveKey     `json:"sizeKeys,omitempty"`
	ColorKeys    []CurveKey     `json:"colorKeys,omitempty"`
	OpacityKeys  []CurveKey     `json:"opacityKeys,omitempty"`
	SizeRange    matrix.Vec2    `json:"sizeRange,omitzero"`
	OpacityRange matrix.Vec2    `json:"opacityRange,omitzero"`
	Emission     matrix.Float   `json:"emission,omitempty"`
	Target       matrix.Vec3    `json:"target,omitzero"`    // beam endpoint relative to the emitter plus layer offset
	Turns        matrix.Float   `json:"turns,omitempty"`    // signed revolutions along a coiled beam
	Coil         matrix.Float   `json:"coil,omitempty"`     // beam helix radius
	Segments     int            `json:"segments,omitempty"` // beam subdivisions or ribbon history in ticks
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
	beamShape
	ribbonShape
	meshShape
	decalShape
	distortionShape
	lightShape
)

func (a Appearance) renderMode() (matrix.Float, error) {
	if a.Blend != "" && a.Blend != "weighted" && a.Blend != "additive" {
		return 0, localization.Errorf("unknown appearance.blend %q", a.Blend)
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
	case "beam":
		mode = beamShape
	case "ribbon":
		mode = ribbonShape
	case "mesh":
		mode = meshShape
	case "decal":
		mode = decalShape
	case "distortion":
		mode = distortionShape
	case "light":
		if a.Texture != "" || a.SoftDistance != 0 {
			return 0, localization.Errorf("light layers cannot sample textures or depth")
		}
		mode = lightShape
	case "sprite":
		if a.Texture == "" {
			return 0, localization.Errorf("appearance.shape sprite requires a texture")
		}
		mode = spriteShape
	default:
		return 0, localization.Errorf("unknown appearance.shape %q", a.Shape)
	}
	if a.Texture != "" {
		mode |= 1 << 4
	} else if a.Blend != "additive" && mode <= sparkShape {
		// Untextured billboards have no flipbook. Reuse its low bit to
		// select an opacity-bounded footprint in the shared vertex shader.
		// Additive materials have no alpha cutoff, even with a dim mask.
		mode |= 1 << 14
	}
	if d := a.SoftDistance; d != 0 {
		if !(d >= 0.0001 && d <= 1000) {
			return 0, localization.Errorf("appearance.softDistance must be zero or in [0.0001,1000]")
		}
		// 20 steps per octave, relative quantization error below 1.8%.
		mode |= int(matrix.Round(matrix.Log2(d)*20+280)) << 5
	}
	if f := a.Flipbook; f != (Flipbook{}) {
		if a.Texture == "" || f.Columns < 1 || f.Columns > 32 || f.Rows < 1 || f.Rows > 32 {
			return 0, localization.Errorf("appearance.flipbook requires a texture and 1..32 columns and rows")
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
	name, texture, mesh                    string
	qualityPriority                        string
	additive                               bool
	capacity                               int
	rate                                   float64
	lifetime                               matrix.Vec2
	offset, velocity, spread, acceleration matrix.Vec3
	radius, windResponse, aspect, shape    matrix.Float
	seed                                   uint64
	emission                               emissionPlan
	motion                                 []motionPlan
	strip                                  stripPlan
	spatial                                *spatialPlan
	events                                 *eventPlan
	curve                                  *[samples]sample
	variation                              *styleVariation
	bindings                               *bindingPlan
	cinematic                              *Cinematic
}

// Plan owns its baked curves and never retains the author's slices.
type Plan struct {
	parameters     []Parameter
	parameterIndex map[string]int
	velocityScale  map[string]matrix.Float // peak speed multiplier for a bound velocity
	triggers       map[string][]route
	order          []int
	anchors        []string
	renderCapacity int
	name           string
	seed           uint64
	layers         []layerPlan
	wind           matrix.Vec3
	capacity       int
	spatialInputs  bool
}

func (p *Plan) Name() string            { return p.name }
func (p *Plan) Layers() int             { return len(p.layers) }
func (p *Plan) LayerName(i int) string  { return p.layers[i].name }
func (p *Plan) LayerCapacity(i int) int { return p.layers[i].capacity }
func (p *Plan) Texture(i int) string    { return p.layers[i].texture }
func (p *Plan) Mesh(i int) string       { return p.layers[i].mesh }
func (p *Plan) MeshParticle(i int) bool { return int(p.layers[i].shape)&15 == meshShape }
func (p *Plan) Decal(i int) bool        { return int(p.layers[i].shape)&15 == decalShape }
func (p *Plan) Distortion(i int) bool   { return int(p.layers[i].shape)&15 == distortionShape }
func (p *Plan) Light(i int) bool        { return int(p.layers[i].shape)&15 == lightShape }
func (p *Plan) Additive(i int) bool     { return p.layers[i].additive }

// LayerQualityPriority controls how density reductions affect GPU layers.
// The pool's draw cap applies to every priority, including critical.
func (p *Plan) LayerQualityPriority(i int) string { return p.layers[i].qualityPriority }

// AtlasGrid returns flipbook columns and rows before any voxel subdivision.
func (p *Plan) AtlasGrid(i int) (int, int) {
	if p.layers[i].texture == "" {
		return 1, 1 // bit 14 is also used for untextured billboard coverage
	}
	mode := int(p.layers[i].shape)
	return 1 + (mode>>14)&31, 1 + (mode>>19)&31
}

// RGBATexture identifies the shapes that sample straight color and alpha
// in vfx.frag. Other textured shapes multiply opacity by the red channel.
func (p *Plan) RGBATexture(i int) bool {
	return int(p.layers[i].shape)&15 == spriteShape || p.MeshParticle(i) || p.Decal(i)
}

// FullQuad selects the four-vertex mesh for rectangular artwork and tiny
// streaks. Other shapes can trim the transparent corners of the quad.
func (p *Plan) FullQuad(i int) bool {
	shape := int(p.layers[i].shape) & 15
	return p.layers[i].cinematic != nil && p.layers[i].cinematic.Volume ||
		shape == spriteShape || shape == sparkShape || shape == arcShape ||
		shape == beamShape || shape == ribbonShape || shape == decalShape
}

func (p *Plan) Shard(i int) bool  { return int(p.layers[i].shape)&15 == shardShape }
func (p *Plan) Capacity() int     { return p.capacity }
func (p *Plan) Wind() matrix.Vec3 { return p.wind }

func validVector(v matrix.Vec3) bool { return !v.IsNaN() && !v.IsInf(0) }
func finite(n matrix.Float) bool     { return !matrix.IsNaN(n) && !matrix.IsInf(n, 0) }

// UsesSpatialInputs reports whether this plan resolves attachment frames.
// Simple attached effects can skip world matrix evaluation.
func (p *Plan) UsesSpatialInputs() bool { return p.spatialInputs }

func Compile(e Effect) (*Plan, error) {
	if e.Version != Version {
		return nil, localization.Errorf("vfx: unsupported version %d (expected %d)", e.Version, Version)
	}
	if strings.TrimSpace(e.Name) == "" {
		return nil, localization.Errorf("vfx: name must not be blank")
	}
	if !validVector(e.Wind) {
		return nil, localization.Errorf("vfx: wind must be finite")
	}
	if len(e.Layers) == 0 || len(e.Layers) > maxLayers {
		return nil, localization.Errorf("vfx: expected 1..%d layers", maxLayers)
	}
	if err := validateMarkers(e.Markers); err != nil {
		return nil, localization.Errorf("vfx: %w", err)
	}
	p := &Plan{name: e.Name, seed: e.Seed, wind: e.Wind, layers: make([]layerPlan, len(e.Layers))}
	if err := p.compileParameters(e.Parameters); err != nil {
		return nil, localization.Errorf("vfx: %w", err)
	}
	names := make(map[string]bool, len(e.Layers))
	for i, l := range e.Layers {
		if strings.TrimSpace(l.Name) == "" || names[l.Name] {
			return nil, localization.Errorf("vfx: layers[%d].name %q must be nonblank and unique", i, l.Name)
		}
		names[l.Name] = true
		if l.Capacity > MaxParticles-p.capacity {
			return nil, localization.Errorf("vfx: layers[%d] %q: capacity exceeds remaining budget of %d (effect limit %d)", i, l.Name, MaxParticles-p.capacity, MaxParticles)
		}
		if err := p.layers[i].compile(l, e.Seed, e.Markers); err != nil {
			return nil, localization.Errorf("vfx: layers[%d] %q: %w", i, l.Name, err)
		}
		if err := p.layers[i].compileBindings(l, p); err != nil {
			return nil, localization.Errorf("vfx: layers[%d] %q: %w", i, l.Name, err)
		}
		p.capacity += l.Capacity
		p.renderCapacity += l.Capacity * max(1, p.layers[i].strip.segments)
		if p.renderCapacity > MaxParticles {
			return nil, localization.Errorf("vfx: layers[%d] %q: render capacity including strip segments exceeds %d", i, l.Name, MaxParticles)
		}
	}
	if err := p.compileEvents(e.Layers); err != nil {
		return nil, err
	}
	if err := p.compileAttachments(e.Layers); err != nil {
		return nil, err
	}
	p.compileGPUEvents()
	return p, nil
}

// The same layer name yields the same stream regardless of layer order or
// whether the effect seed came from the asset or the current lease.
func layerSeed(seed uint64, name string) uint64 {
	for i := 0; i < len(name); i++ {
		seed = (seed ^ uint64(name[i])) * 1099511628211
	}
	return seed
}

func foldSeed(seed uint64) uint32 { return uint32(seed ^ (seed >> 32)) }

func (p *layerPlan) compile(l Layer, seed uint64, markers map[string]matrix.Float) error {
	if l.Group != "" {
		for _, part := range strings.Split(l.Group, "/") {
			if strings.TrimSpace(part) == "" || part != strings.TrimSpace(part) || part == "." || part == ".." {
				return localization.Errorf("group needs nonempty folder names separated by /")
			}
		}
	}
	if err := validateSpatial(l); err != nil {
		return err
	}
	if l.Capacity < 1 || l.Capacity > MaxParticles {
		return localization.Errorf("capacity must be in [1,%d]", MaxParticles)
	}
	switch l.QualityPriority {
	case "":
		l.QualityPriority = "normal"
	case "background", "normal", "high", "critical":
	default:
		return localization.Errorf("qualityPriority must be background, normal, high or critical")
	}
	if err := validateEvents(l); err != nil {
		return err
	}
	if !(l.Lifetime[0] > 0 && l.Lifetime[1] >= l.Lifetime[0] && l.Lifetime[1] <= 3600) {
		return localization.Errorf("lifetime must be an ordered pair in (0,3600]")
	}
	emission, err := compileEmission(l, markers)
	if err != nil {
		return err
	}
	motion, err := compileMotion(l.Motion)
	if err != nil {
		return err
	}
	switch {
	case !validVector(l.Velocity):
		return localization.Errorf("velocity must be finite")
	case !validVector(l.Spread) || min(l.Spread[0], l.Spread[1], l.Spread[2]) < 0:
		return localization.Errorf("spread must be finite and nonnegative")
	case !validVector(l.Offset):
		return localization.Errorf("offset must be finite")
	case !validVector(l.Acceleration):
		return localization.Errorf("acceleration must be finite")
	case !finite(l.WindResponse):
		return localization.Errorf("windResponse must be finite")
	case !finite(l.Radius) || l.Radius < 0:
		return localization.Errorf("radius must be finite and nonnegative")
	}
	a := l.Appearance
	if a.Mesh != "" {
		id, key, submesh := strings.Cut(a.Mesh, "#mesh=")
		if a.Shape != "mesh" || strings.ContainsAny(a.Mesh, "/\\:") || id == "." || id == ".." ||
			id == "" || strings.TrimSpace(id) != id || submesh && (strings.TrimSpace(key) == "" || strings.Contains(key, "#mesh=")) {
			return localization.Errorf("appearance.mesh must be a project mesh ID or primitive on a mesh layer")
		}
	}
	if a.Shape == "light" && l.Capacity != 1 {
		return localization.Errorf("a light layer reserves one point light, set capacity to 1")
	}
	*p = layerPlan{
		name: l.Name, capacity: l.Capacity, rate: float64(l.Rate), lifetime: l.Lifetime,
		qualityPriority: l.QualityPriority,
		offset:          l.Offset, radius: l.Radius, velocity: l.Velocity, spread: l.Spread,
		acceleration: l.Acceleration, windResponse: l.WindResponse,
		texture: a.Texture, mesh: a.Mesh, aspect: a.Aspect, seed: layerSeed(seed, l.Name),
		emission: emission, motion: motion,
	}
	p.additive = a.Blend == "additive"
	if p.shape, err = a.renderMode(); err != nil {
		return err
	}
	if err := p.compileCinematic(a); err != nil {
		return localization.Errorf("appearance.cinematic.%w", err)
	}
	if err := p.strip.compile(a, l.Capacity); err != nil {
		return err
	}
	if info, ok := BuiltinTexture(a.Texture); ok {
		if a.Flipbook != info.Flipbook && !(info.Flipbook == (Flipbook{}) && a.Flipbook == (Flipbook{1, 1})) {
			return localization.Errorf("appearance.texture %q requires a %dx%d flipbook", a.Texture, max(1, info.Flipbook.Columns), max(1, info.Flipbook.Rows))
		}
	} else if strings.ContainsAny(a.Texture, "/\\:") || a.Texture == ".." || a.Texture == "." {
		return localization.Errorf("appearance.texture must be a project content ID or a known built-in texture, got %q", a.Texture)
	}
	if !finite(a.Aspect) || a.Aspect < 0 {
		return localization.Errorf("appearance.aspect must be finite and nonnegative")
	}
	if !finite(a.Emission) || a.Emission < 0 {
		return localization.Errorf("appearance.emission must be finite and nonnegative")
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
	if len(a.Size) == 0 || len(a.Size) > samples {
		return localization.Errorf("appearance.size needs 1..%d keys", samples)
	}
	if len(a.Color) == 0 || len(a.Color) > samples {
		return localization.Errorf("appearance.color needs 1..%d keys", samples)
	}
	if len(a.Opacity) > samples {
		return localization.Errorf("appearance.opacity exceeds %d keys", samples)
	}
	if err := p.compileCurves(&a); err != nil {
		return err
	}
	for i, s := range a.Size {
		if !finite(s) || s < 0 {
			return localization.Errorf("appearance.size[%d] must be finite and nonnegative", i)
		}
		if !finite(s * p.aspect) {
			return localization.Errorf("appearance.size[%d] times appearance.aspect must be finite", i)
		}
	}
	for i, s := range a.Opacity {
		if !(s >= 0 && s <= 1) {
			return localization.Errorf("appearance.opacity[%d] must be in [0,1]", i)
		}
	}
	colors := make([]matrix.Color, len(a.Color))
	for i, key := range a.Color {
		if len(key) != 7 || key[0] != '#' {
			return localization.Errorf("expected #RRGGBB at appearance.color[%d]", i)
		}
		rgb, err := strconv.ParseUint(key[1:], 16, 24)
		if err != nil {
			return localization.Errorf("invalid appearance.color[%d]: %w", i, err)
		}
		colors[i] = matrix.ColorFromColor8(matrix.Color8{byte(rgb >> 16), byte(rgb >> 8), byte(rgb), 255})
	}
	p.curve = new([samples]sample)
	for i := range p.curve {
		t := matrix.Float(i) / (samples - 1)
		lo, hi, f := CurveSegment(a.ColorKeys, len(colors), t)
		c := matrix.Color{}
		for k := range 3 {
			c[k] = float32(matrix.Lerp(matrix.Float(colors[lo][k]), matrix.Float(colors[hi][k]), f) * a.Emission)
		}
		c[3] = float32(scalar(a.Opacity, a.OpacityKeys, t))
		width := scalar(a.Size, a.SizeKeys, t)
		p.curve[i] = sample{color: c, width: width, height: width * p.aspect}
	}
	return nil
}

func scalar(keys []matrix.Float, timing []CurveKey, t matrix.Float) matrix.Float {
	i, j, f := CurveSegment(timing, len(keys), t)
	return matrix.Lerp(keys[i], keys[j], f)
}
