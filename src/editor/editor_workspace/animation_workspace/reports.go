package animation_workspace

import (
	"fmt"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/localization"
)

// Build display text from structured measurements. Keep automation reports,
// authored check names, event identifiers and property paths unchanged.
func (w *Workspace) recipeName(key string) string {
	switch key {
	case "overshoot":
		return w.messages().Label("editor.anim.overshoot", "Overshoot")
	case "anticipation":
		return w.messages().Label("editor.anim.anticipation", "Anticipation")
	case "bounce":
		return w.messages().Label("editor.anim.bounce", "Bounce")
	case "settle":
		return w.messages().Label("editor.anim.settle", "Settle")
	case "stagger":
		return w.messages().Label("editor.anim.stagger", "Stagger")
	case "mirror":
		return w.messages().Label("editor.anim.mirror", "Mirror")
	case "reverse":
		return w.messages().Label("editor.anim.reverse", "Reverse")
	case "smooth":
		return w.messages().Label("editor.anim.smooth", "Smooth")
	case "loop":
		return w.messages().Label("editor.anim.loop", "Loop")
	case "normalize":
		return w.messages().Label("editor.anim.normalize", "Normalize")
	}
	return key
}

func (w *Workspace) checkLabel(key string) string {
	switch key {
	case "loop":
		return w.messages().Label("editor.anim.loopValueGap", "Loop · value gap")
	case "velocity":
		return w.messages().Label("editor.anim.loopVelocityGap", "Loop · velocity gap")
	case "value":
		return w.messages().Label("editor.anim.channelValue", "Channel value")
	case "min":
		return w.messages().Label("editor.anim.channelMinimum", "Channel minimum")
	case "max":
		return w.messages().Label("editor.anim.channelMaximum", "Channel maximum")
	case "point":
		return w.messages().Label("editor.anim.worldCoordinate", "World coordinate")
	case "speed":
		return w.messages().Label("editor.anim.peakPointSpeed", "Peak point speed")
	case "clearance":
		return w.messages().Label("editor.anim.pointClearance", "Point clearance")
	case "cue":
		return w.messages().Label("editor.anim.cueTime", "Cue time")
	case "order":
		return w.messages().Label("editor.anim.cueOrder", "Cue order")
	}
	return key
}

func (w *Workspace) checkDetails(c authoring.AnimationCheckResult) string {
	for _, prefix := range []string{"missing marker ", "missing event ", "missing predecessor "} {
		if id, ok := strings.CutPrefix(c.Message, prefix); ok {
			switch prefix {
			case "missing marker ":
				return w.messages().FormatLabel("editor.animUI.missingMarker", "missing marker {name}", localization.Args{"name": id})
			case "missing event ":
				return w.messages().FormatLabel("editor.animUI.missingEvent", "missing event {name}", localization.Args{"name": id})
			default:
				return w.messages().FormatLabel("editor.animUI.missingPrevious", "missing predecessor {name}", localization.Args{"name": id})
			}
		}
	}
	if !strings.HasPrefix(c.Message, c.Kind+" ") {
		return w.diagnostic(c.Message)
	}
	op := "="
	switch c.Kind {
	case "min", "clearance":
		op = ">="
	case "max", "speed":
		op = "<="
	case "order":
		op = ">"
	}
	result := fmt.Sprintf("%s %.6g %s %.6g (%s)", w.checkLabel(c.Kind), c.Actual, op, c.Expected, w.messages().FormatLabel("editor.animUI.tolerance", "tolerance {value}", localization.Args{"value": fmt.Sprintf("%.4g", c.Tolerance)}))
	switch c.Kind {
	case "point", "value", "speed", "clearance":
		result += " " + w.messages().FormatLabel("editor.animUI.at", "at {time} s", localization.Args{"time": fmt.Sprintf("%.6g", c.Time)})
	}
	return result
}
func (w *Workspace) reportDetails(r authoring.AnimationReport) string {
	passed := 0
	for _, c := range r.Checks {
		if c.Passed {
			passed++
		}
	}
	var b strings.Builder
	b.WriteString(w.messages().FormatLabel("editor.animUI.summary", "Tracks {tracks} · Cues {cues} · Checks passed {passed}/{total}", localization.Args{"tracks": len(r.Tracks), "cues": len(r.Cues), "passed": passed, "total": len(r.Checks)}))
	if len(r.Path) > 0 {
		b.WriteString(" · " + w.messages().FormatLabel("editor.animUI.travel", "travel {distance} · peak {peak}/s", localization.Args{"distance": fmt.Sprintf("%.4g", r.Distance), "peak": fmt.Sprintf("%.4g", r.PeakSpeed)}))
	}
	for _, c := range r.Checks {
		status := w.messages().Label("editor.animUI.pass", "PASS")
		if !c.Passed {
			status = w.messages().Label("editor.animUI.fail", "FAIL")
		}
		fmt.Fprintf(&b, "\n%s  %s · %s", status, c.Name, w.checkDetails(c))
	}
	for _, t := range r.Tracks {
		name := strings.Trim(strings.Join([]string{t.Target, t.Component, t.Property, t.Axis}, "."), ".")
		fmt.Fprintf(&b, "\n%s  [%.4g, %.4g] · %s\n%s", strings.ReplaceAll(name, "..", "."), t.Min, t.Max, w.messages().FormatLabel("editor.animUI.trackValues", "start {start} to end {end} · loop gap {gap}", localization.Args{"start": fmt.Sprintf("%.4g", t.Start), "end": fmt.Sprintf("%.4g", t.End), "gap": fmt.Sprintf("%.4g", t.LoopGap)}), w.messages().FormatLabel("editor.animUI.velocity", "Velocity {start} to {end} · gap {gap}/s", localization.Args{"start": fmt.Sprintf("%.4g", t.StartVelocity), "end": fmt.Sprintf("%.4g", t.EndVelocity), "gap": fmt.Sprintf("%.4g", t.VelocityGap)}))
	}
	for _, q := range r.Cues {
		fmt.Fprintf(&b, "\n%.5g s · %s.%s", q.Time, strings.TrimPrefix(q.Target+" / "+q.Component, " / "), q.Event)
	}
	return b.String()
}

func (w *Workspace) comparisonDetails(r authoring.AnimationComparison) string {
	summary := w.messages().FormatLabel("editor.animUI.improvements", "{better} improved · {worse} regressed · duration {delta} s", localization.Args{"better": len(r.Improvements), "worse": len(r.Regressions), "delta": fmt.Sprintf("%+.4g", r.DurationDelta)})
	if len(r.Base.Path) > 0 {
		summary += " · " + w.messages().FormatLabel("editor.animUI.separation", "max separation {distance} at {phase}%", localization.Args{"distance": fmt.Sprintf("%.4g", r.MaxSeparation), "phase": fmt.Sprintf("%.1f", 100*r.Phase)})
	}
	return summary + "\n" + w.messages().Label("editor.animUI.base", "Base") + " · " + w.reportDetails(r.Base) + "\n" + w.messages().Label("editor.animUI.candidate", "Candidate") + " · " + w.reportDetails(r.Candidate)
}
