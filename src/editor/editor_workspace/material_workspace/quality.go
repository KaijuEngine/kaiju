// Copyright (c) 2015-present Brent Farris. MIT License.
package material_workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type qualityState struct {
	samples                                                          int
	bypass                                                           string
	change                                                           *ms.FrameChange
	overlay                                                          bool
	nodes, layers                                                    map[string]int
	wirePage                                                         int
	profile, kind, node, axis, channels, layer, filter, file, frozen string
	width, height                                                    int
	candidate                                                        *ms.State
	master                                                           string
	cost                                                             *authoring.MaterialCost
	busy                                                             bool
}

func (w *Workspace) costPanel(r controls) {
	r.heading("Static analysis")
	w.costToggle(r)
	s := w.previewSource()
	program, err := m.Compile(s.Doc)
	if err != nil {
		r.hint(err.Error())
		return
	}
	doc := authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
	profile := w.quality.profile
	if profile == "" {
		profile = "Desktop"
	}
	var cooked *rendering.MaterialProgram
	if len(w.original) > 0 && !w.dirty && w.exploration.audition == nil {
		var data rendering.MaterialData
		if json.Unmarshal(w.original, &data) == nil {
			cooked = data.Program
		}
	}
	c, err := doc.MaterialProfile(s, program, profile, cooked)
	if err != nil {
		r.hint(err.Error())
		return
	}
	for _, stage := range []m.Stage{m.Vertex, m.Fragment} {
		if v := c.Stages[stage]; v != nil {
			r.hint(fmt.Sprintf("%s · %d IR · %d reads", stage, v.Instructions, v.Samples))
		}
	}
	r.hint(fmt.Sprintf("%d B per object · %d samplers", c.Instance, c.Slots))
	r.hint(fmt.Sprintf("Estimated %d B per evaluation before caching", c.Traffic))
	for _, t := range c.Textures {
		r.hint(t.Parameter + " · " + t.Format)
		r.hint(fmt.Sprintf("%dx%d · %d mips · %.2f MiB", t.Width, t.Height, t.Mips, float64(t.Bytes)/(1<<20)))
	}
	if len(c.Programs) == 0 {
		r.hint("Save to measure compiled programs.")
	}
	for _, pass := range []string{"surface", "shadow", "picking"} {
		if n := c.Programs[pass]; n > 0 {
			r.hint(fmt.Sprintf("%s · %.1f KiB", pass, float64(n)/1024))
		}
	}
	for _, msg := range c.Warnings {
		r.hint(msg)
	}
	for _, suggestion := range c.Suggestions {
		r.hint(suggestion)
	}
	if len(c.Wires) == 0 {
		return
	}
	q := &w.quality
	last := (len(c.Wires) - 1) / 8
	q.wirePage = min(max(q.wirePage, 0), last)
	r.heading(fmt.Sprintf("Operations · %d / %d", q.wirePage+1, last+1))
	r.pair("Previous", func() { q.wirePage--; w.refresh() }, "Next", func() { q.wirePage++; w.refresh() })
	for _, op := range c.Wires[q.wirePage*8 : min((q.wirePage+1)*8, len(c.Wires))] {
		label := string(op.Stage) + " · " + op.Op
		if len(op.Origins) == 0 {
			r.hint(label)
			continue
		}
		path := op.Origins[0]
		r.button(label+" · "+strings.TrimPrefix(path, "nodes/"), func() { w.goToOrigin(path) })
	}
}

func (w *Workspace) qualityPanel(r controls) {
	q := &w.quality
	if q.profile == "" {
		q.profile, q.kind, q.width, q.height, q.filter, q.file = "Mobile", "uv", 256, 256, "linear", "Content/Alternative.material"
	}
	if q.busy {
		r.hint("Preparing candidate…")
		return
	}
	w.costToggle(r)
	r.choose("Profile", []string{"Desktop", "Handheld", "Mobile"}, q.profile, func(v string) { q.profile = v; w.refresh() })
	budget, err := w.state.Budget(q.profile)
	if err != nil {
		r.hint(err.Error())
		return
	}
	if p, err := m.Compile(w.state.Doc); err == nil {
		doc := authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
		if c, e := doc.MaterialProfile(w.state, p, q.profile, nil); e == nil {
			r.hint(fmt.Sprintf("%d IR ops  /  %d samples", c.Instructions, c.Samples))
			r.hint(fmt.Sprintf("%.2f MiB  /  %d B per object", float64(c.Bytes)/(1<<20), c.Instance))
			for _, msg := range c.Warnings {
				r.hint(msg)
			}
		}
	}
	r.heading("Profile limits")
	for _, v := range []struct {
		name string
		ptr  *int
	}{{"IR ops", &budget.Instructions}, {"Samples", &budget.Samples}, {"Texture MiB", &budget.TextureMiB}, {"Object bytes", &budget.InstanceBytes}} {
		r.field(v.name, strconv.Itoa(*v.ptr), func(value string) {
			n, e := strconv.Atoi(value)
			if e != nil {
				w.report(e)
				return
			}
			*v.ptr = n
			w.edit(func(s *ms.State) error { return s.SetBudget(q.profile, budget) })
		})
	}
	if w.state.Quality != nil && w.state.Quality.Recipe != nil {
		r.heading("Published alternative")
		r.button("Restore editable source", func() {
			w.edit(func(s *ms.State) error {
				src, e := s.SourceMaterial()
				if e == nil {
					*s = src
				}
				return e
			})
		})
		r.button("Regenerate from recipe", func() {
			source, e := w.state.SourceMaterial()
			if e != nil {
				w.report(e)
				return
			}
			w.makeAlternative(source, *w.state.Quality.Recipe)
		})
	} else {
		r.heading("Make an alternative")
		r.button("Find cheaper alternative", func() { w.makeAlternative(w.state, ms.BakeRecipe{}) })
		r.choose("Operation", []string{"uv", "lut", "pack", "resize", "optional"}, q.kind, func(v string) { q.kind = v; q.node = ""; w.refresh() })
		nodes, axes := []string{}, []string{}
		if g, e := ms.OpenGraph(&w.state.Doc, ""); e == nil {
			for _, id := range g.Order {
				switch g.Types[id] {
				case m.Float:
					axes = append(axes, id)
					fallthrough
				case m.Color, m.Vec3, m.Vec4:
					nodes = append(nodes, id)
				}
			}
		}
		switch q.kind {
		case "optional":
			opt := []string{}
			for _, l := range ms.Layers(w.state.Doc) {
				if l.Enabled {
					opt = append(opt, l.ID)
				}
			}
			r.choose("Skip layer", append([]string{""}, opt...), q.layer, func(v string) { q.layer = v })
		case "pack":
			r.hint("Scalar channel node IDs, in RGBA order")
			r.field("Channels", q.channels, func(v string) { q.channels = v })
		case "resize":
			tex := []string{""}
			for _, p := range w.state.Doc.Parameters {
				if p.Type == m.Texture2D {
					tex = append(tex, p.ID)
				}
			}
			r.choose("Data texture", tex, q.node, func(v string) { q.node = v })
		default:
			r.choose("Wire", append([]string{""}, nodes...), q.node, func(v string) { q.node = v })
			if q.kind == "lut" {
				r.choose("Axis", append([]string{""}, axes...), q.axis, func(v string) { q.axis = v })
			}
			r.hint("Freeze current values by parameter ID")
			r.field("Freeze", q.frozen, func(v string) { q.frozen = v })
		}
		if q.kind != "optional" {
			r.field("Width", strconv.Itoa(q.width), func(v string) {
				n, e := strconv.Atoi(v)
				if e != nil {
					w.report(e)
				} else {
					q.width = n
				}
			})
			if q.kind != "lut" {
				r.field("Height", strconv.Itoa(q.height), func(v string) {
					n, e := strconv.Atoi(v)
					if e != nil {
						w.report(e)
					} else {
						q.height = n
					}
				})
			}
			if q.kind != "resize" {
				r.choose("Filter", []string{"linear", "nearest"}, q.filter, func(v string) { q.filter = v })
			}
		}
		r.button("Generate and compare", func() {
			recipe := ms.BakeRecipe{Kind: q.kind, Node: q.node, Width: q.width, Height: q.height, Filter: q.filter}
			switch q.kind {
			case "lut":
				recipe.Axis = q.axis
				fallthrough
			case "uv":
				recipe.Frozen = map[string][]matrix.Float{}
				for _, id := range strings.Fields(q.frozen) {
					p := ms.Parameter(&w.state.Doc, id)
					if p == nil {
						w.status("No parameter " + id)
						return
					}
					recipe.Frozen[id] = p.Default
				}
			case "pack":
				recipe.Channels = strings.Fields(q.channels)
			case "optional":
				recipe.Layers = []string{q.layer}
			}
			w.makeAlternative(w.state, recipe)
		})
	}
	if q.candidate != nil && q.master == ms.Revision(w.state) {
		r.heading("Candidate")
		if q.candidate.IsAlternative() {
			recipe := q.candidate.Quality.Recipe
			r.hint("Recipe · " + recipe.Kind + " " + recipe.Node + " " + strings.Join(recipe.Layers, " ") + strings.Join(recipe.Channels, " "))
			if recipe.Kind != "optional" {
				r.hint(fmt.Sprintf("%dx%d · %s", recipe.Width, recipe.Height, recipe.Filter))
			}
		}
		w.evaluatePanel(r, *q.candidate)
		if q.cost != nil {
			r.hint(fmt.Sprintf("%d IR ops  /  %d samples", q.cost.Instructions, q.cost.Samples))
			r.hint(fmt.Sprintf("%.2f MiB  /  %d B per object", float64(q.cost.Bytes)/(1<<20), q.cost.Instance))
		}
		r.field("Save path", q.file, func(v string) { q.file = v })
		r.button("Publish as new asset", w.publishAlternative)
		r.button("Dismiss comparison", func() { q.candidate = nil; w.clearAudition(); w.requestPreview(); w.refresh() })
	}
	r.heading("Release profile")
	if w.state.Quality != nil {
		if a, ok := w.state.Quality.Approved[q.profile]; ok {
			r.hint("Approved " + a.Asset)
			r.button("Remove approval", func() { w.edit(func(s *ms.State) error { delete(s.Quality.Approved, q.profile); return nil }) })
		}
	}
	r.button("Approve published material", func() {
		w.pick("Material", func(key string) {
			if key == w.assetID {
				w.status("Choose a separate material")
				return
			}
			doc := authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
			w.edit(func(s *ms.State) error { return doc.ApproveStudio(s, q.profile, key, w.exploration.gallery.protect) })
		})
	})
	r.hint("Save the master, then set Material quality in project settings.")
}
func (w *Workspace) makeAlternative(source ms.State, recipe ms.BakeRecipe) {
	q := &w.quality
	if q.busy {
		return
	}
	if w.previewStatus() != "Live" {
		w.status("Wait for a live preview.")
		return
	}
	// Keep the original pinned for successive resolution comparisons.
	if !w.exploration.gallery.comparing {
		w.clearAudition()
	}
	locks := slices.Clone(w.exploration.gallery.protect)
	doc := &authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
	rev, profile, host := ms.Revision(w.state), q.profile, w.Host
	q.busy = true
	w.refresh()
	go func() {
		var candidate ms.State
		var err error
		if recipe.Kind == "" {
			candidate, err = doc.OptimizeStudio(context.Background(), source, profile, locks)
		} else {
			candidate, err = doc.BakeStudio(context.Background(), source, recipe, locks)
		}
		var cost authoring.MaterialCost
		if err == nil {
			var program m.Program
			program, err = m.Compile(candidate.Doc)
			if err == nil {
				cost, err = doc.MaterialProfile(candidate, program, profile, nil)
			}
		}
		host.RunOnMainThread(func() {
			q.busy = false
			if !w.active || w.inspector != "explore" || w.exploration.tool != "Quality" || rev != ms.Revision(w.state) {
				return
			}
			w.refresh()
			if err != nil {
				w.report(err)
				return
			}
			if w.preview.pinned == nil {
				err = w.preview.compare()
			}
			if err != nil {
				w.report(err)
				return
			}
			q.master = rev
			q.candidate = &candidate
			q.cost = &cost
			w.exploration.audition = &candidate
			w.exploration.gallery.comparing = true
			w.requestPreview()
			w.status("Original on left, alternative on right. The master is unchanged.")
		})
	}()
}
func (w *Workspace) publishAlternative() {
	q := &w.quality
	if q.busy || q.candidate == nil || q.master != ms.Revision(w.state) {
		return
	}
	doc := &authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
	if err := doc.CheckStudioPath(q.file); err != nil {
		w.report(err)
		return
	}
	file, host, source, rev, candidate := q.file, w.Host, w.assetID, ms.Revision(w.baseline), *q.candidate
	q.busy = true
	w.refresh()
	go func() {
		p, err := authoring.PrepareStudioPublication(context.Background(), candidate, file)
		host.RunOnMainThread(func() {
			q.busy = false
			if !w.active || w.inspector != "explore" || w.exploration.tool != "Quality" || w.assetID != source || q.master != ms.Revision(w.state) || doc.Files != w.ed.ProjectFileSystem() {
				return
			}
			w.refresh()
			if err == nil {
				err = doc.PublishStudio(context.Background(), p, source, rev)
			}
			if err != nil {
				w.report(err)
				return
			}
			ids := []string{}
			for _, f := range p.Files {
				ids = append(ids, f.ID)
			}
			w.ed.Events().OnContentAdded.Execute(ids)
			w.status("Published " + file + ". Approve it on the master to include it in a profile.")
		})
	}()
}
