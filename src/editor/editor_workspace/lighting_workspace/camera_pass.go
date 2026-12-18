package lighting_workspace

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

// PinGameCamera uses the same main-camera projection and render target as
// Stage. Keep the larger Lighting viewport available for spatial edits.
func (w *Workspace) PinGameCamera(width, height int) bool {
	v := w.ed.StageView()
	img := w.el("gameCameraImage").UI
	if width == 0 && height == 0 {
		v.SetCameraPreviewUI(nil)
		img.Hide()
		w.el("gameCamera").InnerLabel().SetText("Show game camera")
		return v.PinCameraPreview(0, 0)
	}
	if width < 64 || height < 64 || width > 4096 || height > 4096 {
		return false
	}
	v.SetCameraPreviewUI(img)
	scale := min(320/float32(width), 220/float32(height)) * w.Host.UIScale()
	img.Layout().Scale(float32(width)*scale, float32(height)*scale)
	w.el("gameCamera").InnerLabel().SetText("Hide game camera")
	return v.PinCameraPreview(width, height)
}

func (w *Workspace) refreshPasses(post lighting.Post) {
	stack := &post.Passes
	n := stack.Len()
	w.passIndex = min(w.passIndex, max(n-1, 0))
	visible := func(id, class string, show bool) {
		if show {
			w.Doc.SetElementClasses(w.el(id), class)
		} else {
			w.Doc.SetElementClasses(w.el(id), class, "hidden")
		}
	}
	summary := fmt.Sprintf("%d of %d passes · After grading, before UI", n, len(stack))
	if post.BypassPasses {
		summary = "All passes bypassed. Grading remains active."
	}
	if !post.Enabled {
		summary = "Camera effects are off. Check Enabled above."
	}
	w.el("cameraSummary").InnerLabel().SetText(summary)
	for i, pass := range stack {
		k := strconv.Itoa(i)
		visible("cameraRow"+k, "propertyRow", i < n)
		if i >= n {
			continue
		}
		def, _ := pass.Definition()
		pick := w.el("cameraPick" + k)
		label := def.Label
		if pass.Asset != "" {
			if path := w.ed.Cache().SourcePath(pass.Asset); path != "" {
				label = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			} else {
				label = "Missing Camera Effect"
			}
		}
		pick.InnerLabel().SetText(fmt.Sprintf("%d. %s", i+1, label))
		if i == w.passIndex {
			w.Doc.SetElementClasses(pick, "tab", "active")
		} else {
			w.Doc.SetElementClasses(pick, "tab")
		}
		w.el("cameraOn" + k).UI.ToCheckbox().SetCheckedWithoutEvent(!pass.Disabled)
	}
	visible("cameraInspector", "group", n > 0)
	if n == 0 {
		return
	}
	pass := stack[w.passIndex]
	def, _ := pass.Definition()
	visible("cameraGraphRow", "propertyRow", pass.Effect == lighting.CameraGraph)
	w.el("cameraHelp").InnerLabel().SetText(def.Help)
	for i, x := range pass.Values {
		k := strconv.Itoa(i)
		visible("cameraControl"+k, "propertyRow", i < len(def.Controls))
		if i >= len(def.Controls) {
			continue
		}
		c := def.Controls[i]
		w.el("cameraControl"+k).SetAttribute("title", c.Help)
		w.el("cameraLabel" + k).InnerLabel().SetText(fmt.Sprintf("%s (%g–%g)", c.Label, c.Min, c.Max))
		w.el("cameraValue" + k).UI.ToInput().SetTextWithoutEvent(strconv.FormatFloat(float64(x), 'f', -1, 32))
	}
}

func addCameraPass(post *lighting.Post, effect string) (int, error) {
	stack := &post.Passes
	n := stack.Len()
	if n == len(stack) {
		return 0, fmt.Errorf("maximum of %d camera passes", n)
	}
	for i := 1; ; i++ {
		id := effect + strconv.Itoa(i)
		used := false
		for _, p := range stack[:n] {
			if p.ID == id {
				used = true
				break
			}
		}
		if used {
			continue
		}
		pass, err := lighting.NewCameraPass(id, effect)
		if err != nil {
			return 0, err
		}
		if *post == (lighting.Post{}) {
			*post = lighting.PostPreset("balanced")
		}
		stack[n] = pass
		post.Enabled = true
		post.BypassPasses = false
		return n, nil
	}
}

// AddCameraEffect is shared by the Lighting picker and Studio's Add to Camera.
func (w *Workspace) AddCameraEffect(id string) (err error) {
	defer func() {
		if err != nil {
			w.status(err.Error())
		}
	}()
	if w.invalid {
		return fmt.Errorf("correct invalid settings before adding a camera pass")
	}
	d := authoring.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache()}
	raw, asset, _, err := d.StudioSource(id)
	if err != nil {
		return err
	}
	if _, err = rendering.ReadCameraProgram(raw); err != nil {
		return fmt.Errorf("choose a saved Camera Effect from Material Studio: %w", err)
	}
	p := w.config.Resolve(w.scope())
	i, err := addCameraPass(&p.Post, lighting.CameraGraph)
	if err != nil {
		return err
	}
	p.Post.Passes[i].Asset = asset
	if err = p.Validate(); err != nil {
		return err
	}
	w.passIndex = i
	w.panel("post")
	w.change(p, false)
	return nil
}

// Return to the same scope and pass even when a graph is used more than once.
func (w *Workspace) focusCameraPass(stage, platform string, pass lighting.CameraPass) {
	w.panel("post")
	if stage != "" && stage != w.ed.StageView().Manager().StageId() {
		w.status("The original stage is no longer open.")
		return
	}
	p := w.config.Resolve(stage, platform)
	for i, current := range p.Post.Passes {
		if current.ID != pass.ID || current.Asset != pass.Asset {
			continue
		}
		w.selectScope(stage, platform)
		w.passIndex = i
		w.refresh()
		return
	}
	w.status("The original camera pass is no longer in this stack.")
}

func (w *Workspace) cameraAction(action, index string) {
	p := w.config.Resolve(w.scope())
	stack := &p.Post.Passes
	n := stack.Len()
	i := w.passIndex
	k, _ := strconv.Atoi(index)
	if w.invalid && action != "edit" {
		w.status("Correct invalid settings before changing passes.")
		return
	}
	if action != "add" && (i < 0 || i >= n) {
		return
	}
	switch action {
	case "pick":
		w.passIndex = k
		w.refreshPasses(p.Post)
		return
	case "add":
		effect := w.el("cameraCatalog").UI.ToSelect().Value()
		if effect == lighting.CameraGraph {
			w.ed.BlurInterface()
			_, err := content_selector.Show(w.ed, "Material", func(id string) {
				w.ed.FocusInterface()
				if id != "" {
					_ = w.AddCameraEffect(id)
				}
			}, w.ed.FocusInterface)
			if err != nil {
				w.ed.FocusInterface()
				w.status(err.Error())
			}
			return
		}
		next, err := addCameraPass(&p.Post, effect)
		if err != nil {
			w.status(err.Error())
			return
		}
		w.passIndex = next
	case "openGraph":
		studio, _ := w.ed.Workspace("material")
		target, ok := studio.(interface{ OpenCameraEffect(string, func()) bool })
		stage, platform := w.scope()
		pass := stack[i]
		if !ok || pass.Asset == "" || !target.OpenCameraEffect(pass.Asset, func() { w.focusCameraPass(stage, platform, pass) }) {
			w.status("Could not open the saved Camera Effect")
		}
		return
	case "toggle":
		if k < 0 || k >= n {
			return
		}
		stack[k].Disabled = !w.el("cameraOn" + index).UI.ToCheckbox().IsChecked()
		w.passIndex = k
	case "up", "down":
		j := i - 1
		if action == "down" {
			j = i + 1
		}
		if j < 0 || j >= n {
			return
		}
		stack[i], stack[j] = stack[j], stack[i]
		w.passIndex = j
	case "reset":
		pass := &stack[i]
		defaults, _ := lighting.NewCameraPass(pass.ID, pass.Effect)
		pass.Values = defaults.Values
	case "remove":
		copy(stack[i:], stack[i+1:])
		stack[n-1] = lighting.CameraPass{}
	case "edit":
		def, _ := stack[i].Definition()
		for j, c := range def.Controls {
			if err := w.readField(control("cameraValue"+strconv.Itoa(j), c.Label, &stack[i].Values[j], c.Help)); err != nil {
				w.invalid = true
				w.status(err.Error())
				return
			}
		}
	default:
		return
	}
	if err := p.Validate(); err != nil {
		w.invalid = true
		w.status(err.Error())
		return
	}
	w.change(p, false)
}
