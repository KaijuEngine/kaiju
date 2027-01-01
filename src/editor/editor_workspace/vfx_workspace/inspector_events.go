package vfx_workspace

import (
	"slices"
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// Set dependent fields in one edit so changing geometry always produces a
// valid intermediate shape. Keep the previous contact material and center.
func setCollider(c *vfx.Collision, id, value string) {
	if id == "Response" {
		if value == "bounce" && c.Response != value && c.Restitution == 0 {
			c.Restitution = .5
		}
		c.Response = value
		return
	}
	if c.Shape == value {
		return
	}
	c.Shape = value
	c.Radius, c.Normal, c.HalfExtents = 0, matrix.Vec3{}, matrix.Vec3{}
	switch value {
	case "":
		*c = vfx.Collision{}
	case "plane":
		c.Normal = matrix.Vec3Up()
	case "sphere":
		c.Radius = 1
	case "box":
		c.HalfExtents = matrix.Vec3One()
	case "scene":
		c.Center = matrix.Vec3{}
	case "depth":
		c.Center = matrix.Vec3{}
		if c.Response == "" || c.Response == "kill" {
			c.Response, c.Restitution = "bounce", .5
		}
	}
}

func (w *Workspace) eventSources(kind string) []string {
	// Selecting a non-trigger event must commit a valid source in the same
	// edit. A dependent layer can appear first in the user's track order.
	f := w.model.Effect()
	blocked := map[string]bool{f.Layers[w.selected].Name: true}
	var dependsOnReceiver func(string) bool
	dependsOnReceiver = func(name string) bool {
		if found, ok := blocked[name]; ok {
			return found
		}
		l, ok := f.Layer(name)
		if !ok {
			return false
		}
		kind, parent, _ := strings.Cut(l.Attach, ":")
		dependent := (kind == "layer" || kind == "end" || kind == "particle") && dependsOnReceiver(parent)
		for _, event := range l.Events {
			if event.Source != "" && dependsOnReceiver(event.Source) {
				dependent = true
				break
			}
		}
		blocked[name] = dependent
		return dependent
	}
	var names []string
	for i := range f.Layers {
		l := &f.Layers[i]
		if l.Space == "local" || l.Appearance.Shape == "beam" || l.Appearance.Shape == "ribbon" || dependsOnReceiver(l.Name) {
			continue
		}
		if kind != "collision" || l.Collision.Shape != "" {
			names = append(names, l.Name)
		}
	}
	return names
}

func (w *Workspace) setEventKind(r *vfx.Event, kind string) error {
	if r.On == kind {
		return nil
	}
	if kind == "trigger" {
		*r = vfx.Event{On: kind, Name: "release", Count: r.Count}
		return nil
	}
	names := w.eventSources(kind)
	if len(names) == 0 {
		if kind == "collision" {
			return localization.Errorf("set a collider on another layer first")
		}
		return localization.Errorf("add a world-space particle layer to use as the source")
	}
	if !slices.Contains(names, r.Source) {
		r.Source = names[0]
	}
	r.On, r.Name, r.Threshold = kind, "", 0
	switch kind {
	case "threshold":
		r.Threshold = .5
	case "distance":
		r.Threshold = 1
	}
	return nil
}

func (w *Workspace) refreshEvents(l *vfx.Layer) {
	c := &l.Collision
	w.fx("ColliderFields").UI.SetVisibility(c.Shape != "")
	w.fx("CenterRow").UI.SetVisibility(c.Shape != "scene" && c.Shape != "depth")
	w.fx("SceneHint").UI.SetVisibility(c.Shape == "scene")
	w.fx("DepthHint").UI.SetVisibility(c.Shape == "depth")
	w.fx("NormalRow").UI.SetVisibility(c.Shape == "plane")
	w.fx("SphereRow").UI.SetVisibility(c.Shape == "sphere")
	w.fx("ExtentRow").UI.SetVisibility(c.Shape == "box")
	w.fx("BounceRow").UI.SetVisibility(c.Response == "bounce")
	w.fx("FrictionRow").UI.SetVisibility(c.Response == "bounce" || c.Response == "slide")

	s := &w.inspector
	s.event = w.showPage("Event", s.event, len(l.Events))
	w.fx("EventFields").UI.SetVisibility(len(l.Events) > 0)
	if len(l.Events) == 0 {
		return
	}
	r := l.Events[s.event]
	w.fx("SourceRow").UI.SetVisibility(r.On != "trigger")
	w.fx("TriggerRow").UI.SetVisibility(r.On == "trigger")
	w.fx("EventVelocityRow").UI.SetVisibility(r.On != "trigger")
	w.fx("ThresholdRow").UI.SetVisibility(r.On == "threshold" || r.On == "distance")
	label := w.Host.Messages.Label("editor.vfx.age01", "Age (0–1)")
	help := w.Host.Messages.Label("editor.vfx.inspector.fireOnceWhenASourceParticle", "Fire once when a source particle crosses this fraction of its lifetime. For example, 0.5 means halfway from birth to death.")
	if r.On == "distance" {
		label = w.Host.Messages.Label("editor.vfx.spacing", "Spacing")
		help = w.Host.Messages.Label("editor.vfx.inspector.fireEachTimeASourceParticle", "Fire each time a source particle travels this many world units. Smaller spacing produces a denser trail.")
	}
	w.fx("ThresholdLabel").InnerLabel().SetText(label)
	w.fx("ThresholdRow").SetAttribute("title", help)
	if r.On == "trigger" {
		return
	}
	if names := w.eventSources(r.On); !slices.Equal(names, s.eventSources) {
		picker := w.fx("EventSource").UI.ToSelect()
		picker.ClearOptions()
		for _, name := range names {
			picker.AddOption(name, name)
		}
		s.eventSources = names
	}
}
