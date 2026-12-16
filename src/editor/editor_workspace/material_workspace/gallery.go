// Copyright (c) 2026 Brent Farris. MIT License.
package material_workspace

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/image/draw"
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type galleryView struct {
	evaluation                                   string
	data                                         ms.Gallery
	revision, name, description, selected, layer string
	seed                                         int64
	ranges                                       map[string][2]matrix.Float
	protect                                      []ms.Lock
	picks                                        []string
	comparing                                    bool
	job                                          *sheetJob
	images                                       []studyImage
}
type sheetJob struct{ cancel context.CancelFunc }
type studyImage struct {
	label string
	image *image.RGBA
}

func (w *Workspace) loadGallery() {
	g := &w.exploration.gallery
	if w.assetID == "" {
		return
	}
	data, rev, err := authoring.LoadGallery(w.ed.ProjectFileSystem(), w.assetID)
	if err != nil {
		w.report(err)
		return
	}
	if g.data.Asset != data.Asset {
		g.cancelSheet()
		*g = galleryView{}
	}
	g.data, g.revision = data, rev
	w.refresh()
}
func (w *Workspace) forkGallery(randomize bool) {
	g := &w.exploration.gallery
	if g.data.Asset != w.assetID {
		w.loadGallery()
	}
	b := ms.Branch{Name: g.name, Parent: g.selected, Description: g.description, Origin: "artist"}
	base, s := w.baseline, w.state
	if randomize {
		recipe := ms.Generation{Seed: g.seed, Ranges: g.ranges, Protect: g.protect}
		b.Recipe, b.Origin = &recipe, "generated"
		base = w.state
		if g.selected != "" {
			p, err := g.data.Find(g.selected)
			if err != nil {
				w.report(err)
				return
			}
			base = g.data.Sources[p.Revision]
		}
		var err error
		s, err = recipe.Generate(base, nil)
		if err != nil {
			w.report(err)
			return
		}
	}
	d := authoring.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache()}
	_, err := d.ForkGallery(context.Background(), w.assetID, g.revision, b, base, s)
	if err != nil {
		w.report(err)
		return
	}
	g.selected, g.name, g.description, g.picks = b.Name, "", "", nil
	if randomize {
		g.seed++
	}
	w.loadGallery()
	w.status("Saved branch " + b.Name)
}
func (w *Workspace) galleryPanel(r controls) {
	g := &w.exploration.gallery
	if w.assetID == "" {
		r.hint("Save the material to start a shared gallery.")
		return
	}
	if g.data.Asset != w.assetID {
		r.button("Load gallery", "Load the saved material's shared branches and their source revisions from the project.", w.loadGallery)
		return
	}
	r.heading("Project branches")
	r.button("Render branch comparisons", "Render matching views of the working material and gallery branches so their appearance can be compared.", func() {
		rig := []string{"studio", "daylight", "night", "studio"}[w.preview.rig]
		shots := []studyShot{{"Working copy", rig, w.state}}
		for _, b := range g.data.Branches {
			if g.selected != "" && g.selected != b.Name {
				continue
			}
			shots = append(shots, studyShot{b.Name, rig, g.data.Sources[b.Revision]})
			if len(shots) == 8 {
				break
			}
		}
		w.renderSheet(shots, true)
	})
	w.showSheet(r)
	r.pair("Return to the working material and clear branch picks, or refresh the branch list from the project.", "Working copy", func() { g.selected = ""; g.picks = nil; w.restoreStudy() }, "Refresh", w.loadGallery)
	for _, row := range branchRows(g.data.Branches) {
		label := row.label
		if g.selected == row.name {
			label = "• " + label
		}
		r.button(label, "Select "+row.name+" for comparison, copying or merging. Selecting a branch leaves the working graph intact.", func() { g.selected = row.name; g.picks = nil; w.restoreStudy() }).SetAttribute("data-branch", row.name)
	}
	if b, err := g.data.Find(g.selected); err == nil {
		source := g.data.Sources[b.Revision]
		r.heading(b.Name + " · " + b.Origin)
		if b.Description != "" {
			r.hint(b.Description)
		}
		r.pair("Preview the branch alongside the working material, or restore the working preview without applying changes.", "Compare", func() { w.compareStudy(source) }, "Restore", w.restoreStudy)
		r.root.Children[len(r.root.Children)-1].Children[0].SetAttribute("data-review", "compare")
		r.pair("Replace the working graph with this branch or save the branch as a separate material asset.", "Use branch", func() { w.useStudy(source) }, "Save copy", func() {
			if w.useStudy(source) {
				w.report(w.Save(true))
			}
		})
		r.button("Blend numeric controls 50%", "Move compatible numeric controls halfway from the working values toward this branch's values.", func() {
			s, err := ms.BlendControls(w.state, source, .5, nil)
			if err != nil {
				w.report(err)
				return
			}
			w.useStudy(s)
		})
		layers := ms.Layers(source.Doc)
		if len(layers) > 0 {
			ids := make([]string, len(layers))
			for i, l := range layers {
				ids[i] = l.ID
			}
			if !slices.Contains(ids, g.layer) {
				g.layer = ids[0]
			}
			r.choose("Effect", "Choose the effect layer to copy from the selected branch into the working graph.", ids, g.layer, func(value string) { g.layer = value })
			r.button("Copy effect into working graph", "Import the selected layer and its dependencies from this branch into the working material.", func() {
				s, err := ms.Transplant(w.state, source, g.layer, nil)
				if err != nil {
					w.report(err)
					return
				}
				w.useStudy(s)
			})
		}
		review := ms.Review(g.data.Sources[b.Base], w.state, source)
		for _, p := range review.Conflicts {
			r.hint("Conflict · " + p)
		}
		if len(review.Available) > 0 {
			r.heading("Accept from this branch")
			for _, p := range review.Available {
				r.check(p, "Include the branch's change to "+p+" the next time you merge selected changes.", slices.Contains(g.picks, p), func(on bool) {
					g.picks = slices.DeleteFunc(g.picks, func(x string) bool { return x == p })
					if on {
						g.picks = append(g.picks, p)
					}
				})
			}
			r.button("Merge selected changes", "Apply the checked changes from this branch to the working material.", func() {
				if len(g.picks) == 0 {
					w.status("Select at least one change.")
					return
				}
				s, err := review.Merge(w.state, source, g.picks, nil)
				if err != nil {
					w.report(err)
					return
				}
				g.picks = nil
				w.useStudy(s)
			})
		}
	}
	r.heading("Fork or generate")
	r.field("Name", "Sets the name of the next branch created with Fork working or Generate.", g.name, func(s string) { g.name = s })
	r.field("Notes", "Record a description with the next branch so collaborators can see what it explores.", g.description, func(s string) { g.description = s })
	r.field("Seed", "Sets the random sequence used by Generate. Use the same seed, source and ranges to reproduce a variation.", strconv.FormatInt(g.seed, 10), func(s string) {
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			w.report(err)
			return
		}
		g.seed = v
	})
	r.pair("Fork working creates a branch from the working copy. Generate varies eligible controls on the selected branch or working copy.", "Fork working", func() { w.forkGallery(false) }, "Generate", func() { w.forkGallery(true) })
	r.hint("Generate uses the selected branch or working copy. Leave ranges unchecked to vary all eligible controls.")
	from := w.state
	if b, e := g.data.Find(g.selected); e == nil {
		from = g.data.Sources[b.Revision]
	}
	for _, p := range from.Doc.Parameters {
		if p.Type != "float" || p.Range == nil {
			continue
		}
		v, on := g.ranges[p.ID]
		r.check(p.ID, "Include "+p.ID+" in the controls to vary. Leave all ranges unchecked to vary every eligible control.", on, func(on bool) {
			if g.ranges == nil {
				g.ranges = map[string][2]matrix.Float{}
			}
			if on {
				g.ranges[p.ID] = *p.Range
			} else {
				delete(g.ranges, p.ID)
			}
			w.refresh()
		})
		if on {
			r.vector("Range", "Sets the lowest and highest values Generate may choose for "+p.ID+".", v[:], func(v []matrix.Float) { g.ranges[p.ID] = [2]matrix.Float(v) })
		}
	}
	protect := func(lock ms.Lock) {
		r.check("Keep "+lock.ID, "Preserve this "+lock.Kind+" when generating a variation.", slices.Contains(g.protect, lock), func(on bool) {
			g.protect = slices.DeleteFunc(g.protect, func(v ms.Lock) bool { return v == lock })
			if on {
				g.protect = append(g.protect, lock)
			}
		})
	}
	for _, l := range ms.Layers(from.Doc) {
		protect(ms.Lock{Kind: "layer", ID: l.ID})
	}
	for _, p := range from.Doc.Parameters {
		if p.Type == "float" {
			protect(ms.Lock{Kind: "parameter", ID: p.ID})
		}
	}
}

type branchRow struct{ name, label string }

func branchRows(branches []ms.Branch) []branchRow {
	children := map[string][]string{}
	for _, b := range branches {
		children[b.Parent] = append(children[b.Parent], b.Name)
	}
	var rows []branchRow
	var walk func(string, int)
	walk = func(parent string, level int) {
		for _, name := range children[parent] {
			rows = append(rows, branchRow{name, strings.Repeat("  ", min(level, 8)) + "└ " + name})
			walk(name, level+1)
		}
	}
	walk("", 0)
	return rows
}
func (w *Workspace) compareStudy(s ms.State) {
	x := &w.exploration
	if x.audition == nil {
		if w.preview.pinned != nil {
			w.status("Release Compare before comparing a branch.")
			return
		}
		if err := w.preview.compare(); err != nil {
			w.report(err)
			return
		}
		x.gallery.comparing = true
	}
	x.audition = &s
	w.requestPreview()
	w.refresh()
	w.status("Working copy on left · branch on right")
}
func (w *Workspace) restoreStudy() {
	w.clearAudition()
	w.requestPreview()
	w.refresh()
}
func (w *Workspace) useStudy(s ms.State) bool {
	w.restoreStudy()
	s.Protections = w.state.Protections
	return w.edit(func(dst *ms.State) error { *dst = s.Clone(); return nil })
}
func (g *galleryView) cancelSheet() {
	if g.job != nil {
		g.job.cancel()
		g.job = nil
	}
}

type studyShot struct {
	label, rig string
	source     ms.State
}

func (w *Workspace) auditionPanel(r controls) {
	x, p := &w.exploration, &w.preview
	w.motionPanel(r)
	r.heading("Shader clock")
	r.check("Freeze time", "Hold the shader's time input at the current preview time. Turn off to let time-dependent effects animate.", x.frozen, func(v bool) { x.frozen = v })
	r.slider("Set shader time in seconds and freeze it at that point so animated effects can be compared on a single frame.", x.clock, 0, 30, false, func(v matrix.Float, _ bool) { x.clock = v; x.frozen = true })
	r.labeledSlider("Exposure", "Set preview brightness for local lighting rigs. Stage uses its own lighting environment.", p.exposure, .01, 8, false, func(v matrix.Float, _ bool) { p.exposure = v })
	r.heading("Lighting studies")
	for _, scene := range []struct {
		title, mesh string
		rig         int
		time        matrix.Float
	}{
		{"Reflection · glass", "sphere", 1, 0}, {"Character · selected mesh", "selected", 0, 0}, {"Hard surface", "cube", 1, 0}, {"Stylized", "capsule", 0, 0}, {"Accumulation", "plane", 1, 0}, {"Emission", "sphere", 2, 1.5},
	} {
		r.button(scene.title, fmt.Sprintf("Preview the %s mesh under %s lighting at exposure 1 with shader time frozen at %g seconds.", scene.mesh, rigs[scene.rig], scene.time), func() {
			if err := p.mesh(scene.mesh); err != nil {
				w.report(err)
				return
			}
			p.lighting(scene.rig, 1)
			x.clock, x.frozen = scene.time, true
			w.syncStudyMenus()
			w.refresh()
		})
	}
	r.button("Render lighting contact sheet", "Render the current material in Studio, Daylight and Night lighting for side-by-side review.", func() {
		var shots []studyShot
		for _, rig := range []string{"studio", "daylight", "night"} {
			shots = append(shots, studyShot{rig, rig, w.state})
		}
		w.renderSheet(shots, false)
	})
	w.showSheet(r)
}

func (w *Workspace) showSheet(r controls) {
	g := &w.exploration.gallery
	if g.job != nil {
		r.button("Cancel render", "Stop the contact sheet render in progress. The working material stays unchanged.", func() { g.cancelSheet(); w.refresh() })
	}
	for i, card := range g.images {
		r.heading(card.label)
		w.studyImage(r, card.image, i)
	}
}
func (w *Workspace) renderSheet(shots []studyShot, diff bool) {
	g := &w.exploration.gallery
	g.cancelSheet()
	ctx, cancel := context.WithCancel(context.Background())
	job := &sheetJob{cancel}
	g.job = job
	g.images = nil
	g.evaluation = ""
	root, host, exposure := w.ed.ProjectFileSystem().Root.Name(), w.Host, w.preview.exposure
	frames := make([]automation.StudioFrame, len(shots))
	frame, err := w.studyFrame(w.state, 240, 134)
	if err != nil {
		g.cancelSheet()
		w.report(err)
		return
	}
	for i, shot := range shots {
		frame.Revision = ms.Revision(shot.source)
		frame.Sky, err = authoring.StudioEnvironment(shot.rig, exposure, w.preview.azimuth)
		if err != nil {
			g.cancelSheet()
			w.report(err)
			return
		}
		frames[i] = frame
	}
	w.status("Rendering isolated Vulkan studies…")
	w.refresh()
	go func() {
		var cards []studyImage
		var failure error
		for i, s := range shots {
			img, err := automation.StudioFrameThumbnail(ctx, root, s.source, frames[i])
			if err != nil {
				failure = err
				break
			}
			cards = append(cards, studyImage{s.label, img})
			if diff && len(cards) > 1 {
				delta, score := differenceImage(cards[0].image, img)
				cards = append(cards, studyImage{fmt.Sprintf("Absolute difference · RMS %.4f", score), delta})
			}
		}
		if ctx.Err() != nil {
			return
		}
		host.RunOnMainThread(func() {
			defer cancel()
			if job != g.job || ctx.Err() != nil {
				return
			}
			g.job = nil
			g.images = cards
			if failure != nil {
				w.report(failure)
			} else {
				w.status("Vulkan studies ready")
			}
			w.refresh()
		})
	}()
}

func differenceImage(a, b *image.RGBA) (*image.RGBA, float64) {
	dst := image.NewRGBA(a.Bounds())
	var sum float64
	for i := 0; i < len(dst.Pix); i += 4 {
		for j := range 3 {
			v := math.Abs(float64(a.Pix[i+j]) - float64(b.Pix[i+j]))
			sum += v * v
			dst.Pix[i+j] = byte(v)
		}
		dst.Pix[i+3] = 255
	}
	return dst, math.Sqrt(sum/(float64(len(dst.Pix)/4)*3)) / 255
}
func (w *Workspace) studyImage(r controls, img *image.RGBA, slot int) *element {
	small := image.NewRGBA(image.Rect(0, 0, 240, 134))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
	key := fmt.Sprintf("__editor/material/study/%d", slot)
	cache := w.Host.TextureCache()
	tex, ok := cache.Find(key, textures.TextureFilterLinear)
	if ok {
		tex.WritePixels(w.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, 240, 134}, Pixels: small.Pix}})
	} else {
		var err error
		tex, err = cache.InsertRawTexture(key, small.Pix, 240, 134, textures.TextureFilterLinear)
		if err != nil {
			w.report(err)
			return nil
		}
	}
	card := r.add("study")
	card.UI.ToImage().SetTexture(tex)
	return card
}
func (w *Workspace) perfPanel(r controls) {
	x := &w.exploration
	r.heading("Vulkan frame timings")
	if w.diagnostics.cancel != nil {
		r.button("Cancel measurement", "Stop the running diagnostic measurement without changing the material.", func() {
			w.cancelDiagnostics()
			w.status("Measurement canceled")
			w.refresh()
		})
		return
	}
	w.gpuPanel(r)
	r.button("Show fragment coverage", "Color pixels by the number of overlapping fragments with depth testing disabled. Cyan means one and red means five or more.", func() {
		w.status("Replaying geometry…")
		w.refresh()
		w.RequestOverdraw(func(img *image.RGBA, err error) {
			w.refresh()
			if err != nil {
				w.report(err)
				return
			}
			x.coverage = img
			w.status("Coverage ready")
		})
	})
	if x.coverage != nil {
		w.studyImage(r, x.coverage, 20)
		r.hint("Cyan 1 · green 2 · yellow 3 · orange 4 · red 5 or more. Depth test disabled.")
	}
	w.costPanel(r)
}
