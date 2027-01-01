package material_workspace

import "strings"

// Fixed choices use translated captions and stable values. Never pass project
// names, parameter IDs, or other user-defined lists through this function.
func (w *Workspace) fixedCaption(value string) string {
	if name, ok := strings.CutPrefix(value, "Clip · "); ok {
		return w.fixedCaption("Clip") + " · " + name
	}
	switch value {
	case "Linear", "Nearest":
		return w.fixedCaption(strings.ToLower(value))
	case "wetness", "surface", "lighting", "motion", "vertex", "unlit":
		return libraryTerm(w.messages(), strings.ToUpper(value[:1])+value[1:])
	case "uv", "lut":
		return strings.ToUpper(value)
	case "Inspect":
		return w.messages().Label("editor.material.more.inspect", "Inspect")
	case "Sculpt":
		return w.messages().Label("editor.material.more.sculpt", "Sculpt")
	case "Paint":
		return w.messages().Label("editor.material.more.paint", "Paint")
	case "Gallery":
		return w.messages().Label("editor.material.more.gallery", "Gallery")
	case "Audition":
		return w.messages().Label("editor.material.more.audition", "Audition")
	case "Responses":
		return w.messages().Label("editor.material.more.responses", "Responses")
	case "Performance":
		return w.messages().Label("editor.material.more.performance", "Performance")
	case "Quality":
		return w.messages().Label("editor.material.more.quality", "Quality")
	case "step":
		return w.messages().Label("editor.material.more.step", "step")
	case "linear":
		return w.messages().Label("editor.material.more.linear", "linear")
	case "nearest":
		return w.messages().Label("editor.material.more.nearest", "nearest")
	case "smooth":
		return w.messages().Label("editor.material.more.smooth", "smooth")
	case "opaque":
		return w.messages().Label("editor.material.more.opaque", "opaque")
	case "masked":
		return w.messages().Label("editor.material.more.masked", "masked")
	case "transparent":
		return w.messages().Label("editor.material.more.transparent", "transparent")
	case "additive":
		return w.messages().Label("editor.material.more.additive", "additive")
	case "mix":
		return w.messages().Label("editor.material.more.mix", "mix")
	case "add":
		return w.messages().Label("editor.material.more.add", "add")
	case "multiply":
		return w.messages().Label("editor.material.more.multiply", "multiply")
	case "Rest pose":
		return w.messages().Label("editor.material.more.rest", "Rest pose")
	case "Stage pose":
		return w.messages().Label("editor.material.more.stagePose", "Stage pose")
	case "Static":
		return w.messages().Label("editor.material.more.static", "Static")
	case "Snapshot":
		return w.messages().Label("editor.material.more.snapshot", "Snapshot")
	case "Flipbook":
		return w.messages().Label("editor.material.more.flipbook", "Flipbook")
	case "Desktop":
		return w.messages().Label("editor.material.more.desktop", "Desktop")
	case "Handheld":
		return w.messages().Label("editor.material.more.handheld", "Handheld")
	case "Mobile":
		return w.messages().Label("editor.material.more.mobile", "Mobile")
	case "pack":
		return w.messages().Label("editor.material.more.packing", "pack")
	case "resize":
		return w.messages().Label("editor.material.more.resize", "resize")
	case "optional":
		return w.messages().Label("editor.material.more.optionalLayer", "optional")
	case "charge":
		return w.messages().Label("editor.material.more.charge", "charge")
	case "freeze":
		return w.messages().Label("editor.material.more.freeze", "freeze")
	case "damage":
		return w.messages().Label("editor.material.more.damage", "damage")
	case "corruption":
		return w.messages().Label("editor.material.more.corruption", "corruption")
	case "diffuse":
		return w.messages().Label("editor.material.more.diffuse", "diffuse")
	case "highlight":
		return w.messages().Label("editor.material.more.highlight", "highlight")
	case "rim":
		return w.messages().Label("editor.material.more.rim", "rim")
	case "Clip":
		return w.messages().Label("editor.material.more.clip", "Clip")
	case "shadow":
		return w.messages().Label("editor.material.more.shadow", "shadow")
	case "picking":
		return w.messages().Label("editor.material.more.picking", "picking")
	case "fragment":
		return w.messages().Label("editor.material.more.fragment", "fragment")
	case "Mesh GLSL":
		return w.messages().Label("editor.material.more.meshGLSL", "Mesh GLSL")
	case "Camera GLSL":
		return w.messages().Label("editor.material.more.cameraGLSL", "Camera GLSL")
	case "None":
		return w.messages().Label("editor.material.more.none", "None")
	case "Protect layer":
		return w.messages().Label("editor.material.more.protectLayer", "Protect layer")
	case "Protect node":
		return w.messages().Label("editor.material.more.protectNode", "Protect node")
	case "Protect group":
		return w.messages().Label("editor.material.more.protectGroup", "Protect group")
	case "Protect code":
		return w.messages().Label("editor.material.more.protectFunc", "Protect code")
	case "Protect value":
		return w.messages().Label("editor.material.more.protectControl", "Protect value")
	case "Lock outputs":
		return w.messages().Label("editor.material.more.lockOutputs", "Lock outputs")
	case "node":
		return w.messages().Label("editor.material.more.nodeKind", "node")
	case "layer":
		return w.messages().Label("editor.material.more.layerKind", "layer")
	case "parameter":
		return w.messages().Label("editor.material.more.paramKind", "parameter")
	case "group":
		return w.messages().Label("editor.material.more.groupKind", "group")
	case "function":
		return w.messages().Label("editor.material.more.funcKind", "function")
	case "Measure GPU time":
		return w.messages().Label("editor.material.more.measure", "Measure GPU time")
	case "Measure with and without layer":
		return w.messages().Label("editor.material.more.measureLayer", "Measure with and without layer")
	case "Bypass layer":
		return w.messages().Label("editor.material.more.bypassLayer", "Bypass layer")
	case "Off":
		return w.messages().Label("editor.material.more.off", "Off")
	case "Erase":
		return w.messages().Label("editor.material.more.erase", "Erase")
	case "loop":
		return w.messages().Label("editor.material.more.loop", "loop")
	case "root motion":
		return w.messages().Label("editor.material.more.rootMotion", "root motion")
	}
	return value
}
