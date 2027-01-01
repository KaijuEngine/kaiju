package mesh_terrain_workspace

import (
	"fmt"
	"kaijuengine.com/localization"
	"maps"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

type cameraPanel struct {
	open                bool
	eye, target, angles matrix.Vec3
	width, height       int
	channels            []string
	rvtTargets          []string
	exact               map[string]matrix.Float
	sampled             *mesh_terrain.Session
	revision            uint64
}

// Leave space between adjacent values in the narrow inspector. Keep the
// exact number for unedited coordinates and for recasting a sampled ray.
func cameraText(x matrix.Float) string { return strconv.FormatFloat(float64(x), 'g', 5, 32) }

func (v *terrainViewport) writeCameraNumbers(prefix string, values ...matrix.Float) {
	if v.panel.exact == nil {
		v.panel.exact = make(map[string]matrix.Float)
	}
	for i, x := range values {
		id := prefix
		if len(values) > 1 {
			id += strconv.Itoa(i)
		}
		v.panel.exact[id] = x
		v.w.el(id).UI.ToInput().SetTextWithoutEvent(cameraText(x))
	}
}

// Refresh only on navigation. Rewriting focused inputs every frame would
// reset the caret and interfere with typing a negative coordinate.
func (v *terrainViewport) syncCamera() {
	p := &v.panel
	if !p.open || v.view == nil {
		return
	}
	c := v.view.Camera().(*cameras.TurntableCamera)
	width, height := v.view.Target().Size()
	pose := matrix.Vec3{matrix.Rad2Deg(c.Yaw()), matrix.Rad2Deg(c.Pitch()), c.Zoom()}
	if width != p.width || height != p.height {
		v.w.label("sampleHeading", v.w.messages().FormatLabel("editor.terrain.report.sample", "Sample surface  {x} x {y}", localization.Args{"x": width, "y": height}))
		v.writeCameraNumbers("samplePixel", matrix.Float(width)*.5, matrix.Float(height)*.5)
		if p.width == 0 {
			eye, direction := c.Position(), cameras.ViewForward(c)
			v.writeCameraNumbers("sampleOrigin", eye[:]...)
			v.writeCameraNumbers("sampleDirection", direction[:]...)
		}
		p.width, p.height = width, height
	}
	if p.eye == c.Position() && p.target == c.LookAt() && p.angles == pose {
		return
	}
	p.eye, p.target, p.angles = c.Position(), c.LookAt(), pose
	v.writeCameraNumbers("cameraEye", p.eye[:]...)
	v.writeCameraNumbers("cameraTarget", p.target[:]...)
	v.writeCameraNumbers("cameraYaw", pose[0])
	v.writeCameraNumbers("cameraPitch", pose[1])
	v.writeCameraNumbers("cameraZoom", pose[2])
}

func (v *terrainViewport) syncDisplay() {
	p, w := &v.panel, v.w
	if !p.open {
		return
	}
	w.el("cameraMode").UI.ToSelect().PickOptionWithoutEvent(int(v.mode))
	s := w.previewSession()
	v.syncRVTPicker(s)
	if p.sampled != nil && (p.sampled != s || p.revision != s.Revision) {
		w.label("sampleInfo", w.messages().Label("editor.terrain.surfaceChangedSampleAgain", "Surface changed. Sample again."))
		p.sampled = nil
	}
	names := slices.Sorted(maps.Keys(s.Mesh.Weights))
	channel := w.el("cameraChannel").UI.ToSelect()
	if p.channels == nil || !slices.Equal(p.channels, names) {
		channel.ClearOptions()
		channel.AddOption(w.messages().Label("editor.terrain.automatic", "Automatic"), "")
		for _, name := range names {
			channel.AddOption(name, name)
		}
		p.channels = append([]string{}, names...)
	}
	channel.PickOptionWithoutEvent(slices.Index(names, v.channel) + 1)
	current := terrainFeedback(w.messages(), "Preview camera")
	if v.surfaceMode() == mask {
		current = terrainLabel(w.messages(), "Mask") + "  " + v.weightChannel()
	}
	w.label("cameraHeading", current)
}

func (v *terrainViewport) syncRVTPicker(s *mesh_terrain.Session) {
	w := v.w
	slot, _ := v.selectedRVT(s)
	show := v.mode == rvtView && slot != 0
	w.show("cameraRVTTargetRow", show, "propertyRow")
	if !show {
		return
	}
	picker := w.el("cameraRVTTarget").UI.ToSelect()
	ids := rvtOutputs(s)
	if !slices.Equal(v.panel.rvtTargets, ids) {
		picker.ClearOptions()
		v.panel.rvtTargets = ids
		for i, id := range ids {
			if id == "" {
				continue
			}
			label := id
			if cc, err := w.ed.Cache().Read(id); err == nil && cc.Config.Name != "" {
				label = cc.Config.Name
			}
			picker.AddOption(fmt.Sprintf("%d. %s", i+1, label), strconv.Itoa(i+1))
		}
	}
	picker.PickOptionByLabelWithoutEvent(strconv.Itoa(slot))
}

func (v *terrainViewport) cameraControl(action string) {
	w := v.w
	if v.view == nil {
		return
	}
	if action == "toggle" {
		v.panel = cameraPanel{open: !v.panel.open}
		w.highlight("camera", v.panel.open)
		w.show("cameraPanel", v.panel.open, "group")
		w.el("stack").UIPanel.ResetScroll()
		if v.panel.open {
			w.label("sampleInfo", w.messages().Label("editor.terrain.sampleTheVisibleSurface", "Sample the visible surface."))
			picker := w.el("cameraMode").UI.ToSelect()
			picker.ClearOptions()
			for _, name := range displayNames {
				picker.AddOption(terrainLabel(w.messages(), name), name)
			}
			v.applyPendingFrame()
			v.syncDisplay()
			v.syncCamera()
		}
		return
	}
	var err error
	number := func(id string) matrix.Float {
		text := strings.TrimSpace(w.el(id).UI.ToInput().Text())
		if x, ok := v.panel.exact[id]; ok && text == cameraText(x) {
			return x
		}
		n, e := strconv.ParseFloat(text, 32)
		if e != nil {
			err = fmt.Errorf("enter a number for %s", action)
		}
		return matrix.Float(n)
	}
	pair := func(id string) matrix.Vec2 { return matrix.Vec2{number(id + "0"), number(id + "1")} }
	triple := func(id string) matrix.Vec3 { return matrix.Vec3{number(id + "0"), number(id + "1"), number(id + "2")} }
	args := map[string]any{}
	pick := false
	switch action {
	case "mode":
		args[action] = w.el("cameraMode").UI.ToSelect().Value()
	case "channel":
		args[action] = w.el("cameraChannel").UI.ToSelect().Value()
	case "rvtTarget":
		args[action], err = strconv.Atoi(w.el("cameraRVTTarget").UI.ToSelect().Value())
	case "eye":
		args["eye"], args["target"] = triple("cameraEye"), triple("cameraTarget")
	case "target":
		args[action] = triple("cameraTarget")
	case "yaw", "pitch", "zoom":
		args[action] = number("camera" + strings.ToUpper(action[:1]) + action[1:])
	case "orbit", "pan":
		args[action] = pair("camera" + strings.ToUpper(action[:1]) + action[1:])
	case "center", "pixel", "ray":
		pick = true
		if action == "pixel" {
			args["screen"] = pair("samplePixel")
		} else if action == "ray" {
			args["origin"], args["direction"] = triple("sampleOrigin"), triple("sampleDirection")
		}
		if strings.TrimSpace(w.el("sampleLimit").UI.ToInput().Text()) != "" {
			args["limit"] = number("sampleLimit")
		}
	default:
		return
	}
	if err == nil {
		if pick {
			var sample map[string]any
			sample, err = w.PickTerrain(args)
			if err == nil {
				// Make a screen hit reproducible as a world ray, even after
				// moving the camera to inspect the same region from elsewhere.
				if action != "ray" {
					eye, direction := sample["origin"].(matrix.Vec3), sample["direction"].(matrix.Vec3)
					v.writeCameraNumbers("sampleOrigin", eye[:]...)
					v.writeCameraNumbers("sampleDirection", direction[:]...)
					if action == "center" {
						v.writeCameraNumbers("samplePixel", matrix.Float(v.panel.width)*.5, matrix.Float(v.panel.height)*.5)
					}
				}
				v.panel.sampled = w.previewSession()
				v.panel.revision = v.panel.sampled.Revision
				w.label("sampleInfo", sampleText(sample))
			}
		} else {
			_, err = w.setTerrainView(args)
		}
	}
	if err != nil {
		w.status(w.terrainDiagnostic(err))
		v.panel.angles = matrix.Vec3{}
		v.syncCamera()
		v.syncDisplay()
	}
}

func sampleText(s map[string]any) string {
	if s["hit"] != true {
		return "No surface hit."
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Face %d   Section %d\nDistance  %.5g", s["hitFace"], s["section"], s["distance"])
	line := func(label string, values ...matrix.Float) {
		out.WriteString("\n" + label)
		for _, x := range values {
			fmt.Fprintf(&out, "  %.4g", x)
		}
	}
	point, n, normal := s["point"].(matrix.Vec3), s["normal"].(matrix.Vec3), s["vertexNormal"].(matrix.Vec3)
	uv, color := s["uv"].(matrix.Vec2), s["color"].(matrix.Color)
	line("XYZ", point[:]...)
	line("Face normal", n[:]...)
	line("Shading", normal[:]...)
	uvLabel := "UV"
	if name, ok := s["uvSet"].(string); ok {
		uvLabel += " " + name
	}
	line(uvLabel, uv[:]...)
	line("RGBA", matrix.Float(color[0]), matrix.Float(color[1]), matrix.Float(color[2]), matrix.Float(color[3]))
	fmt.Fprintf(&out, "\nVertex IDs  %v", s["indices"])
	b := s["barycentric"].(matrix.Vec3)
	line("Barycentric", b[:]...)
	weights := s["weights"].(map[string]matrix.Float)
	for _, k := range slices.Sorted(maps.Keys(weights)) {
		line(k, weights[k])
	}
	return out.String()
}
