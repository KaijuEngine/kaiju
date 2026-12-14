package vfx_workspace

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_overlay/color_picker"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// The inspector has a fixed number of controls even for a source with
// thousands of bursts. Only the current page is bound to the document.
type inspectorState struct {
	layer                            string
	burst, motion, key, point, event int
	channel                          string
	markers                          []string
	attachments                      []string
	eventSources                     []string
	drag                             *vfx.Layer
	peak                             matrix.Float
	parameters                       parameterInspector
}

func (w *Workspace) inspectorFuncs() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"fxFold": func(e *document.Element) {
			body := e.Parent.Value().Children[1].UI
			icon := e.Children[0].InnerLabel()
			if body.IsActive() {
				body.Hide()
				icon.SetText("\ue5cc")
			} else {
				body.Show()
				icon.SetText("\ue5cf")
			}
		},
		"fxSubmit":         w.submitInspector,
		"fxPage":           w.inspectorPage,
		"fxOrder":          w.orderMotion,
		"fxMesh":           func(*document.Element) { w.pickAsset("Mesh") },
		"fxClearMesh":      func(*document.Element) { w.editLayer(func(l *vfx.Layer) { l.Appearance.Mesh = "" }) },
		"fxProjectTexture": func(*document.Element) { w.pickAsset("Texture") },
		"fxTexture": func(e *document.Element) {
			w.editLayer(func(l *vfx.Layer) { setTexture(l, e.UI.ToSelect().Value()) })
		},
		"fxChannel": func(e *document.Element) {
			w.inspector.channel, w.inspector.key = e.UI.ToSelect().Value(), 0
			w.refreshInspector()
		},
		"fxColor":     w.pickColor,
		"fxGraphDown": w.graphDown,
		"fxGraphMove": w.graphMove,
		"fxGraphUp":   w.graphUp,
	}
}

func (w *Workspace) fx(id string) *document.Element {
	return w.element("fx" + id)
}

func (w *Workspace) inspectedLayer() *vfx.Layer {
	if w.model == nil || w.selected < 0 || w.selected >= len(w.model.Effect().Layers) {
		return nil
	}
	return &w.model.Effect().Layers[w.selected]
}

func (w *Workspace) editLayer(change func(*vfx.Layer)) {
	if l := w.inspectedLayer(); l != nil && l.Name == w.inspector.layer {
		w.edit(func(e *vfx.Effect) { change(&e.Layers[w.selected]) })
	}
}

func (s *inspectorState) fields(l *vfx.Layer) map[string]any {
	a, e := &l.Appearance, &l.Emission
	fields := map[string]any{
		"Name": &l.Name, "Rate": &l.Rate, "Capacity": &l.Capacity,
		"RatePerUnit": &l.RatePerUnit, "Space": &l.Space,
		"InheritTransform": &l.InheritTransform, "InheritVelocity": &l.InheritVelocity,
		"Min": &l.Lifetime[0], "Max": &l.Lifetime[1], "Radius": &l.Radius,
		"Wind": &l.WindResponse, "Spawn": &e.Shape, "At": &e.At,
		"Delay": &e.Delay, "Duration": &e.Duration, "Loop": &e.Loop,
		"Shape": &a.Shape, "Blend": &a.Blend, "Intensity": &a.Emission,
		"Aspect": &a.Aspect, "Soft": &a.SoftDistance,
		"Columns": &a.Flipbook.Columns, "Rows": &a.Flipbook.Rows,
	}
	vector := func(name string, v *matrix.Vec3) {
		fields[name+"X"], fields[name+"Y"], fields[name+"Z"] = &v[0], &v[1], &v[2]
	}
	vector("Offset", &l.Offset)
	vector("Velocity", &l.Velocity)
	vector("Spread", &l.Spread)
	vector("Accel", &l.Acceleration)
	c := &l.Collision
	fields["Collider"], fields["Response"] = &c.Shape, &c.Response
	fields["Bounce"], fields["Friction"], fields["SphereRadius"] = &c.Restitution, &c.Friction, &c.Radius
	vector("Center", &c.Center)
	vector("Normal", &c.Normal)
	vector("Extent", &c.HalfExtents)
	fields["EventBudget"] = &l.EventBudget
	if s.event < len(l.Events) {
		r := &l.Events[s.event]
		fields["EventOn"], fields["EventSource"], fields["TriggerName"] = &r.On, &r.Source, &r.Name
		fields["EventBirths"], fields["EventVelocity"], fields["Threshold"] = &r.Count, &r.InheritVelocity, &r.Threshold
	}
	if s.point < len(e.Path) {
		vector("Point", &e.Path[s.point])
	}
	if a.Shape == "beam" || a.Shape == "ribbon" {
		fields["Segments"] = &a.Segments
	}
	if a.Shape == "beam" {
		vector("Target", &a.Target)
		fields["Aim"] = &l.Aim
		fields["Coil"], fields["Turns"] = &a.Coil, &a.Turns
	}
	if s.burst < len(e.Bursts) {
		b := &e.Bursts[s.burst]
		fields["BurstAt"], fields["BurstTime"], fields["BurstSize"] = &b.At, &b.Time, &b.Count
	}
	if s.motion < len(l.Motion) {
		m := &l.Motion[s.motion]
		fields["Type"], fields["Strength"] = &m.Type, &m.Strength
		if m.Type == "vortex" {
			vector("Axis", &m.Axis)
		} else if m.Type == "turbulence" {
			fields["Frequency"], fields["Speed"], fields["Seed"] = &m.Frequency, &m.Speed, &m.Seed
		}
	}
	return fields
}

func inspectorText(id string, field any) string {
	switch p := field.(type) {
	case *string:
		if id == "Response" {
			return cmp.Or(*p, "kill")
		}
		if id == "Space" {
			return cmp.Or(*p, "world")
		}
		if id == "Spawn" {
			return cmp.Or(*p, "disk")
		}
		if id == "Blend" {
			return cmp.Or(*p, "weighted")
		}
		return *p
	case *matrix.Float:
		if *p == 0 && (id == "Aspect" || id == "Intensity") {
			return "1"
		}
		// Show high rates in the same decimal notation as capacity and bursts.
		if (id == "Rate" || id == "RatePerUnit") && *p >= 1_000_000 {
			return strconv.FormatFloat(float64(*p), 'f', -1, 32)
		}
		return strconv.FormatFloat(float64(*p), 'g', -1, 32)
	case *uint32:
		return strconv.FormatUint(uint64(*p), 10)
	case *int:
		if *p == 0 && (id == "Columns" || id == "Rows") {
			return "1"
		}
		return strconv.Itoa(*p)
	case *bool:
		return strconv.FormatBool(*p)
	}
	return ""
}

func (w *Workspace) refreshInspector() {
	if w.Doc == nil {
		return
	}
	s := &w.inspector
	s.drag = nil
	l := w.inspectedLayer()
	w.fx("Inspector").UI.SetVisibility(l != nil)
	if l == nil {
		return
	}
	if s.layer != l.Name {
		s.layer, s.motion, s.burst, s.key, s.point, s.event = l.Name, 0, 0, 0, 0, 0
	}
	s.channel = cmp.Or(s.channel, "size")
	w.fx("Channel").UI.ToSelect().PickOptionByLabelWithoutEvent(s.channel)
	recipe := w.model.Recipe(w.selected)
	w.fx("Recipe").UI.SetVisibility(recipe != "")
	w.fx("Recipe").InnerLabel().SetText(recipe)
	s.motion = w.showPage("Motion", s.motion, len(l.Motion))
	w.refreshAttachments(l)
	w.refreshEvents(l)
	w.refreshParameters(l)
	s.burst = w.showPage("Burst", s.burst, len(l.Emission.Bursts))
	w.fx("BurstFields").UI.SetVisibility(len(l.Emission.Bursts) != 0)
	path := l.Emission.Shape == "path"
	w.fx("RadiusRow").UI.SetVisibility(!path)
	w.fx("Path").UI.SetVisibility(path)
	if path {
		s.point = w.showPage("Point", s.point, len(l.Emission.Path))
	}
	w.fx("MotionFields").UI.SetVisibility(len(l.Motion) != 0)
	if len(l.Motion) != 0 {
		w.fx("Vortex").UI.SetVisibility(l.Motion[s.motion].Type == "vortex")
		w.fx("Turbulence").UI.SetVisibility(l.Motion[s.motion].Type == "turbulence")
	}
	texture := l.Appearance.Texture
	shape := l.Appearance.Shape
	w.fx("MeshRow").UI.SetVisibility(shape == "mesh")
	w.fx("Mesh").InnerLabel().SetText(cmp.Or(l.Appearance.Mesh, "Built-in gem"))
	w.fx("Beam").UI.SetVisibility(shape == "beam")
	w.fx("Strip").UI.SetVisibility(shape == "beam" || shape == "ribbon")
	w.fx("AspectRow").UI.SetVisibility(shape != "beam" && shape != "ribbon" && shape != "light")
	w.fx("BlendRow").UI.SetVisibility(shape != "light" && shape != "distortion")
	w.fx("SoftRow").UI.SetVisibility(shape != "light")
	w.fx("TextureRow").UI.SetVisibility(shape != "light")
	picker := w.fx("Texture").UI.ToSelect()
	info, builtin := vfx.BuiltinTexture(texture)
	if builtin || texture == "" {
		picker.PickOptionByLabelWithoutEvent(texture)
	} else {
		picker.PickOptionWithoutEvent(-1)
		picker.Caption().SetText(texture)
	}
	w.fx("Texture").SetAttribute("title", cmp.Or(texture, "Choose a built-in texture"))
	w.fx("Flipbook").UI.SetVisibility(texture != "" && (!builtin || info.Flipbook != (vfx.Flipbook{})))
	w.fx("Columns").UI.SetDisabled(builtin)
	w.fx("Rows").UI.SetDisabled(builtin)
	// The marker strings are also the exact dropdown values. Select by
	// index so even a marker named "Start" remains distinguishable.
	markers := append([]string{""}, slices.Sorted(maps.Keys(w.model.Effect().Markers))...)
	if !slices.Equal(s.markers, markers) {
		for _, id := range []string{"At", "BurstAt"} {
			picker := w.fx(id).UI.ToSelect()
			picker.ClearOptions()
			picker.AddOption("Start", "")
			for _, name := range markers[1:] {
				picker.AddOption("@"+name, name)
			}
		}
		s.markers = markers
	}
	for id, field := range s.fields(l) {
		e := w.fx(id)
		value := inspectorText(id, field)
		switch e.UI.Type() {
		case ui.ElementTypeCheckbox:
			e.UI.ToCheckbox().SetCheckedWithoutEvent(*field.(*bool))
		case ui.ElementTypeSelect:
			if id == "At" || id == "BurstAt" {
				e.UI.ToSelect().PickOptionWithoutEvent(slices.Index(markers, value))
			} else {
				e.UI.ToSelect().PickOptionByLabelWithoutEvent(value)
			}
		default:
			e.UI.ToInput().SetTextWithoutEvent(value)
		}
	}
	s.key = w.showPage("Key", s.key, s.keyCount(l))
	s.peak = s.curveMax(l)
	w.drawCurve(l)
}

// Only rebuild native option widgets when the set of valid targets changes.
// Name references survive layer reordering and do not depend on display text.
func (w *Workspace) refreshAttachments(l *vfx.Layer) {
	options := []string{"source", "target", "anchor:"}
	for i := range w.model.Effect().Layers {
		other := &w.model.Effect().Layers[i]
		if i == w.selected || strings.TrimSpace(other.Name) != other.Name {
			continue
		}
		options = append(options, "layer:"+other.Name)
		if other.Capacity == 1 {
			options = append(options, "particle:"+other.Name)
		}
		if other.Appearance.Shape == "beam" {
			options = append(options, "end:"+other.Name)
		}
	}
	picker := w.fx("Attach").UI.ToSelect()
	if !slices.Equal(w.inspector.attachments, options) {
		picker.ClearOptions()
		picker.AddOption("Source", "source")
		picker.AddOption("Target", "target")
		picker.AddOption("Named anchor", "anchor:")
		for _, option := range options[3:] {
			kind, name, _ := strings.Cut(option, ":")
			switch kind {
			case "layer":
				picker.AddOption("Layer · "+name, option)
			case "particle":
				picker.AddOption("Particle · "+name, option)
			case "end":
				picker.AddOption("Beam end · "+name, option)
			}
		}
		w.inspector.attachments = options
	}
	selected := cmp.Or(l.Attach, "source")
	anchor, named := strings.CutPrefix(selected, "anchor:")
	if named {
		selected = "anchor:"
	} else {
		anchor = ""
	}
	picker.PickOptionWithoutEvent(slices.Index(options, selected))
	w.fx("AnchorRow").UI.SetVisibility(named)
	w.fx("Anchor").UI.ToInput().SetTextWithoutEvent(anchor)
	w.fx("InheritTransformRow").UI.SetVisibility(l.Space != "local")
}

// Only the submitted field is applied. Reading back the whole form would
// convert displayed defaults and inherited values into source overrides.
func (w *Workspace) submitInspector(e *document.Element) {
	current := w.inspectedLayer()
	if current == nil || current.Name != w.inspector.layer {
		return
	}
	id := strings.TrimPrefix(e.Attribute("id"), "fx")
	var text string
	switch e.UI.Type() {
	case ui.ElementTypeCheckbox:
		text = strconv.FormatBool(e.UI.ToCheckbox().IsChecked())
	case ui.ElementTypeSelect:
		text = e.UI.ToSelect().Value()
	default:
		text = strings.TrimSpace(e.UI.ToInput().Text())
	}
	if id == "Attach" && text == "anchor:" {
		// Keep the old attachment until the artist supplies a name.
		w.fx("AnchorRow").UI.Show()
		return
	}
	if id == "Name" && text != current.Name {
		// Commit all references in the same revision so dependent layers
		// never see a missing source, including on undo and redo.
		w.edit(func(f *vfx.Effect) {
			f.Layers[w.selected].Name = text
			for i := range f.Layers {
				l := &f.Layers[i]
				kind, name, _ := strings.Cut(l.Attach, ":")
				if name == current.Name && (kind == "layer" || kind == "particle" || kind == "end") {
					l.Attach = kind + ":" + text
				}
				for j := range l.Events {
					if l.Events[j].Source == current.Name {
						l.Events[j].Source = text
					}
				}
			}
		})
		return
	}
	next := current.Clone(current.Name)
	var err error
	if id == "EventOn" && w.inspector.event < len(next.Events) {
		err = w.setEventKind(&next.Events[w.inspector.event], text)
	} else {
		err = w.inspector.setField(&next, id, text)
	}
	if err != nil {
		w.message(fmt.Sprintf("%s: %v", id, err))
		w.refreshInspector()
		return
	}
	w.editLayer(func(l *vfx.Layer) { *l = next })
}

func (s *inspectorState) setField(l *vfx.Layer, id, value string) error {
	if id == "Collider" || id == "Response" {
		setCollider(&l.Collision, id, value)
		return nil
	}
	if id == "Spawn" && value != l.Emission.Shape {
		s.point = 0
		l.Emission.Shape, l.Emission.Path = value, nil
		if value == "path" {
			l.Emission.Path = []matrix.Vec3{{-.5, 0, 0}, {.5, 0, 0}}
		}
		return nil
	}
	if id == "Attach" {
		l.Attach = value
		if value == "source" {
			l.Attach = ""
		}
		return nil
	}
	if id == "Anchor" {
		l.Attach = "anchor:" + value
		return nil
	}
	if id == "Shape" && l.Appearance.Shape != value {
		setShape(l, value)
		return nil
	}
	if id == "Type" && s.motion < len(l.Motion) {
		l.Motion[s.motion] = defaultMotion(value)
		return nil
	}
	if id == "Value" {
		return s.setKey(l, value)
	}
	if (id == "Columns" || id == "Rows") && l.Appearance.Flipbook == (vfx.Flipbook{}) {
		l.Appearance.Flipbook = vfx.Flipbook{Columns: 1, Rows: 1}
	}
	var err error
	switch p := s.fields(l)[id].(type) {
	case *string:
		*p = value
	case *matrix.Float:
		*p, err = inspectorNumber(value)
	case *int:
		*p, err = strconv.Atoi(value)
	case *uint32:
		var n uint64
		n, err = strconv.ParseUint(value, 10, 32)
		*p = uint32(n)
	case *bool:
		*p, err = strconv.ParseBool(value)
	default:
		return fmt.Errorf("unknown inspector field")
	}
	// A helix needs a nonzero radius and turn count in the same edit.
	if err == nil && (id == "Coil" || id == "Turns") {
		a := &l.Appearance
		if id == "Coil" && a.Coil == 0 || id == "Turns" && a.Turns == 0 {
			a.Coil, a.Turns = 0, 0
		} else {
			a.Coil, a.Turns = cmp.Or(a.Coil, .15), cmp.Or(a.Turns, 3)
			if a.Segments == 1 {
				a.Segments = 0
			}
		}
	}
	return err
}

func setShape(l *vfx.Layer, shape string) {
	a := &l.Appearance
	if a.Shape == "beam" && shape != "beam" {
		l.Bindings = slices.DeleteFunc(l.Bindings, func(b vfx.Binding) bool { return b.Target == "target" })
	}
	l.Aim = ""
	a.Mesh, a.Segments, a.Coil, a.Turns, a.Target = "", 0, 0, 0, matrix.Vec3{}
	a.Shape = shape
	switch shape {
	case "sprite":
		if a.Texture == "" {
			setTexture(l, "builtin/vfx/soft_glow")
		}
	case "beam":
		a.Target = matrix.Vec3{2, 1, 0}
	case "light":
		setTexture(l, "")
		a.SoftDistance = 0
		l.Capacity = 1
	}
}

func inspectorNumber(text string) (matrix.Float, error) {
	f, err := strconv.ParseFloat(text, 32)
	if err != nil || matrix.IsNaN(f) || matrix.IsInf(f, 0) {
		return 0, fmt.Errorf("enter a finite number")
	}
	return matrix.Float(f), nil
}

// Change the sheet and its frame layout together, in one undo step. Keep
// an artist's custom layout if they reselect the same project texture.
func setTexture(l *vfx.Layer, id string) {
	if id == l.Appearance.Texture {
		return
	}
	tex, _ := vfx.BuiltinTexture(id)
	l.Appearance.Texture = id
	l.Appearance.Flipbook = tex.Flipbook
	if id == "" && l.Appearance.Shape == "sprite" {
		l.Appearance.Shape = "glow"
	}
}

func (w *Workspace) pickAsset(kind string) {
	w.ed.BlurInterface()
	_, err := content_selector.Show(w.Host, kind, w.ed.Cache(), func(id string) {
		w.ed.FocusInterface()
		w.editLayer(func(l *vfx.Layer) {
			if kind == "Mesh" {
				l.Appearance.Mesh = id
				return
			}
			setTexture(l, id)
		})
	}, func() {
		w.ed.FocusInterface()
		w.refreshInspector()
	})
	if err != nil {
		w.ed.FocusInterface()
		w.refreshInspector()
		w.fail(err)
	}
}

func (w *Workspace) pickColor(e *document.Element) {
	w.ed.BlurInterface()
	key := w.inspector.key
	_, err := color_picker.Show(w.Host, color_picker.Config{
		Color: e.UIPanel.Color(),
		OnAccept: func(c matrix.Color) {
			w.ed.FocusInterface()
			w.editLayer(func(l *vfx.Layer) { l.Appearance.Color[key] = c.Hex()[:7] })
		},
		OnCancel: w.ed.FocusInterface,
	})
	if err != nil {
		w.ed.FocusInterface()
		w.fail(err)
	}
}

func defaultMotion(kind string) vfx.Motion {
	m := vfx.Motion{Type: kind, Strength: 1}
	switch kind {
	case "vortex":
		m.Axis = matrix.Vec3Up()
	case "turbulence":
		m.Frequency, m.Speed = 1, 1
	}
	return m
}

func (w *Workspace) orderMotion(e *document.Element) {
	i := w.inspector.motion
	j := i - 1
	if e.Attribute("data-op") == "later" {
		j = i + 1
	}
	if l := w.inspectedLayer(); l != nil && j >= 0 && j < len(l.Motion) {
		w.editLayer(func(l *vfx.Layer) {
			l.Motion[i], l.Motion[j] = l.Motion[j], l.Motion[i]
			w.inspector.parameters.remapMotionBindings(l, i, j)
			w.inspector.motion = j
		})
	}
}

func (w *Workspace) showPage(name string, i, n int) int {
	i = max(0, min(i, n-1))
	label := w.fx(name + "Count")
	label.InnerLabel().SetText(fmt.Sprintf("%s %d / %d", name, min(n, i+1), n))
	buttons := label.Parent.Value().Children
	buttons[0].UI.SetDisabled(i == 0)
	buttons[2].UI.SetDisabled(i+1 >= n)
	if name == "Event" {
		buttons[3].UI.SetDisabled(n >= 16)
		buttons[4].UI.SetDisabled(n == 0)
	} else if name == "Point" {
		buttons[3].UI.SetDisabled(n >= vfx.MaxPathPoints)
		buttons[4].UI.SetDisabled(n <= 2)
	} else {
		buttons[4].UI.SetDisabled(n == 0 || name == "Key" && n == 1)
	}
	return i
}

func (w *Workspace) inspectorPage(e *document.Element) {
	s := &w.inspector
	list := e.Parent.Value().Attribute("data-list")
	op := e.Attribute("data-op")
	index := &s.key
	switch list {
	case "Point":
		index = &s.point
	case "Burst":
		index = &s.burst
	case "Motion":
		index = &s.motion
	case "Event":
		index = &s.event
	}
	switch op {
	case "prev", "next":
		if op == "prev" {
			*index--
		} else {
			*index++
		}
		w.refreshInspector()
	case "add", "remove":
		w.editLayer(func(l *vfx.Layer) {
			if list == "Key" {
				s.resizeCurve(l, op == "add")
			} else if list == "Event" {
				if op == "add" {
					s.event = len(l.Events)
					l.Events = append(l.Events, vfx.Event{On: "trigger", Name: "release", Count: 1})
				} else {
					l.Events = slices.Delete(l.Events, s.event, s.event+1)
					if len(l.Events) == 0 {
						l.EventBudget = 0
					}
				}
			} else if list == "Point" {
				s.resizePath(l, op == "add")
			} else if list == "Burst" {
				if op == "add" {
					s.burst = len(l.Emission.Bursts)
					l.Emission.Bursts = append(l.Emission.Bursts, vfx.Burst{Count: 1})
				} else {
					l.Emission.Bursts = slices.Delete(l.Emission.Bursts, s.burst, s.burst+1)
				}
			} else if op == "add" {
				s.motion = len(l.Motion)
				l.Motion = append(l.Motion, defaultMotion("drag"))
			} else {
				l.Motion = slices.Delete(l.Motion, s.motion, s.motion+1)
				s.parameters.remapMotionBindings(l, s.motion, -1)
			}
		})
	}
}

// Split the segment without changing its shape. At the end, extend it by
// one segment so the new point can be edited without overlapping its neighbor.
func (s *inspectorState) resizePath(l *vfx.Layer, add bool) {
	points, i := l.Emission.Path, s.point
	if len(points) < 2 || i >= len(points) {
		return
	}
	if !add {
		if len(points) > 2 {
			l.Emission.Path = slices.Delete(points, i, i+1)
		}
		return
	}
	if len(points) >= vfx.MaxPathPoints {
		return
	}
	var next matrix.Vec3
	if i+1 < len(points) {
		next = matrix.Vec3Lerp(points[i], points[i+1], .5)
	} else {
		next = points[i].Add(points[i].Subtract(points[i-1]))
	}
	s.point++
	l.Emission.Path = slices.Insert(points, s.point, next)
}
