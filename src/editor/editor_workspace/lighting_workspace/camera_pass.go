package lighting_workspace

import (
	"fmt"
	"strconv"

	"kaijuengine.com/rendering/lighting"
)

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
		pick.InnerLabel().SetText(fmt.Sprintf("%d. %s", i+1, def.Label))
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
	w.el("cameraHelp").InnerLabel().SetText(def.Help)
	for i, x := range pass.Values {
		k := strconv.Itoa(i)
		visible("cameraControl"+k, "propertyRow", i < len(def.Controls))
		if i >= len(def.Controls) {
			continue
		}
		c := def.Controls[i]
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
		next, err := addCameraPass(&p.Post, w.el("cameraCatalog").UI.ToSelect().Value())
		if err != nil {
			w.status(err.Error())
			return
		}
		w.passIndex = next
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
			if err := w.readField(control("cameraValue"+strconv.Itoa(j), c.Label, &stack[i].Values[j])); err != nil {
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
