package vfx

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"slices"

	"kaijuengine.com/matrix"
)

// NewEffect starts an editable effect with independent copies of the
// supplied layers. Add layers and tune their fields before calling Compile.
func NewEffect(name string, layers ...Layer) Effect {
	e := Effect{Version: Version, Name: name}
	e.Add(layers...)
	return e
}

// Add appends independent copies in playback order. Compile and Encode check
// the finished composition for duplicate names and capacity limits.
func (e *Effect) Add(layers ...Layer) {
	e.Layers = slices.Grow(e.Layers, len(layers))
	for _, l := range layers {
		e.Layers = append(e.Layers, l.Clone(l.Name))
	}
}

// Layer returns an editable layer by its exact name. Look it up again
// after adding, removing or reordering layers.
func (e *Effect) Layer(name string) (*Layer, bool) {
	for i := range e.Layers {
		if e.Layers[i].Name == name {
			return &e.Layers[i], true
		}
	}
	return nil, false
}

// Clone makes an independently editable variation. The name also selects
// the layer's random stream.
func (l Layer) Clone(name string) Layer {
	l.Name = name
	l.Bindings = slices.Clone(l.Bindings)
	l.Emission.Bursts = slices.Clone(l.Emission.Bursts)
	l.Emission.Path = slices.Clone(l.Emission.Path)
	l.Emission.Triangles = slices.Clone(l.Emission.Triangles)
	l.Motion = slices.Clone(l.Motion)
	for i := range l.Motion {
		l.Motion[i].Points = slices.Clone(l.Motion[i].Points)
	}
	l.Events = slices.Clone(l.Events)
	l.Appearance.Size = slices.Clone(l.Appearance.Size)
	l.Appearance.Color = slices.Clone(l.Appearance.Color)
	l.Appearance.Opacity = slices.Clone(l.Appearance.Opacity)
	l.Appearance.SizeKeys = slices.Clone(l.Appearance.SizeKeys)
	l.Appearance.ColorKeys = slices.Clone(l.Appearance.ColorKeys)
	l.Appearance.OpacityKeys = slices.Clone(l.Appearance.OpacityKeys)
	return l
}

// Encode validates the composition and returns a self-contained .vfx JSON
// document with fully expanded layers. To play it directly, use Compile.
func (e Effect) Encode() ([]byte, error) {
	if _, err := Compile(e); err != nil {
		return nil, err
	}
	return json.Marshal(e, json.Deterministic(true), json.OmitZeroStructFields(true), jsontext.WithIndent("  "))
}

// JSON and Go authors start with the same defaults. Each constructor owns
// its slices, so a layer override cannot affect another use of the recipe.
var recipes = map[string]func(string) Layer{
	"builtin/sparks": Sparks, "builtin/smoke": Smoke, "builtin/spiral": Spiral,
	"builtin/shockwave": Shockwave, "builtin/beam": Beam, "builtin/ribbon": Ribbon,
	"builtin/mesh": Mesh, "builtin/decal": Decal, "builtin/distortion": Distortion, "builtin/light": Light,
}

// Recipes lists all built-in templates available to tools and the inspector.
func Recipes() []string { return slices.Sorted(maps.Keys(recipes)) }

func builtinRecipe(id string) (Layer, bool) {
	if makeLayer, ok := recipes[id]; ok {
		return makeLayer(""), true
	}
	return Layer{}, false
}

// Sparks emits hot upward streaks with occasional bursts. Wind bends
// the streaks as they cool and fall.
func Sparks(name string) Layer {
	return Layer{
		Name: name, Capacity: 80, Rate: 24, Lifetime: matrix.Vec2{0.58, 2.4},
		Radius: 0.24, Velocity: matrix.Vec3{0, 2.2, 0}, Spread: matrix.Vec3{0.75, 0.91, 0.44},
		Acceleration: matrix.Vec3{0, -1.2, 0}, WindResponse: 0.75,
		Emission: Emission{
			Duration: 2.75, Loop: true,
			Bursts: []Burst{{Time: 0.32, Count: 7}, {Time: 0.4, Count: 3}, {Time: 1.94, Count: 5}},
		},
		Motion: []Motion{
			{Type: "turbulence", Strength: 1.8, Frequency: 2.8, Speed: 1.3},
			{Type: "drag", Strength: 0.16},
		},
		Appearance: Appearance{
			Shape: "spark", Blend: "additive", SoftDistance: 0.035, Aspect: 3.2, Emission: 2.6,
			Size: []matrix.Float{0.036, 0.022, 0.012, 0.004}, Opacity: []matrix.Float{1, 1, 0.88, 0},
			Color: []string{"#ffda68", "#ff760b", "#ef2302"},
		},
	}
}

// Smoke emits a continuous wind-sensitive plume. The puffs broaden as
// they rise, cooling from ember-lit brown to a translucent blue-gray.
func Smoke(name string) Layer {
	return Layer{
		Name: name, Capacity: 96, Rate: 22, Lifetime: matrix.Vec2{2.1, 3.8},
		Radius: 0.16, Velocity: matrix.Vec3{0, 0.94, 0}, Spread: matrix.Vec3{0.22, 0.23, 0.13},
		WindResponse: 0.56,
		Motion: []Motion{
			{Type: "turbulence", Strength: 0.78, Frequency: 1.55, Speed: 0.72},
			{Type: "drag", Strength: 0.14},
		},
		Appearance: Appearance{
			Shape: "smoke", SoftDistance: 0.32,
			Size: []matrix.Float{0.38, 0.79, 1.4, 2.3}, Opacity: []matrix.Float{0, 0.24, 0.18, 0.09, 0},
			Color: []string{"#d07b47", "#796864", "#605e68", "#494958"},
		},
	}
}

// Spiral sends a finite pulse of violet sparks up a ring. Negate the
// first motion's strength to reverse the spin.
func Spiral(name string) Layer {
	return Layer{
		Name: name, Capacity: 144, Lifetime: matrix.Vec2{0.75, 1.55},
		Radius: 1.15, Velocity: matrix.Vec3{0, 1.55, 0}, Spread: matrix.Vec3{0, 0.55, 0},
		Emission: Emission{
			Shape:  "ring",
			Bursts: []Burst{{Count: 64}, {Time: 0.12, Count: 48}, {Time: 0.28, Count: 32}},
		},
		Motion: []Motion{
			{Type: "vortex", Axis: matrix.Vec3Up(), Strength: 3.4},
			{Type: "turbulence", Strength: 1.35, Frequency: 2.5, Speed: 1.4},
		},
		Appearance: Appearance{
			Shape: "spark", Blend: "additive", SoftDistance: 0.08, Aspect: 3.6, Emission: 2.7,
			Size: []matrix.Float{0.01, 0.042, 0.025, 0.006}, Opacity: []matrix.Float{0, 1, 0.92, 0},
			Color: []string{"#fff4ff", "#ff93e9", "#a656ff", "#5224ff"},
		},
	}
}

// Shockwave emits one expanding ring of light just above the XZ plane.
func Shockwave(name string) Layer {
	return Layer{
		Name: name, Capacity: 1, Lifetime: matrix.Vec2{0.67, 0.67},
		Offset: matrix.Vec3{0, 0.06, 0}, Emission: Emission{Bursts: []Burst{{Count: 1}}},
		Appearance: Appearance{
			Shape: "shockwave", Blend: "additive", Emission: 2.3,
			Size: []matrix.Float{0.1, 2.4, 3.7, 4.6, 5.2}, Opacity: []matrix.Float{1, 0.81, 0.52, 0},
			Color: []string{"#fafbff", "#885bff", "#1d07ff"},
		},
	}
}
