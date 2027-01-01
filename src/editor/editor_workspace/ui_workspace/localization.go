package ui_workspace

import "kaijuengine.com/localization"

// Only localize presentation. Requirement kinds, CSS properties and stored values
// retain their canonical identifiers in scenarios, authoring documents and scripts.
func studioTerm(m *localization.Messages, value string) string {
	switch value {
	case "visible":
		return m.Label("editor.studio.termVisible", "Visible")
	case "absent":
		return m.Label("editor.studio.termAbsent", "Absent")
	case "hit":
		return m.Label("editor.studio.termHit", "Hit test")
	case "reachable":
		return m.Label("editor.studio.termReachable", "Keyboard access")
	case "separate":
		return m.Label("editor.studio.termSeparate", "No overlap")
	case "inside":
		return m.Label("editor.studio.termInside", "Inside")
	case "safe":
		return m.Label("editor.studio.termSafe", "Safe inset")
	case "accessible":
		return m.Label("editor.studio.termAccessible", "Accessibility")
	case "performance":
		return m.Label("editor.studio.termPerformance", "Performance")
	case "visual":
		return m.Label("editor.studio.termVisual", "Image comparison")
	case "metric":
		return m.Label("editor.studio.termMetric", "Metric")
	case "measure":
		return m.Label("editor.studio.termMeasure", "Measurement")
	case "element":
		return m.Label("editor.studio.termElement", "Element")
	case "children":
		return m.Label("editor.studio.termChildren", "Children")
	case "text":
		return m.Label("editor.studio.termText", "Text")
	case "attribute":
		return m.Label("editor.studio.termAttribute", "Attribute")
	case "prop":
		return m.Label("editor.studio.termProp", "Property")
	case "style":
		return m.Label("editor.studio.termStyle", "Style")
	case "selector":
		return m.Label("editor.studio.termSelector", "Selector")
	case "value":
		return m.Label("editor.studio.termValue", "Value")
	case "resolved":
		return m.Label("editor.studio.termResolved", "Resolved")
	case "path":
		return m.Label("editor.studio.termPath", "Path")
	case "source":
		return m.Label("editor.studio.termSource", "Source")
	case "origin":
		return m.Label("editor.studio.termOrigin", "Origin")
	case "important":
		return m.Label("editor.studio.termImportant", "Important")
	case "processor-tested":
		return m.Label("editor.studio.termProcessortested", "Processor tested")
	case "unsupported":
		return m.Label("editor.studio.termUnsupported", "Unsupported")
	case "string":
		return m.Label("editor.studio.termString", "String")
	case "integer":
		return m.Label("editor.studio.termInteger", "Integer")
	case "number":
		return m.Label("editor.studio.termNumber", "Number")
	case "bool":
		return m.Label("editor.studio.termBool", "Boolean")
	case "texture":
		return m.Label("editor.studio.termTexture", "Texture")
	case "object":
		return m.Label("editor.studio.termObject", "Object")
	case "list":
		return m.Label("editor.studio.termList", "List")
	case "enum":
		return m.Label("editor.studio.termEnum", "Enumeration")
	case "frameMs":
		return m.Label("editor.studio.termFrameMs", "Frame (ms)")
	case "peakMs":
		return m.Label("editor.studio.termPeakMs", "Peak (ms)")
	case "updateMs":
		return m.Label("editor.studio.termUpdateMs", "Update (ms)")
	case "renderMs":
		return m.Label("editor.studio.termRenderMs", "Render (ms)")
	case "allocBytes":
		return m.Label("editor.studio.termAllocBytes", "Allocated bytes")
	case "action":
		return m.Label("editor.studio.reportAction", "Action")
	case "focus":
		return m.Label("editor.studio.reportFocus", "Focus")
	case "unverified":
		return m.Label("editor.studio.reportUnverified", "Unverified")
	case "css":
		return "CSS"
	case "hud":
		return "HUD"
	default:
		return value
	}
}

func (w *UIWorkspace) studioMessages() *localization.Messages {
	if w.Host == nil {
		return nil
	}
	return w.Host.Messages
}
