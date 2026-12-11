package document

import "kaijuengine.com/engine/ui/markup/css/style"

// The order also determines simultaneous transitionrun events on this element.
type motionDescriptor struct {
	name       string
	kind       motionKind
	initial    string
	shorthands [3]string
}

var motionProperties = [...]motionDescriptor{
	{"color", colorMotion, "currentcolor", [3]string{}},
	{"background-color", colorMotion, "transparent", [3]string{"background"}},
	{"border-top-color", colorMotion, "currentcolor", [3]string{"border", "border-color", "border-top"}},
	{"border-right-color", colorMotion, "currentcolor", [3]string{"border", "border-color", "border-right"}},
	{"border-bottom-color", colorMotion, "currentcolor", [3]string{"border", "border-color", "border-bottom"}},
	{"border-left-color", colorMotion, "currentcolor", [3]string{"border", "border-color", "border-left"}},
	{"opacity", numberMotion, "1", [3]string{}},
	{"margin-top", lengthMotion, "0px", [3]string{"margin"}},
	{"margin-right", lengthMotion, "0px", [3]string{"margin"}},
	{"margin-bottom", lengthMotion, "0px", [3]string{"margin"}},
	{"margin-left", lengthMotion, "0px", [3]string{"margin"}},
	{"padding-top", lengthMotion, "0px", [3]string{"padding"}},
	{"padding-right", lengthMotion, "0px", [3]string{"padding"}},
	{"padding-bottom", lengthMotion, "0px", [3]string{"padding"}},
	{"padding-left", lengthMotion, "0px", [3]string{"padding"}},
	{"width", lengthMotion, "auto", [3]string{}},
	{"height", lengthMotion, "auto", [3]string{}},
	{"min-width", lengthMotion, "auto", [3]string{}},
	{"min-height", lengthMotion, "auto", [3]string{}},
	{"max-width", lengthMotion, "none", [3]string{}},
	{"max-height", lengthMotion, "none", [3]string{}},
	{"top", lengthMotion, "auto", [3]string{"inset"}},
	{"right", lengthMotion, "auto", [3]string{"inset"}},
	{"bottom", lengthMotion, "auto", [3]string{"inset"}},
	{"left", lengthMotion, "auto", [3]string{"inset"}},
	{"row-gap", lengthMotion, "normal", [3]string{"gap"}},
	{"column-gap", lengthMotion, "normal", [3]string{"gap"}},
	{"border-top-width", lengthMotion, "medium", [3]string{"border", "border-width", "border-top"}},
	{"border-right-width", lengthMotion, "medium", [3]string{"border", "border-width", "border-right"}},
	{"border-bottom-width", lengthMotion, "medium", [3]string{"border", "border-width", "border-bottom"}},
	{"border-left-width", lengthMotion, "medium", [3]string{"border", "border-width", "border-left"}},
	{"border-top-left-radius", pairMotion, "0px", [3]string{"border-radius"}},
	{"border-top-right-radius", pairMotion, "0px", [3]string{"border-radius"}},
	{"border-bottom-right-radius", pairMotion, "0px", [3]string{"border-radius"}},
	{"border-bottom-left-radius", pairMotion, "0px", [3]string{"border-radius"}},
	{"font-size", lengthMotion, "medium", [3]string{"font"}},
	{"transform-origin", pairMotion, "50% 50%", [3]string{}},
	{"translate", transformMotion, "none", [3]string{}},
	{"rotate", transformMotion, "none", [3]string{}},
	{"scale", transformMotion, "none", [3]string{}},
	{"transform", transformMotion, "none", [3]string{}},
	{"visibility", visibilityMotion, "visible", [3]string{}},
	{"display", displayMotion, "inline", [3]string{}},
	{"box-shadow", discreteMotion, "none", [3]string{}},
}

var propertyIndex = make(map[string]int, len(motionProperties))
var inheritedFontSize = style.ParseValues("100%")
var initialMotion = make(map[string]style.Values, len(motionProperties))

func init() {
	for i, p := range motionProperties {
		propertyIndex[p.name] = i
		initialMotion[p.name] = style.ParseValues(p.initial)
	}
}

func propertyKind(name string) motionKind {
	if i, ok := propertyIndex[name]; ok {
		return motionProperties[i].kind
	}
	return discreteMotion
}

func initialValues(name string) style.Values { return initialMotion[name] }

func (p *motionDescriptor) transition(specs []style.MotionSpec) *style.MotionSpec {
	for i := len(specs) - 1; i >= 0; i-- {
		if p.matches(specs[i].Name) {
			return &specs[i]
		}
	}
	return nil
}

func (p *motionDescriptor) matches(filter string) bool {
	if filter == "all" || filter == p.name {
		return true
	}
	for _, g := range p.shorthands {
		if g != "" && g == filter {
			return true
		}
	}
	return false
}
