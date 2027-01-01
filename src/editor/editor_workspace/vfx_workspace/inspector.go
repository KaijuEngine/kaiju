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
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// The inspector has a fixed number of controls even for a source with
// thousands of bursts. Only the current page is bound to the document.
type inspectorState struct {
	layer                            string
	burst, motion, key, point, event int
	node, face                       int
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
		"fxBakeSurface":    func(*document.Element) { w.pickAsset("Surface") },
		"fxClearMesh":      func(*document.Element) { w.editLayer(func(l *vfx.Layer) { l.Appearance.Mesh = "" }) },
		"fxProjectTexture": func(*document.Element) { w.pickAsset("Texture") },
		"fxMap":            w.pickCinematicMap,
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
		"QualityPriority": &l.QualityPriority,
		"RatePerUnit":     &l.RatePerUnit, "Space": &l.Space,
		"InheritTransform": &l.InheritTransform, "InheritVelocity": &l.InheritVelocity,
		"Min": &l.Lifetime[0], "Max": &l.Lifetime[1], "Radius": &l.Radius,
		"Wind": &l.WindResponse, "Spawn": &e.Shape, "At": &e.At,
		"Delay": &e.Delay, "Duration": &e.Duration, "Loop": &e.Loop,
		"Shape": &a.Shape, "Blend": &a.Blend, "Intensity": &a.Emission,
		"Aspect": &a.Aspect, "Soft": &a.SoftDistance,
		"Columns": &a.Flipbook.Columns, "Rows": &a.Flipbook.Rows,
	}
	cm := &a.Cinematic
	fields["Lighting"], fields["Volume"], fields["Density"] = &cm.Lighting, &cm.Volume, &cm.Density
	fields["Voxels"], fields["Pattern"], fields["PatternFrequency"] = &cm.Voxels, &cm.Pattern, &cm.Frequency
	fields["Scattering"], fields["Shadow"] = &cm.Scattering, &cm.Shadow
	fields["Erosion"], fields["Edge"], fields["Fresnel"] = &cm.Erosion, &cm.Edge, &cm.Fresnel
	fields["FlowU"], fields["FlowV"] = &cm.Flow[0], &cm.Flow[1]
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
	fields["NormalSpeed"] = &e.NormalSpeed
	if s.face < len(e.Triangles)/3 {
		vector("FaceA", &e.Triangles[3*s.face])
		vector("FaceB", &e.Triangles[3*s.face+1])
		vector("FaceC", &e.Triangles[3*s.face+2])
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
		if m.Type == "vortex" || m.Type == "oscillate" {
			vector("Axis", &m.Axis)
		}
		if m.Type == "turbulence" || m.Type == "curl" || m.Type == "oscillate" {
			fields["Frequency"] = &m.Frequency
			if m.Type != "oscillate" {
				fields["Speed"], fields["Seed"] = &m.Speed, &m.Seed
			}
		}
		fields["MotionRadius"] = &m.Radius
		vector("MotionCenter", &m.Center)
		if s.node < len(m.Points) {
			vector("Node", &m.Points[s.node])
		}
	}
	return fields
}

func inspectorText(id string, field any) string {
	switch p := field.(type) {
	case *string:
		if id == "QualityPriority" {
			return cmp.Or(*p, "normal")
		}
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
		if id == "Lighting" {
			return cmp.Or(*p, "unlit")
		}
		return *p
	case *matrix.Float:
		if *p == 0 && id == "PatternFrequency" {
			return "4"
		}
		if *p == 0 && (id == "Aspect" || id == "Intensity" || id == "Density") {
			return "1"
		}
		// Show high rates in the same decimal notation as capacity and bursts.
		if (id == "Rate" || id == "RatePerUnit") && *p >= 1_000_000 {
			return strconv.FormatFloat(float64(*p), 'f', -1, matrix.FloatBits)
		}
		return strconv.FormatFloat(float64(*p), 'g', -1, matrix.FloatBits)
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
		s.node, s.face = 0, 0
	}
	s.channel = cmp.Or(s.channel, "size")
	w.fx("Channel").UI.ToSelect().PickOptionByLabelWithoutEvent(s.channel)
	w.fx("Value").Parent.Value().SetAttribute("title", w.curveValueHelp(s.channel, l.Appearance.Shape))
	recipe := w.model.Recipe(w.selected)
	w.fx("Recipe").UI.SetVisibility(recipe != "")
	w.fx("Recipe").InnerLabel().SetText(w.recipeDescription(recipe))
	s.motion = w.showPage("Motion", s.motion, len(l.Motion))
	w.refreshAttachments(l)
	w.refreshEvents(l)
	w.refreshParameters(l)
	s.burst = w.showPage("Burst", s.burst, len(l.Emission.Bursts))
	w.fx("BurstFields").UI.SetVisibility(len(l.Emission.Bursts) != 0)
	path := l.Emission.Shape == "path"
	w.fx("RadiusRow").UI.SetVisibility(!path && l.Emission.Shape != "surface")
	w.fx("Path").UI.SetVisibility(path)
	if path {
		s.point = w.showPage("Point", s.point, len(l.Emission.Path))
	}
	w.refreshProcedural(l)
	w.refreshCinematic(l.Appearance)
	texture := l.Appearance.Texture
	shape := l.Appearance.Shape
	w.fx("MeshRow").UI.SetVisibility(shape == "mesh")
	w.fx("Mesh").InnerLabel().SetText(cmp.Or(l.Appearance.Mesh, w.Host.Messages.Label("editor.vfx.builtInGem", "Built-in gem")))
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
	textureTitle := texture
	if builtin {
		textureTitle = w.textureLabel(info)
	}
	w.fx("Texture").SetAttribute("title", cmp.Or(textureTitle, w.Host.Messages.Label("editor.vfx.inspector.chooseABuiltInTexture", "Choose a built-in texture")))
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
			picker.AddOption(w.Host.Messages.Label("editor.vfx.start", "Start"), "")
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

func (w *Workspace) curveValueHelp(channel, shape string) string {
	switch channel {
	case "color":
		if shape == "distortion" {
			return w.Host.Messages.Label("editor.vfx.inspector.theBrightestRGBChannelSetsThe", "The brightest RGB channel sets the displacement strength before Intensity is applied. Use black for no distortion.")
		}
		return w.Host.Messages.Label("editor.vfx.inspector.setsTheParticleColorAtThis", "Sets the particle color at this key before intensity and tint are applied. Choose a swatch or enter #RRGGBB.")
	case "opacity":
		if shape == "distortion" {
			return w.Host.Messages.Label("editor.vfx.inspector.scalesTheDisplacementAtThisKey", "Scales the displacement at this key. Zero removes the distortion and 1 applies the full offset.")
		}
		if shape == "light" {
			return w.Host.Messages.Label("editor.vfx.inspector.setsTheLightIntensityAtThis", "Sets the light intensity at this key. Zero turns the light off and 1 gives full intensity.")
		}
		return w.Host.Messages.Label("editor.vfx.inspector.setsOpacityAtThisKeyFrom", "Sets opacity at this key, from 0 for invisible to 1 for full opacity before texture and material effects.")
	}
	switch shape {
	case "light":
		return w.Host.Messages.Label("editor.vfx.inspector.setsTheLightRadiusAtThis", "Sets the light radius at this key in world units.")
	case "beam", "ribbon":
		return w.Host.Messages.Label("editor.vfx.inspector.setsTheWidthOfTheStrip", "Sets the width of the strip at this key in world units.")
	case "mesh":
		return w.Host.Messages.Label("editor.vfx.inspector.setsTheMeshScaleAtThis", "Sets the mesh scale at this key. Aspect further scales the vertical axis.")
	default:
		return w.Host.Messages.Label("editor.vfx.inspector.setsParticleWidthAtThisKey", "Sets particle width at this key in world units. Aspect multiplies this width to determine height.")
	}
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
		picker.AddOption(w.Host.Messages.Label("editor.vfx.source", "Source"), "source")
		picker.AddOption(w.Host.Messages.Label("editor.vfx.target", "Target"), "target")
		picker.AddOption(w.Host.Messages.Label("editor.vfx.namedAnchor", "Named anchor"), "anchor:")
		for _, option := range options[3:] {
			kind, name, _ := strings.Cut(option, ":")
			switch kind {
			case "layer":
				picker.AddOption(w.Host.Messages.Label("editor.vfx.layer", "Layer")+" · "+name, option)
			case "particle":
				picker.AddOption(w.Host.Messages.Label("editor.vfx.particle", "Particle")+" · "+name, option)
			case "end":
				picker.AddOption(w.Host.Messages.Label("editor.vfx.beamEnd", "Beam end")+" · "+name, option)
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
	if id == "Lighting" && text == "sixWay" && current.Appearance.Cinematic.Lighting != "sixWay" {
		w.pickSixWay()
		return
	}
	if id == "NodeIndex" || id == "FaceIndex" {
		s := &w.inspector
		index, n := &s.face, len(current.Emission.Triangles)/3
		if id == "NodeIndex" && s.motion < len(current.Motion) {
			index, n = &s.node, len(current.Motion[s.motion].Points)
		}
		if i, err := strconv.Atoi(text); err == nil && i >= 1 && i <= n {
			*index = i - 1
		} else {
			w.message(w.Host.Messages.FormatLabel("editor.vfx.inspector.indexRange", "Enter an index from 1 to {max}", localization.Args{"max": n}))
		}
		w.refreshInspector()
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
		w.message(id + " · " + w.diagnostic(err))
		w.refreshInspector()
		return
	}
	w.editLayer(func(l *vfx.Layer) { *l = next })
}

func (s *inspectorState) setField(l *vfx.Layer, id, value string) error {
	if strings.HasPrefix(id, "Curve") {
		return s.setCurveField(l, id, value)
	}
	if id == "Collider" || id == "Response" {
		setCollider(&l.Collision, id, value)
		return nil
	}
	if id == "Spawn" && value != l.Emission.Shape {
		s.setSpawn(l, value)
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
		s.node = 0
		l.Motion[s.motion] = defaultMotion(value)
		return nil
	}
	if id == "FieldSide" && s.motion < len(l.Motion) {
		return s.resizeField(&l.Motion[s.motion], value)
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
		return localization.Errorf("unknown inspector field")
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
	if err == nil {
		syncCinematic(&l.Appearance)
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
	syncCinematic(a)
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
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(text), ",", "."), matrix.FloatBits)
	// Preserve authored precision, but reject overflow in GPU parameters.
	if err != nil || matrix.IsNaN(f) || matrix.IsInf(float32(f), 0) {
		return 0, localization.Errorf("enter a finite number")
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
	if id == "" || tex.ID != "" {
		l.Appearance.Cinematic.Voxels = 0
	}
	if id == "" && l.Appearance.Shape == "sprite" {
		l.Appearance.Shape = "glow"
	}
}

func (w *Workspace) pickAsset(kind string) {
	w.ed.BlurInterface()
	category := kind
	if kind == "Surface" {
		category = "Mesh"
	}
	_, err := content_selector.Show(w.ed, category, func(id string) {
		w.ed.FocusInterface()
		if kind == "Surface" {
			w.bakeSurface(id)
			return
		}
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
	case "turbulence", "curl":
		m.Frequency, m.Speed = 1, 1
	case "oscillate":
		m.Axis, m.Frequency, m.Strength = matrix.Vec3Up(), 1, .2
	case "field":
		m.Radius = 1
		m.Points = []matrix.Vec3{{1, 1, -1}, {1, 1, 1}, {1, 1, -1}, {1, 1, 1}, {-1, 1, -1}, {-1, 1, 1}, {-1, 1, -1}, {-1, 1, 1}}
	case "flock":
		m.Radius = 1
	case "attract", "repel":
		m.Center = matrix.Vec3Up()
	case "spline":
		m.Points = []matrix.Vec3{{}, {.75, .5, 0}, {-.75, 1.5, 0}, {0, 2, 0}}
	case "morph":
		m.Points = []matrix.Vec3{{-1, 0, 0}, {0, 1, 0}, {1, 0, 0}, {0, -1, 0}}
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
	caption := name
	switch name {
	case "Face":
		caption = w.Host.Messages.Label("editor.vfx.face", "Face")
	case "Node":
		caption = w.Host.Messages.Label("editor.vfx.node", "Node")
	case "Event":
		caption = w.Host.Messages.Label("editor.vfx.event", "Event")
	case "Motion":
		caption = w.Host.Messages.Label("editor.vfx.motion", "Motion")
	case "Point":
		caption = w.Host.Messages.Label("editor.vfx.point", "Point")
	case "Key":
		caption = w.Host.Messages.Label("editor.vfx.key", "Key")
	case "Burst":
		caption = w.Host.Messages.Label("editor.vfx.burst", "Burst")
	}
	label.InnerLabel().SetText(fmt.Sprintf("%s %d / %d", caption, min(n, i+1), n))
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
	case "Face":
		index = &s.face
	case "Node":
		index = &s.node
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
		if list == "Motion" {
			s.node = 0
		}
		if op == "prev" {
			*index--
		} else {
			*index++
		}
		w.refreshInspector()
	case "add", "remove":
		w.editLayer(func(l *vfx.Layer) {
			if list == "Node" {
				m := &l.Motion[s.motion]
				lo, hi := nodeLimits(m.Type)
				resizePoints(&m.Points, &s.node, lo, hi, op == "add")
			} else if list == "Face" {
				s.resizeFaces(&l.Emission, op == "add")
			} else if list == "Key" {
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
				resizePoints(&l.Emission.Path, &s.point, 2, vfx.MaxPathPoints, op == "add")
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
