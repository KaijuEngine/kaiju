// Copyright (c) 2015-present Brent Farris. MIT License.
package lighting_workspace

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/editor/gibake"
	"kaijuengine.com/rendering/lighting"
)

func (w *Workspace) refreshQuality(g lighting.BakedGI) {
	g = g.Defaults("")
	w.el("bakeQuality").UI.ToSelect().PickOptionWithoutEvent(slices.Index(probeQualities, g.Quality()))
	depth := "bounces"
	if g.Bounces == 1 {
		depth = "bounce"
	}
	w.el("bakeHint").InnerLabel().SetText(fmt.Sprintf("%d samples  ·  %d %s  ·  %.2g m spacing", g.Samples, g.Bounces, depth, g.Spacing))
}

func (w *Workspace) ProbeSection() (string, string) {
	_, platform := w.scope()
	if !w.el("probesTab").HasClass("active") {
		return "", platform
	}
	if w.probes.section == "" {
		return "main", platform
	}
	return w.probes.section, platform
}

func (w *Workspace) probeSection(section string) {
	for _, name := range []string{"Main", "Quality", "Review"} {
		id := "bake" + name
		if strings.EqualFold(section, name) {
			w.Doc.SetElementClasses(w.el(id+"Group"), "group")
			w.Doc.SetElementClasses(w.el(id+"Tab"), "tab", "active")
		} else {
			w.Doc.SetElementClasses(w.el(id+"Group"), "group", "hidden")
			w.Doc.SetElementClasses(w.el(id+"Tab"), "tab")
		}
	}
	w.probes.section = section
	w.el("controls").UI.ToPanel().SetScrollY(0)
	w.refreshMarkers()
}

func (w *Workspace) resetLayout() {
	s := &w.probes
	s.issues, s.issue, s.inspected = nil, 0, false
	s.classes, s.offset = nil, 0
	w.el("bakeLayout").InnerLabel().SetText(w.Host.Messages.Label("editor.lightstatus.inspectThePlannedLayoutBeforeTracing", "Inspect the planned layout before tracing."))
	w.el("bakeEntities").InnerLabel().SetText(w.Host.Messages.Label("editor.lightstatus.inspectLayoutToListContributors", "Inspect layout to list contributors."))
	w.el("bakeContributorNav").UI.Hide()
	w.ed.StageView().HideProbeLayout()
	w.refreshIssues()
	w.refreshMarkers()
}

func (w *Workspace) refreshMarkers() {
	d := w.ed.StageView().ProbeDisplay()
	w.el("bakeMarkers").UI.ToCheckbox().SetCheckedWithoutEvent(d.Enabled)
	label := "Cyan · Base    Gold · Dense    Violet · Coarse"
	if d.Enabled {
		label = fmt.Sprintf("%d of %d probes shown\n", d.Shown, d.Total) + label
	}
	if l := w.el("bakeLegend").InnerLabel(); l.Text() != label {
		l.SetText(label)
	}
}

func (w *Workspace) refreshIssues() {
	s := &w.probes
	n := len(s.issues)
	if n == 0 && (len(s.warnings) == 0 || s.inspected) {
		w.Doc.SetElementClasses(w.el("bakeIssues"), "group", "hidden")
		return
	}
	w.Doc.SetElementClasses(w.el("bakeIssues"), "group")
	w.el("bakeIssueNav").UI.SetVisibility(n > 1)
	label := fmt.Sprintf("Review bake warnings (%d)", len(s.warnings))
	tip := strings.Join(s.warnings, "\n")
	if n > 0 {
		issue := s.issues[s.issue]
		label = fmt.Sprintf("Locate  %d/%d   ·   %s", s.issue+1, n, issue.Message)
		if n == 1 {
			label = "Locate  ·  " + issue.Message
		}
		tip = "Frame the affected area in red and show probe spacing."
		for _, e := range w.ed.StageView().Manager().Entities() {
			if e.StageData.Description.Id == issue.Entity {
				tip = e.Name() + " · " + tip
				if n == 1 && len(e.Name()) > 0 && len(e.Name())+len(issue.Message) <= 32 {
					label = "Locate " + e.Name() + "  ·  " + issue.Message
				}
				break
			}
		}
	}
	w.el("bakeWarning").InnerLabel().SetText(label)
	w.el("bakeWarning").SetAttribute("title", tip)
}

// ShowProbeSection is shared by the Lighting inspector and live automation.
func (w *Workspace) ShowProbeSection(section, platform string, plan *gibake.Plan, focus string) {
	stage := w.ed.StageView().Manager().StageId()
	if current, p := w.scope(); current != stage || p != platform {
		w.selectScope(stage, platform)
		w.refresh()
	}
	if !w.el("probesTab").HasClass("active") {
		w.panel("probes")
	}
	w.probeSection(section)
	if plan == nil {
		return
	}
	s := &w.probes
	s.inspected = true
	s.revision = w.ed.History().Revision()
	s.classes, s.offset = plan.Classifications, 0
	s.issues, s.issue = plan.Issues, 0
	for i, issue := range s.issues {
		if issue.ID == focus {
			s.issue = i
			break
		}
	}
	w.showClassifications()
	summary := fmt.Sprintf("%d planned probes · %d regions · %.2f m spacing", len(plan.Positions), plan.RegionCount, plan.Spacing)
	details := fmt.Sprintf("%s\n%.2f MiB CPU + GPU · %.2f MiB on disk", summary, float64(plan.MemoryBytes)/(1<<20), float64(plan.ArchiveBytes)/(1<<20))
	for _, msg := range plan.Warnings {
		details += "\n" + msg
	}
	for _, msg := range s.warnings {
		if !slices.Contains(plan.Warnings, msg) {
			details += "\nLast bake · " + msg
		}
	}
	w.el("bakeLayout").InnerLabel().SetText(details)
	w.probeMessage(summary)
	w.refreshIssues()
}

func (w *Workspace) reviewAction(action string) {
	s := &w.probes
	v := w.ed.StageView()
	_, platform := w.scope()
	if action == "markers" && !w.el("bakeMarkers").UI.ToCheckbox().IsChecked() {
		v.HideProbeLayout()
		w.refreshMarkers()
		return
	}
	if action == "nextIssue" || action == "prevIssue" {
		if n := len(s.issues); n > 0 {
			step := 1
			if action == "prevIssue" {
				step = -1
			}
			s.issue = (s.issue + n + step) % n
			w.refreshIssues()
		}
		return
	}
	focus := ""
	if action == "focus" && len(s.issues) > 0 {
		focus = s.issues[s.issue].ID
	}
	plan, err := v.PlanGI(context.Background(), platform)
	if err != nil {
		w.resetLayout()
		w.probeMessage(err.Error())
		return
	}
	if action == "focus" && focus == "" && len(plan.Issues) > 0 {
		focus = plan.Issues[0].ID
	}
	w.ShowProbeSection("review", platform, plan, focus)
	if action == "markers" || focus != "" || v.ProbeDisplay().Enabled {
		if err := v.ShowProbeLayout(platform, plan, focus); err != nil {
			w.probeMessage(err.Error())
		}
		w.refreshMarkers()
	}
}
