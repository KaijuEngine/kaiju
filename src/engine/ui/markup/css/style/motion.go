package style

import (
	"fmt"
	"math"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// Easing is a compiled CSS timing function. The zero value is linear.
type Easing struct {
	linear             *linearCurve
	curve              [4]float64
	bezier             bool
	steps              int
	jumpStart, jumpEnd bool
}

func (e Easing) At(x float64, before bool) float64 {
	if e.linear != nil {
		return linearProgress(e.linear.points, x, before)
	}
	x = max(0, min(1, x))
	if e.steps > 0 {
		n := float64(e.steps)
		step := math.Floor(x * n)
		if e.jumpStart {
			step++
		}
		if before && x*n == math.Trunc(x*n) {
			step--
		}
		jumps := n - 1
		if e.jumpStart {
			jumps++
		}
		if e.jumpEnd {
			jumps++
		}
		return max(0, min(1, step/jumps))
	}
	if !e.bezier || x == 0 || x == 1 {
		return x
	}
	coord := func(t, a, b float64) float64 { u := 1 - t; return 3*u*u*t*a + 3*u*t*t*b + t*t*t }
	lo, hi := 0., 1.
	for range 25 {
		t := (lo + hi) * .5
		if coord(t, e.curve[0], e.curve[2]) < x {
			lo = t
		} else {
			hi = t
		}
	}
	return coord((lo+hi)*.5, e.curve[1], e.curve[3])
}

func timing(v Value) (Easing, bool) {
	bezier := func(a, b, c, d float64) Easing { return Easing{bezier: true, curve: [4]float64{a, b, c, d}} }
	if v.Kind == syntax.Ident {
		switch strings.ToLower(v.Str) {
		case "linear":
			return Easing{}, true
		case "ease":
			return bezier(.25, .1, .25, 1), true
		case "ease-in":
			return bezier(.42, 0, 1, 1), true
		case "ease-out":
			return bezier(0, 0, .58, 1), true
		case "ease-in-out":
			return bezier(.42, 0, .58, 1), true
		case "step-start":
			return Easing{steps: 1, jumpStart: true}, true
		case "step-end":
			return Easing{steps: 1, jumpEnd: true}, true
		}
	}
	if !v.IsFunction() {
		return Easing{}, false
	}
	args := v.Children.Groups()
	if v.Str == "linear" {
		return linearEasing(args)
	}
	for _, a := range args {
		if len(a) != 1 {
			return Easing{}, false
		}
	}
	switch v.Str {
	case "cubic-bezier":
		if len(args) != 4 {
			return Easing{}, false
		}
		var n [4]float64
		for i, a := range args {
			if a[0].Kind != syntax.Number {
				return Easing{}, false
			}
			n[i] = a[0].Num
		}
		if n[0] >= 0 && n[0] <= 1 && n[2] >= 0 && n[2] <= 1 {
			return bezier(n[0], n[1], n[2], n[3]), true
		}
	case "steps":
		if len(args) < 1 || len(args) > 2 {
			return Easing{}, false
		}
		n, ok := args[0][0].Integer()
		if !ok || n < 1 {
			return Easing{}, false
		}
		e := Easing{steps: n, jumpEnd: true}
		if len(args) == 2 {
			switch args[1].Keyword() {
			case "start", "jump-start":
				e.jumpStart, e.jumpEnd = true, false
			case "end", "jump-end":
			case "jump-none":
				if n < 2 {
					return Easing{}, false
				}
				e.jumpEnd = false
			case "jump-both":
				e.jumpStart = true
			default:
				return Easing{}, false
			}
		}
		return e, true
	}
	return Easing{}, false
}

// Composite selects how a keyframe contributes to its property's effect stack.
type Composite uint8

const (
	Replace Composite = iota
	Add
	Accumulate
)

func ParseComposite(v Value) (Composite, bool) {
	if v.Kind != syntax.Ident {
		return Replace, false
	}
	switch syntax.ASCIILower(v.Str) {
	case "replace":
		return Replace, true
	case "add":
		return Add, true
	case "accumulate":
		return Accumulate, true
	}
	return Replace, false
}

// MotionSpec describes one animation-name or transition-property list item.
type MotionSpec struct {
	Name                        string
	Duration, Delay, Iterations float64
	Ease                        Easing
	Direction, Fill             string
	Paused, AllowDiscrete       bool
	Composition                 Composite
}

var animationFields = []string{"animation-name", "animation-duration", "animation-timing-function", "animation-delay", "animation-iteration-count", "animation-direction", "animation-fill-mode", "animation-play-state"}
var animationListFields = append(append([]string(nil), animationFields...), "animation-composition")
var transitionFields = []string{"transition-property", "transition-duration", "transition-timing-function", "transition-delay", "transition-behavior"}
var motionDefaults = map[string]Value{
	"transition-behavior": keyword("normal"), "animation-composition": keyword("replace"),
	"animation-name": keyword("none"), "transition-property": keyword("all"),
	"animation-duration": {Kind: syntax.Dimension, Str: "0s", Unit: "s"}, "transition-duration": {Kind: syntax.Dimension, Str: "0s", Unit: "s"},
	"animation-delay": {Kind: syntax.Dimension, Str: "0s", Unit: "s"}, "transition-delay": {Kind: syntax.Dimension, Str: "0s", Unit: "s"},
	"animation-timing-function": keyword("ease"), "transition-timing-function": keyword("ease"),
	"animation-iteration-count": {Kind: syntax.Number, Str: "1", Num: 1}, "animation-direction": keyword("normal"), "animation-fill-mode": keyword("none"), "animation-play-state": keyword("running"),
}

func IsMotionControl(name string) bool {
	_, ok := motionDefaults[name]
	return ok || name == "transition" || name == "animation"
}

func motionTime(t Value) (float64, bool) {
	if t.Kind == syntax.Dimension {
		switch t.Unit {
		case "s":
			return t.Num, true
		case "ms":
			return t.Num / 1000, true
		}
	}
	return 0, false
}

func assignMotion(s *MotionSpec, prop string, t Value) bool {
	k := strings.ToLower(t.Str)
	switch prop {
	case "animation-name", "transition-property":
		if t.Kind != syntax.Ident && !(prop == "animation-name" && t.Kind == syntax.String) {
			return false
		}
		if t.Kind == syntax.Ident {
			switch k {
			case "inherit", "initial", "unset", "revert", "revert-layer", "default":
				return false
			}
		}
		s.Name = t.Str
		if prop == "transition-property" || t.Kind == syntax.Ident && k == "none" {
			s.Name = k
		}
		return true
	case "animation-duration", "transition-duration", "animation-delay", "transition-delay":
		n, ok := motionTime(t)
		if !ok {
			return false
		}
		if strings.HasSuffix(prop, "duration") {
			s.Duration = n
			return n >= 0
		}
		s.Delay = n
		return true
	case "animation-timing-function", "transition-timing-function":
		e, ok := timing(t)
		s.Ease = e
		return ok
	case "animation-iteration-count":
		if t.Kind == syntax.Ident && k == "infinite" {
			s.Iterations = math.Inf(1)
			return true
		}
		s.Iterations = t.Num
		return t.Kind == syntax.Number && t.Num >= 0
	case "animation-composition":
		var ok bool
		s.Composition, ok = ParseComposite(t)
		return ok
	case "transition-behavior":
		s.AllowDiscrete = k == "allow-discrete"
		return t.Kind == syntax.Ident && (s.AllowDiscrete || k == "normal")
	case "animation-direction":
		s.Direction = k
		return t.Kind == syntax.Ident && (k == "normal" || k == "alternate" || k == "reverse" || k == "alternate-reverse")
	case "animation-fill-mode":
		s.Fill = k
		return t.Kind == syntax.Ident && (k == "none" || k == "forwards" || k == "backwards" || k == "both")
	case "animation-play-state":
		s.Paused = k == "paused"
		return t.Kind == syntax.Ident && (k == "paused" || k == "running")
	}
	return false
}

func motionLonghands(r Rule) ([]Rule, bool) {
	fields := animationFields
	if r.Property == "transition" {
		fields = transitionFields
	}
	out := make([]Rule, len(fields))
	for i, f := range fields {
		out[i] = r
		out[i].Property = f
		out[i].Values = nil
	}
	switch r.Values.Keyword() {
	case "initial", "unset", "inherit", "revert", "revert-layer":
		for i := range out {
			out[i].Values = r.Values
		}
		return out, true
	}
	groups := r.Values.Groups()
	for gi, g := range groups {
		if len(g) == 0 {
			return nil, false
		}
		var picked [8]Value
		var used [8]bool
		for _, t := range g {
			slot := -1
			if _, ok := motionTime(t); ok {
				slot = 1
				if used[slot] {
					slot = 3
				}
			} else {
				for i := 2; i < len(fields); i++ {
					if !used[i] && assignMotion(&MotionSpec{}, fields[i], t) {
						slot = i
						break
					}
				}
				if slot < 0 {
					slot = 0
				}
			}
			if used[slot] || !assignMotion(&MotionSpec{}, fields[slot], t) {
				return nil, false
			}
			used[slot], picked[slot] = true, t
		}
		for i, f := range fields {
			if !used[i] {
				picked[i] = motionDefaults[f]
			}
			if r.Property == "transition" && i == 0 && len(groups) > 1 && strings.EqualFold(picked[i].Str, "none") {
				return nil, false
			}
			if gi > 0 {
				out[i].Values = append(out[i].Values, Value{Kind: syntax.Comma, Str: ","})
			}
			out[i].Values = append(out[i].Values, picked[i])
		}
	}
	return out, len(groups) > 0
}

func ValidateMotion(prop string, v Values) error {
	switch v.Keyword() {
	case "initial", "inherit", "unset", "revert", "revert-layer":
		return nil
	}
	if !validMotion(prop, v) {
		return fmt.Errorf("invalid %s: %s", prop, v.CSS())
	}
	return nil
}

func validMotion(prop string, v Values) bool {
	if prop == "animation" || prop == "transition" {
		_, ok := motionLonghands(Rule{Property: prop, Values: v})
		return ok
	}
	groups := v.Groups()
	for _, g := range groups {
		if len(g) != 1 || !assignMotion(&MotionSpec{}, prop, g[0]) {
			return false
		}
		if prop == "transition-property" && len(groups) > 1 && g.Keyword() == "none" {
			return false
		}
	}
	return len(groups) > 0
}

// MotionList repeats shorter longhand lists to the length of the naming list.
func MotionList(rules []Rule, transition bool) []MotionSpec {
	fields := animationListFields
	if transition {
		fields = transitionFields
	}
	var lists [9][]Values
	has := false
	for _, r := range rules {
		for i, name := range fields {
			if r.Property == name {
				lists[i] = r.Values.Groups()
				has = true
			}
		}
	}
	if !has {
		return nil
	}
	out := make([]MotionSpec, max(1, len(lists[0])))
	for i := range out {
		for j, f := range fields {
			v := motionDefaults[f]
			if l := lists[j]; len(l) > 0 {
				group := l[i%len(l)]
				if len(group) == 1 && assignMotion(&out[i], f, group[0]) {
					continue
				}
			}
			assignMotion(&out[i], f, v)
		}
	}
	return out
}

func (s MotionSpec) Progress(local float64) (progress float64, applies, done, backwards bool) {
	active := local - s.Delay
	duration := s.Duration * s.Iterations
	if s.Duration == 0 {
		duration = 0
	}
	done = active >= duration
	if active < 0 && s.Fill != "both" && s.Fill != "backwards" {
		return 0, false, false, false
	}
	if done && s.Fill != "both" && s.Fill != "forwards" {
		return 0, false, true, false
	}
	var total float64
	if done {
		total = s.Iterations
		if math.IsInf(total, 1) {
			total = 1
		}
	} else if active > 0 && s.Duration > 0 {
		total = active / s.Duration
	}
	iteration := math.Floor(total)
	progress = total - iteration
	if done && progress == 0 && total > 0 {
		iteration--
		progress = 1
	}
	reverse := s.Direction == "reverse" || s.Direction == "alternate-reverse"
	if (s.Direction == "alternate" || s.Direction == "alternate-reverse") && math.Mod(iteration, 2) == 1 {
		reverse = !reverse
	}
	if reverse {
		progress = 1 - progress
	}
	return progress, true, done, (active < 0 && !reverse) || (done && reverse)
}
