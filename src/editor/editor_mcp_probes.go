// Copyright (c) 2015-present Brent Farris. MIT License.
package editor

import (
	"context"
	"errors"
	"runtime"

	"kaijuengine.com/automation/renderdiag"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/gibake"
	"kaijuengine.com/rendering/lighting"
)

type probeInspector interface {
	ProbeSection() (string, string)
	ShowProbeSection(section, platform string, plan *gibake.Plan, focus string)
}

func (ed *Editor) probeViewport(ctx context.Context, name string, args session.Args) (any, error) {
	v := &ed.stageView
	panel, inLighting := ed.currentWorkspace.(probeInspector)
	if !inLighting && (ed.currentWorkspace == nil || ed.currentWorkspace.ID() != "stage") {
		return nil, errors.New("open Stage or Lighting to inspect GI probes")
	}
	_, platform := ed.host.LightingProfiles.Scope(v.Manager().StageId(), runtime.GOOS)
	section := ""
	if inLighting {
		section, platform = panel.ProbeSection()
	}
	if name == "viewport.gi_status" {
		if len(args) != 0 {
			return nil, errors.New("viewport.gi_status takes no arguments")
		}
		state := v.ProbeDisplay()
		if state.Enabled {
			platform = state.Platform
		}
		return session.Args{"enabled": state.Enabled, "platform": platform, "section": section, "focus": state.Focus, "shown": state.Shown, "total": state.Total}, nil
	}
	q := struct {
		Enabled                  *bool
		Platform, Focus, Section string
	}{Platform: platform}
	if err := renderdiag.Decode(args, &q); err != nil {
		return nil, err
	}
	if !lighting.ValidPlatform(q.Platform) {
		return nil, errors.New("invalid GI platform")
	}
	if q.Section != "" && (!inLighting || q.Section != "main" && q.Section != "quality" && q.Section != "review") {
		return nil, errors.New("open Lighting and specify main, quality or review")
	}
	if q.Enabled == nil && q.Focus == "" && q.Section == "" {
		return nil, errors.New("specify enabled, focus or section")
	}
	if q.Focus != "" && q.Enabled != nil && !*q.Enabled {
		return nil, errors.New("cannot focus a hidden overlay")
	}
	show := q.Focus != "" || q.Enabled != nil && *q.Enabled
	var plan *gibake.Plan
	if show || q.Section == "review" {
		var err error
		plan, err = v.PlanGI(ctx, q.Platform)
		if err != nil {
			return nil, err
		}
		if _, err := plan.FocusIssue(q.Focus); err != nil {
			return nil, err
		}
	}
	if inLighting && (show || q.Section != "") {
		if q.Section == "" {
			q.Section = "review"
		}
		panel.ShowProbeSection(q.Section, q.Platform, plan, q.Focus)
	}
	if show {
		if err := v.ShowProbeLayout(q.Platform, plan, q.Focus); err != nil {
			return nil, err
		}
	} else if q.Enabled != nil {
		v.HideProbeLayout()
	}
	return ed.probeViewport(ctx, "viewport.gi_status", nil)
}
