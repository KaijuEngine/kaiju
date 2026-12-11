package css

import "kaijuengine.com/engine/ui/markup/css/style"

// DefaultCapabilities declares a screen/WebKit-selector compatibility profile,
// not a browser engine. Feature queries default to false: registration in the
// property map is not evidence of a working value implementation. A backend may
// opt in exact property/value pairs through Stylizer.Context.Supports.
func DefaultCapabilities() style.ConditionContext {
	return style.ConditionContext{MediaType: "screen", DPR: 1, WebKit: true}
}
