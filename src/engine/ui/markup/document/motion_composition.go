package document

import "kaijuengine.com/engine/ui/markup/css/style"

// Scratch belongs to an active property. It is reused both within an effect
// stack and between frames. Track endpoints themselves remain immutable.
type motionStack struct {
	left, right, lower          motionValue
	leftOps, rightOps, lowerOps style.TransformList
}

func (e *Element) motionColor(name string) [4]float32 {
	panel := e.UIPanel
	if name == "color" {
		if parent := e.motionParent(); parent != nil {
			panel = parent.UIPanel
		}
	}
	if panel != nil {
		return [4]float32(panel.ForegroundColor())
	}
	return [4]float32{0, 0, 0, 1}
}

func combineColor(x, y [4]float32, a, b float32) style.Color {
	var out style.Color
	alpha := a*x[3] + b*y[3]
	out.RGBA[3] = alpha
	if alpha > 0 {
		for i := 0; i < 3; i++ {
			out.RGBA[i] = (a*x[i]*x[3] + b*y[i]*y[3]) / alpha
		}
	}
	return out
}

func (k *motionKey) operation(f *motionEffect) style.Composite {
	if k.ownComposite {
		return k.composite
	}
	return f.spec.Composition
}

func (m *elementMotion) endpoint(name string, base *motionValue, key *motionKey, mode style.Composite, dst *motionValue, ops *style.TransformList) *motionValue {
	if key.value.underlying {
		return base
	}
	v := &key.value
	if mode == style.Replace || base.kind != v.kind {
		return v
	}
	*dst = *v
	switch v.kind {
	case numberMotion:
		dst.number += base.number
	case lengthMotion, pairMotion:
		dst.length = base.length.Add(v.length)
		dst.second = base.second.Add(v.second)
	case colorMotion:
		current := m.elm.motionColor(name)
		dst.color = combineColor(base.color.Resolve(current), v.color.Resolve(current), 1, 1)
	case transformMotion:
		c, size := m.elm.motionContext()
		*ops = base.transform.Compose((*ops)[:0], v.transform, mode, name != "transform", c, size)
		dst.transform = *ops
	default:
		return v
	}
	return dst
}

func (m *elementMotion) mix(name string, a, b *motionValue, t float64, s *motionStack) motionValue {
	if a.kind != b.kind {
		if t >= .5 {
			return *b
		}
		return *a
	}
	result := *a
	switch a.kind {
	case numberMotion:
		result.number += t * (b.number - a.number)
	case lengthMotion, pairMotion:
		result.length = a.length.Interpolate(b.length, t)
		result.second = a.second.Interpolate(b.second, t)
	case colorMotion:
		current := m.elm.motionColor(name)
		result.color = combineColor(a.color.Resolve(current), b.color.Resolve(current), 1-float32(t), float32(t))
	case transformMotion:
		c, size := m.elm.motionContext()
		s.lowerOps = a.transform.AppendInterpolated(s.lowerOps[:0], b.transform, t, c, size)
		result.transform = s.lowerOps
	default:
		if useRight(a.kind, a, b, t) {
			return *b
		}
	}
	return result
}

// The lower result is needed only when an endpoint is additive or implicit.
// A single replacement therefore samples directly from its compiled keys.
func (m *elementMotion) animationInterval(name string, base *motionValue, storage **motionStack) (a, b *motionValue, t float64) {
	for _, f := range m.animations {
		if !f.applies {
			continue
		}
		for j := range f.tracks {
			track := &f.tracks[j]
			if track.property != name {
				continue
			}
			left, right, fraction := track.interval(f.progress, f.spec.Ease, f.before)
			lc, rc := left.operation(f), right.operation(f)
			needsLower := left.value.underlying || right.value.underlying || lc != style.Replace || rc != style.Replace
			composites := lc != style.Replace && !left.value.underlying || rc != style.Replace && !right.value.underlying
			if !composites && (a == nil || !needsLower) {
				a, b = &left.value, &right.value
				if a.underlying {
					a = base
				}
				if b.underlying {
					b = base
				}
				t = fraction
				break
			}
			if *storage == nil {
				*storage = new(motionStack)
			}
			s := *storage
			lower := base
			if a != nil {
				s.lower = m.mix(name, a, b, t, s)
				lower = &s.lower
			}
			a = m.endpoint(name, lower, left, lc, &s.left, &s.leftOps)
			b = m.endpoint(name, lower, right, rc, &s.right, &s.rightOps)
			t = fraction
			break
		}
	}
	return
}
