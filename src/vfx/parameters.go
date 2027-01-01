package vfx

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

const (
	MaxParameters = 128
	MaxBindings   = 10 + maxMotionOps
)

// Parameter describes a named input shared by any number of layers.
// Float inputs are bounded multipliers. Color and vector inputs use Color
// and Vector as their respective defaults. Colors are linear RGBA in [0,1].
type Parameter struct {
	Name    string       `json:"name"`
	Type    string       `json:"type"`
	Default matrix.Float `json:"default,omitzero"`
	Min     matrix.Float `json:"min,omitzero"`
	Max     matrix.Float `json:"max,omitzero"`
	Color   matrix.Color `json:"color,omitzero"`
	Vector  matrix.Vec3  `json:"vector,omitzero"`
}

// Binding drives one property of a layer from an effect parameter.
type Binding struct {
	Parameter string `json:"parameter"`
	Target    string `json:"target"`
}

func (p Parameter) ValidFloat(value matrix.Float) bool {
	return p.Type == "float" && value >= p.Min && value <= p.Max && finite(value)
}

func (p Parameter) ValidVector(value matrix.Vec3) bool {
	return p.Type == "vector" && validVector(value)
}

func (p Parameter) ValidColor(value matrix.Color) bool {
	for _, v := range value {
		if !(v >= 0 && v <= 1) {
			return false
		}
	}
	return p.Type == "color"
}

// Parameters returns an independent copy in authoring order.
func (p *Plan) Parameters() []Parameter { return slices.Clone(p.parameters) }

func (p *Plan) compileParameters(params []Parameter) error {
	if len(params) == 0 {
		return nil
	}
	if len(params) > MaxParameters {
		return localization.Errorf("parameters exceeds %d entries", MaxParameters)
	}
	p.parameters = slices.Clone(params)
	p.parameterIndex = make(map[string]int, len(params))
	for i, def := range params {
		if _, ok := p.parameterIndex[def.Name]; ok || def.Name == "" || strings.TrimSpace(def.Name) != def.Name {
			return localization.Errorf("parameters[%d] name %q must be unique, nonempty and trimmed", i, def.Name)
		}
		p.parameterIndex[def.Name] = i
		if def.Type != "float" && (def.Default != 0 || def.Min != 0 || def.Max != 0) ||
			def.Type != "vector" && def.Vector != (matrix.Vec3{}) || def.Type != "color" && def.Color != (matrix.Color{}) {
			return localization.Errorf("parameter %q has fields incompatible with type %q", def.Name, def.Type)
		}
		switch def.Type {
		case "float":
			if !(def.Min >= 0 && def.Min < def.Max) || !finite(def.Max) || !def.ValidFloat(def.Default) {
				return localization.Errorf("parameter %q requires 0 <= min < max and default in [min,max]", def.Name)
			}
		case "vector":
			if !def.ValidVector(def.Vector) {
				return localization.Errorf("parameter %q requires a finite vector", def.Name)
			}
		case "color":
			if !def.ValidColor(def.Color) {
				return localization.Errorf("parameter %q requires RGBA in [0,1]", def.Name)
			}
		default:
			return localization.Errorf("parameter %q needs type float, color or vector", def.Name)
		}
	}
	return nil
}

type bindingTarget int

const (
	bindRate bindingTarget = iota
	bindSize
	bindOpacity
	bindEmission
	bindSpeed
	bindColor
	bindVelocity
	bindAcceleration
	bindOffset
	bindTarget
	bindMotion // plus the index of the motion in the stack
)

var bindingTargets = map[string]bindingTarget{
	"rate": bindRate, "size": bindSize, "opacity": bindOpacity, "emission": bindEmission,
	"speed": bindSpeed, "color": bindColor, "velocity": bindVelocity, "acceleration": bindAcceleration,
	"offset": bindOffset, "target": bindTarget,
}

// LayerBindings returns a copy of the authored parameter connections for
// inspector tools without exposing mutable playback state.
func (p *Plan) LayerBindings(i int) []Binding {
	b := p.layers[i].bindings
	if b == nil {
		return nil
	}
	out := make([]Binding, len(b.inputs))
	for j, input := range b.inputs {
		out[j].Parameter = p.parameters[input.index].Name
		if input.target >= bindMotion {
			out[j].Target = fmt.Sprintf("motion.%d.strength", input.target-bindMotion)
			continue
		}
		for name, target := range bindingTargets {
			if target == input.target {
				out[j].Target = name
				break
			}
		}
	}
	return out
}

type boundInput struct {
	index    int
	target   bindingTarget
	strength matrix.Float
}

type bindingPlan struct {
	inputs                           []boundInput
	maxRate                          float64
	style, motion, acceleration, cpu bool
}

func (l *layerPlan) peakRate() float64 {
	if l.bindings != nil {
		return l.bindings.maxRate
	}
	return l.rate
}

func (l *layerPlan) compileBindings(src Layer, p *Plan) error {
	if len(src.Bindings) == 0 {
		return nil
	}
	if len(src.Bindings) > MaxBindings {
		return localization.Errorf("bindings exceeds %d entries", MaxBindings)
	}
	b := &bindingPlan{maxRate: l.rate}
	var velocityName string
	var maxSpeed matrix.Float
	var used [MaxBindings]bool
	for i, field := range src.Bindings {
		idx, ok := p.parameterIndex[field.Parameter]
		if !ok {
			return localization.Errorf("bindings[%d] unknown parameter %q", i, field.Parameter)
		}
		target, ok := bindingTargets[field.Target]
		if !ok {
			raw := strings.TrimSuffix(strings.TrimPrefix(field.Target, "motion."), ".strength")
			j, err := strconv.Atoi(raw)
			if err != nil || j < 0 || j >= len(src.Motion) || field.Target != "motion."+strconv.Itoa(j)+".strength" {
				return localization.Errorf("bindings[%d] unknown target %q", i, field.Target)
			}
			target = bindMotion + bindingTarget(j)
		}
		if used[target] {
			return localization.Errorf("bindings[%d] duplicate target %q", i, field.Target)
		}
		used[target] = true
		kind := "float"
		if target == bindColor {
			kind = "color"
		} else if target >= bindVelocity && target <= bindTarget {
			kind = "vector"
		}
		def := p.parameters[idx]
		if def.Type != kind {
			return localization.Errorf("bindings[%d] target %q requires a %s parameter", i, field.Target, kind)
		}
		in := boundInput{index: idx, target: target}
		switch target {
		case bindRate:
			b.maxRate = l.rate * float64(def.Max)
			if l.rate == 0 || b.maxRate > MaxParticles {
				return localization.Errorf("bindings[%d] rate requires positive rate and rate times max <= %d", i, MaxParticles)
			}
		case bindColor, bindOpacity, bindSize, bindEmission:
			b.style = true
			if target == bindSize || target == bindEmission {
				for _, s := range l.curve {
					if target == bindSize && !finite(max(s.width, s.height)*def.Max) ||
						target == bindEmission && !finite(matrix.Float(max(s.color[0], s.color[1], s.color[2])*float32(def.Max))) {
						return localization.Errorf("bindings[%d] %s overflows at max", i, field.Target)
					}
				}
			}
		case bindVelocity, bindSpeed:
			b.cpu = true // GPU birth history doesn't carry velocity or spread.
			if target == bindSpeed {
				maxSpeed = def.Max
			} else {
				velocityName = def.Name
			}
		case bindAcceleration:
			b.acceleration = true // Needs stateful GPU history, even with no wind or motion.
		case bindTarget:
			if src.Appearance.Shape != "beam" || src.Aim != "" {
				return localization.Errorf("bindings[%d] target requires a beam without an aim anchor", i)
			}
		case bindOffset:
			// GPU tick history already carries the birth origin.
		default:
			b.cpu, b.motion = true, true
			op := src.Motion[target-bindMotion]
			in.strength = op.Strength
			peak := matrix.Abs(in.strength) * def.Max
			if !finite(peak) || op.Type == "vortex" && peak*Tick > math.Pi {
				return localization.Errorf("bindings[%d] %s exceeds motion limit at max", i, field.Target)
			}
		}
		b.inputs = append(b.inputs, in)
	}
	if maxSpeed > 0 {
		velocity := l.velocity
		if velocityName != "" {
			velocity = p.parameters[p.parameterIndex[velocityName]].Vector
			if maxSpeed > 1 {
				if p.velocityScale == nil {
					p.velocityScale = make(map[string]matrix.Float)
				}
				p.velocityScale[velocityName] = max(maxSpeed, p.velocityScale[velocityName])
			}
		}
		if !validVector(l.spread.Scale(maxSpeed)) || !validVector(velocity.Scale(maxSpeed)) ||
			!finite(l.emission.normalSpeed*maxSpeed) {
			return localization.Errorf("bindings: speed overflows at max")
		}
	}
	l.bindings = b
	return nil
}

// Check the full speed range so writes can be made in either order.
func (p *Plan) velocityFits(name string, value matrix.Vec3) bool {
	if p.velocityScale == nil {
		return true
	}
	scale := p.velocityScale[name]
	return scale == 0 || validVector(value.Scale(scale))
}

// Names are resolved only at setter calls. Multiple writes within a frame
// coalesce into a single update of each affected lookup table at tick time.
type parameterInput struct {
	number matrix.Float
	vector matrix.Vec3
	color  matrix.Color
	dirty  bool
}

func (p *Plan) reserveParameters(slots []slot) {
	n := len(p.parameters)
	if n == 0 {
		return
	}
	values := make([]parameterInput, len(slots)*n)
	for i := range slots {
		s := &slots[i]
		s.inputs, values = values[:n:n], values[n:]
		for j := range s.streams {
			st := &s.streams[j]
			b := st.plan.bindings
			if b == nil {
				continue
			}
			// Private scalar settings reuse immutable source arrays. Copy
			// only the tables that can be modified by this layer's inputs.
			private := *st.plan
			if b.motion {
				private.motion = slices.Clone(private.motion)
			}
			if b.style {
				if st.gpu != nil {
					g := *st.gpu.Plan
					st.gpu.Plan = &g
				} else {
					private.curve = new([samples]sample)
				}
			}
			st.plan = &private
		}
	}
}

func (h Player) input(name string) (Parameter, *parameterInput) {
	if h.Valid() {
		p := h.slot.pool.plan
		if i, ok := p.parameterIndex[name]; ok {
			return p.parameters[i], &h.slot.inputs[i]
		}
	}
	return Parameter{}, nil
}

// SetFloat changes a multiplier on the next fixed tick. Unknown names,
// mismatched types, out-of-range values and expired leases return false.
func (h Player) SetFloat(name string, value matrix.Float) bool {
	def, v := h.input(name)
	if v == nil || !def.ValidFloat(value) {
		return false
	}
	if v.number != value {
		v.number, v.dirty, h.slot.inputsDirty = value, true, true
	}
	return true
}

// SetColor multiplies the layer tint and opacity by linear RGBA on the next tick.
func (h Player) SetColor(name string, value matrix.Color) bool {
	def, v := h.input(name)
	if v == nil || !def.ValidColor(value) {
		return false
	}
	if v.color != value {
		v.color, v.dirty, h.slot.inputsDirty = value, true, true
	}
	return true
}

// SetVector replaces the bound XYZ property on the next fixed tick.
func (h Player) SetVector(name string, value matrix.Vec3) bool {
	def, v := h.input(name)
	if v == nil || !def.ValidVector(value) || !h.slot.pool.plan.velocityFits(name, value) {
		return false
	}
	if v.vector != value {
		v.vector, v.dirty, h.slot.inputsDirty = value, true, true
	}
	return true
}

// ResetParameters restores the asset defaults without rewinding playback.
// Restart keeps overrides. Each new lease starts with fresh defaults.
func (h Player) ResetParameters() {
	if !h.Valid() || len(h.slot.inputs) == 0 {
		return
	}
	s := h.slot
	for i, p := range s.pool.plan.parameters {
		s.inputs[i] = parameterInput{number: p.Default, vector: p.Vector, color: p.Color, dirty: true}
	}
	s.inputsDirty = true
}

func (s *slot) applyParameters() {
	for i := range s.streams {
		st := &s.streams[i]
		l := st.plan
		if l.bindings == nil {
			continue
		}
		base := &s.pool.plan.layers[i]
		styleChanged, speedChanged := false, false
		size, emission, opacity, speed := matrix.Float(1), matrix.Float(1), matrix.Float(1), matrix.Float(1)
		tint := matrix.ColorWhite()
		velocity := base.velocity
		for _, in := range l.bindings.inputs {
			v := &s.inputs[in.index]
			switch in.target {
			case bindRate:
				l.rate = base.rate * float64(v.number)
			case bindOffset:
				l.offset = v.vector
			case bindAcceleration:
				l.acceleration = v.vector
			case bindTarget:
				l.strip.target = v.vector
			case bindVelocity:
				velocity = v.vector
				speedChanged = speedChanged || v.dirty
			case bindSpeed:
				speed = v.number
				speedChanged = speedChanged || v.dirty
			case bindSize:
				size = v.number
				styleChanged = styleChanged || v.dirty
			case bindEmission:
				emission = v.number
				styleChanged = styleChanged || v.dirty
			case bindOpacity:
				opacity = v.number
				styleChanged = styleChanged || v.dirty
			case bindColor:
				tint = v.color
				styleChanged = styleChanged || v.dirty
			default:
				if v.dirty {
					l.motion[in.target-bindMotion].setStrength(in.strength * v.number)
				}
			}
		}
		if speedChanged {
			l.velocity = velocity.Scale(speed)
			l.spread = base.spread.Scale(speed)
			l.emission.normalSpeed = base.emission.normalSpeed * speed
		}
		if styleChanged {
			mul := tint.ScaleWithoutAlpha(float32(emission))
			mul[3] *= float32(opacity)
			for k, original := range base.curve {
				c := original.color
				c.MultiplyAssign(mul)
				c[3] = min(1, c[3])
				width, height := original.width*size, original.height*size
				if st.gpu != nil {
					st.gpu.Plan.Curve[k] = GPUStyle{Color: c, Width: width, Height: height}
				} else {
					l.curve[k] = sample{color: c, width: width, height: height}
				}
			}
		}
	}
	for i := range s.inputs {
		s.inputs[i].dirty = false
	}
	s.inputsDirty = false
}
