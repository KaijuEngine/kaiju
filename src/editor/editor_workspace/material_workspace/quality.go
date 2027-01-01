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
	"kaijuengine.com/localization"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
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
	storage, clock                                                   string
	geometry                                                         bool
	padding                                                          int
	clip                                                             string
	loopClip, rootMotion                                             bool
	tiled                                                            bool
	origin, tiles                                                    [2]int
	start, fps                                                       matrix.Float
	frames, columns                                                  int
	candidate                                                        *ms.State
	master                                                           string
	cost                                                             *authoring.MaterialCost
	job                                                              context.Context
	cancel                                                           context.CancelFunc
}

func (q *qualityState) startJob() context.Context {
	q.job, q.cancel = context.WithCancel(context.Background())
	return q.job
}

func (q *qualityState) cancelJob() {
	if q.cancel != nil {
		q.cancel()
	}
	q.job, q.cancel = nil, nil
}

func (w *Workspace) costPanel(r controls) {
	r.heading(r.w.messages().Label("editor.material.controls.staticAnalysis", "Static analysis"))
	w.costToggle(r)
	s := w.previewSource()
	program, err := m.Compile(s.Doc)
	if err != nil {
		r.hint(r.w.diagnostic(err.Error()))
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
		r.hint(r.w.diagnostic(err.Error()))
		return
	}
	for _, stage := range []m.Stage{m.Vertex, m.Fragment} {
		if v := c.Stages[stage]; v != nil {
			r.readout(w.messages().FormatLabel("editor.material.more.reads", "{stage} · {operations} IR · {samples} reads", localization.Args{"stage": w.fixedCaption(string(stage)), "operations": v.Instructions, "samples": v.Samples}), w.messages().Label("editor.material.help.stageCost", "Compiled intermediate operations and texture sampling instructions for this shader stage."))
		}
	}
	r.readout(w.messages().FormatLabel("editor.material.more.instance", "{bytes} B per object · {samplers} samplers", localization.Args{"bytes": c.Instance, "samplers": c.Slots}), w.messages().Label("editor.material.help.bytes", "Bytes of material data per object and the number of sampler slots used by the shader."))
	r.readout(w.messages().FormatLabel("editor.material.more.traffic", "Estimated {bytes} B per evaluation before caching", localization.Args{"bytes": c.Traffic}), w.messages().Label("editor.material.help.read", "Estimated texture bytes read in one evaluation, before accounting for cache reuse."))
	for _, t := range c.Textures {
		r.readout(t.Parameter+" · "+t.Format, w.messages().Label("editor.material.help.pixelFormat", "The texture parameter and the pixel format stored for that texture."))
		r.readout(fmt.Sprintf("%dx%d · %d mips · %.2f MiB", t.Width, t.Height, t.Mips, float64(t.Bytes)/(1<<20)), w.messages().Label("editor.material.help.dimensions", "Base texture dimensions, number of mip levels and estimated memory used by the texture."))
	}
	if len(c.Programs) == 0 {
		r.hint(w.messages().Label("editor.material.help.measure", "Save to measure compiled programs."))
	}
	for _, pass := range []string{"surface", "shadow", "picking", "motion"} {
		if n := c.Programs[pass]; n > 0 {
			r.readout(fmt.Sprintf("%s · %.1f KiB", w.fixedCaption(pass), float64(n)/1024), w.messages().Label("editor.material.help.program", "Compiled shader program size for this rendering pass, in kibibytes."))
		}
	}
	for _, msg := range c.Warnings {
		r.hint(w.diagnostic(msg))
	}
	for _, suggestion := range c.Suggestions {
		r.hint(w.diagnostic(suggestion))
	}
	if len(c.Wires) == 0 {
		return
	}
	q := &w.quality
	last := (len(c.Wires) - 1) / 8
	q.wirePage = min(max(q.wirePage, 0), last)
	r.heading(w.messages().FormatLabel("editor.material.more.page", "Operations · {current} / {total}", localization.Args{"current": q.wirePage + 1, "total": last + 1}))
	r.pair(w.messages().Label("editor.material.help.operation", "Page through the shader operations and their estimated costs. Select an operation to locate it in the graph."), "Previous", func() { q.wirePage--; w.refresh() }, "Next", func() { q.wirePage++; w.refresh() })
	for _, op := range c.Wires[q.wirePage*8 : min((q.wirePage+1)*8, len(c.Wires))] {
		label := w.fixedCaption(string(op.Stage)) + " · " + op.Op
		if len(op.Origins) == 0 {
			r.hint(label)
			continue
		}
		path := op.Origins[0]
		r.button(label+" · "+strings.TrimPrefix(path, "nodes/"), w.messages().Label("editor.material.help.jump", "Jump to the graph node responsible for this cost. Counts describe compiled instructions and texture reads."), func() { w.goToOrigin(path) })
	}
}

func (w *Workspace) bakeInputs(r controls) {
	q := &w.quality
	clocks := []string{"Static", "Snapshot"}
	if q.kind == "uv" {
		r.check(r.w.messages().Label("editor.material.controls.bakeMeshInputs", "Bake mesh inputs"), w.messages().Label("editor.material.help.geometry", "Sample geometry-dependent inputs from the preview mesh when baking UVs. Overlapping UVs share the same texture pixels."), q.geometry, func(on bool) { q.geometry = on; w.refresh() })
		if q.geometry {
			r.hint(w.messages().Label("editor.material.help.overlaps", "Overlapping UVs share texels. Extend island edges to prevent filtering seams."))
			r.field(r.w.messages().Label("editor.material.controls.paddingPx", "Padding (px)"), w.messages().Label("editor.material.help.padding", "Extend colors this many pixels beyond UV island edges to reduce seams when filtering the baked texture."), strconv.Itoa(q.padding), func(value string) {
				n, err := strconv.Atoi(value)
				if err != nil || n < 0 || n > 32 {
					w.status(w.messages().Label("editor.material.help.paddingRange", "Enter a whole number from 0 to 32 for mesh padding."))
					w.refresh()
					return
				}
				q.padding = n
			})
			motion := &w.preview.motion
			poses := []string{"Rest pose"}
			for _, clip := range motion.clips {
				poses = append(poses, "Clip · "+clip.Name)
			}
			current := poses[0]
			if q.clip != "" {
				current = "Clip · " + q.clip
				if !slices.Contains(poses, current) {
					q.clip, current = "", poses[0]
				}
			}
			if len(poses) > 1 {
				r.chooseFixed(r.w.messages().Label("editor.material.controls.meshPose", "Mesh pose"), w.messages().Label("editor.material.help.pose", "Choose the rest pose or a clip to sample when baking inputs from the mesh."), poses, current, func(label string) {
					clip, animated := strings.CutPrefix(label, "Clip · ")
					if w.preview.pinned != nil && animated != (motion.palette != nil) {
						w.status(w.messages().Label("editor.material.help.dismissPose", "Dismiss the comparison before switching between rest and animated poses."))
						w.refresh()
						return
					}
					var pose authoring.StudioPose
					q.clip = ""
					if animated {
						q.clip = clip
						pose = authoring.StudioPose{Clip: clip, Time: float64(q.start), Loop: q.loopClip, RootMotion: q.rootMotion}
					}
					w.changePose(pose, false)
				})
				if motion.pose().Clip != "" {
					r.button(r.w.messages().Label("editor.material.controls.useAuditionPose", "Use audition pose"), w.messages().Label("editor.material.help.audition", "Copy the audition clip, current time, looping and root motion into a snapshot bake."), func() {
						pose := motion.pose()
						q.clip, q.start = pose.Clip, matrix.Float(pose.Time)
						q.loopClip, q.rootMotion = pose.Loop, pose.RootMotion
						q.clock = "Snapshot"
						w.refresh()
					})
				}
			}
			if q.clip != "" {
				clocks = []string{"Snapshot"}
				if q.clock == "Static" {
					q.clock = "Snapshot"
				}
				r.check(r.w.messages().Label("editor.material.controls.loopClip", "Loop clip"), w.messages().Label("editor.material.help.loop", "Repeat the animation when sample times extend past the end of the clip."), q.loopClip, func(on bool) { q.loopClip = on })
				r.check(r.w.messages().Label("editor.material.controls.rootMotion", "Root motion"), w.messages().Label("editor.material.help.rootMotion", "Include the animated root's movement when sampling mesh positions for the bake."), q.rootMotion, func(on bool) { q.rootMotion = on })
				r.hint(w.messages().Label("editor.material.help.sharedTiming", "Clip and shader share the same start time and frame rate."))
			}
		}
		r.check(r.w.messages().Label("editor.material.controls.uVTileRegion", "UV tile region"), w.messages().Label("editor.material.help.tileRegion", "Bake a rectangular region of UV tiles instead of just the unit square. Every frame covers the full region."), q.tiled, func(on bool) { q.tiled = on; w.refresh() })
		if q.tiled {
			r.hint(w.messages().Label("editor.material.help.uvFrame", "Each frame covers the full UV region."))
			for _, input := range []struct {
				label, help string
				pair        *[2]int
			}{{w.messages().Label("editor.material.more.originUV", "Origin U / V"), w.messages().Label("editor.material.help.originUV", uvOriginHelp), &q.origin}, {w.messages().Label("editor.material.more.tilesUV", "Tiles U / V"), w.messages().Label("editor.material.help.tilesUV", uvTilesHelp), &q.tiles}} {
				r.vector(input.label, input.help, []matrix.Float{matrix.Float(input.pair[0]), matrix.Float(input.pair[1])}, func(v []matrix.Float) {
					if v[0] != matrix.Round(v[0]) || v[1] != matrix.Round(v[1]) || matrix.Abs(v[0]) > 4096 || matrix.Abs(v[1]) > 4096 {
						w.status(w.messages().Label("editor.material.help.uvBounds", "Enter whole numbers within 4096 tiles of the origin."))
						w.refresh()
						return
					}
					*input.pair = [2]int{int(v[0]), int(v[1])}
				})
			}
		}
		clocks = append(clocks, "Flipbook")
	}
	r.chooseFixed(r.w.messages().Label("editor.material.controls.shaderTime", "Shader time"), w.messages().Label("editor.material.help.clock", "Static bakes a time-independent result. Snapshot samples a single time. Flipbook stores a sequence of frames in one texture."), clocks, q.clock, func(v string) { q.clock = v; w.refresh() })
	if q.clock == "Static" {
		return
	}
	r.vector(r.w.messages().Label("editor.material.controls.startS", "Start (s)"), w.messages().Label("editor.material.help.shaderStart", "Sets the shader time in seconds for a snapshot or the first flipbook frame. A selected mesh clip starts at the same time."), []matrix.Float{q.start}, func(v []matrix.Float) { q.start = v[0] })
	if q.clock == "Flipbook" {
		r.hint(w.messages().Label("editor.material.help.frameSize", "Set the size of one frame below. Use 0 columns for automatic layout."))
		r.vector(r.w.messages().Label("editor.material.controls.fPS", "FPS"), w.messages().Label("editor.material.help.fps", "Sets how many frames to sample per second. With a fixed frame count, increasing FPS shortens the sequence."), []matrix.Float{q.fps}, func(v []matrix.Float) { q.fps = v[0] })
		for _, field := range []struct {
			name, help string
			value      *int
		}{{w.messages().Label("editor.motion.frames", "Frames"), w.messages().Label("editor.material.help.frames", "Sets the number of sampled images in the sequence. A flipbook requires at least two frames."), &q.frames}, {w.messages().Label("editor.studio.columns", "Columns"), w.messages().Label("editor.material.help.columns", "Sets how many frames fit in each row of the sheet. Zero chooses the layout automatically."), &q.columns}} {
			r.field(field.name, field.help, strconv.Itoa(*field.value), func(value string) {
				n, err := strconv.Atoi(value)
				if err != nil {
					w.report(err)
					return
				}
				*field.value = n
			})
		}
	}
}

func bakeSummary(r controls, recipe ms.BakeRecipe, playback bool) {
	r.hint(r.w.messages().Label("editor.material.controls.recipe", "Recipe · ") + recipe.Kind + " " + recipe.Node + " " + strings.Join(recipe.Layers, " ") + strings.Join(recipe.Channels, " "))
	if recipe.Kind == "optional" {
		return
	}
	if err := recipe.Normalize(); err != nil {
		r.hint(r.w.diagnostic(err.Error()))
		return
	}
	width, height := recipe.AtlasSize()
	size := int64(width) * int64(height) * int64(textures.BakedPixelBytes(recipe.Format))
	r.hint(fmt.Sprintf("%dx%d · %s · %s", width, height, strings.ToUpper(recipe.Format), r.w.fixedCaption(recipe.Filter)))
	r.hint(r.w.messages().FormatLabel("editor.material.more.mips", "{size} MiB before mipmaps", localization.Args{"size": fmt.Sprintf("%.2f", float64(size)/(1<<20))}))
	if recipe.Mesh != "" {
		r.hint(r.w.messages().Label("editor.material.controls.mesh", "Mesh · ") + recipe.Mesh)
		r.hint(r.w.messages().FormatLabel("editor.material.more.padding", "Island padding · {size} px", localization.Args{"size": recipe.MeshPadding()}))
		if recipe.Clip != "" {
			label := r.w.fixedCaption("Clip · " + recipe.Clip)
			if recipe.LoopClip {
				label += " · " + r.w.fixedCaption("loop")
			}
			if recipe.RootMotion {
				label += " · " + r.w.fixedCaption("root motion")
			}
			r.hint(label)
		}
	}
	if recipe.Tiles != [2]int{} || recipe.Origin != [2]int{} {
		r.hint(r.w.messages().FormatLabel("editor.material.more.origin", "UV origin {x}, {y} · {width}x{height} tiles", localization.Args{"x": recipe.Origin[0], "y": recipe.Origin[1], "width": recipe.Tiles[0], "height": recipe.Tiles[1]}))
	}
	if recipe.Time != nil {
		r.hint(r.w.messages().Label("editor.material.controls.start", "Start · ") + format(*recipe.Time) + " s")
	}
	if recipe.Frames > 1 {
		r.hint(r.w.messages().FormatLabel("editor.material.more.sequence", "{frames} frames · {width}x{height} each · {fps} FPS", localization.Args{"frames": recipe.Frames, "width": recipe.Width, "height": recipe.Height, "fps": format(recipe.FPS)}))
		if !playback {
			return
		}
		x := &r.w.exploration
		r.check(r.w.messages().Label("editor.material.controls.playFlipbook", "Play flipbook"), r.w.messages().Label("editor.material.help.playFrames", "Advance the baked frames in the preview at the recipe's frame rate. Turn off to inspect a single frame."), !x.frozen, func(on bool) { x.frozen = !on; r.w.refresh() })
		if x.frozen {
			r.hint(r.w.messages().Label("editor.material.controls.previewFrame", "Preview frame"))
			r.slider(r.w.messages().Label("editor.material.help.chooseFrame", "Select a baked frame starting at 0. Frame 0 already includes the start time specified by the recipe."), matrix.Float(recipe.PlaybackFrame(x.clock)), 0, matrix.Float(recipe.Frames-1), true, func(v matrix.Float, _ bool) {
				// Move just inside the frame to avoid a rounded boundary.
				x.clock = (v + .001) / recipe.FPS
			})
		}
		if recipe.Time != nil && *recipe.Time != 0 {
			r.hint(r.w.messages().Label("editor.material.help.frameOffset", "The source clock starts at zero. Frame zero includes the bake offset."))
		}
	}
}

func (w *Workspace) qualityPanel(r controls) {
	q := &w.quality
	if q.profile == "" {
		q.profile, q.kind, q.width, q.height, q.filter, q.file = "Mobile", "uv", 256, 256, "linear", "Content/Alternative.material"
		q.storage, q.clock, q.fps, q.frames = "rgba8", "Static", 24, 16
		q.tiles = [2]int{1, 1}
		q.padding = (ms.BakeRecipe{}).MeshPadding()
	}
	if q.job != nil {
		r.hint(w.messages().Label("editor.material.help.preparing", "Preparing candidate…"))
		r.button(r.w.messages().Label("editor.cancel", "Cancel"), w.messages().Label("editor.material.help.stopCandidate", "Stop preparing this candidate and keep the current material."), func() { q.cancelJob(); w.refresh() })
		return
	}
	w.costToggle(r)
	r.chooseFixed(r.w.messages().Label("editor.lighting.profile", "Profile"), w.messages().Label("editor.material.help.profile", "Choose which device profile to evaluate and edit. Each profile has its own cost limits and approved release material."), []string{"Desktop", "Handheld", "Mobile"}, q.profile, func(v string) { q.profile = v; w.refresh() })
	budget, err := w.state.Budget(q.profile)
	if err != nil {
		r.hint(r.w.diagnostic(err.Error()))
		return
	}
	if p, err := m.Compile(w.state.Doc); err == nil {
		doc := authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
		if c, e := doc.MaterialProfile(w.state, p, q.profile, nil); e == nil {
			r.readout(w.messages().FormatLabel("editor.material.more.instructions", "{operations} IR ops  /  {samples} samples", localization.Args{"operations": c.Instructions, "samples": c.Samples}), w.messages().Label("editor.material.help.instructions", "Totals for compiled intermediate instructions and texture samples. Compare them to the selected profile limits."))
			r.readout(w.messages().FormatLabel("editor.material.more.memory", "{size} MiB  /  {bytes} B per object", localization.Args{"size": fmt.Sprintf("%.2f", float64(c.Bytes)/(1<<20)), "bytes": c.Instance}), w.messages().Label("editor.material.help.estimate", "Estimated texture memory and material data size per object. Compare these values with the selected profile limits."))
			for _, msg := range c.Warnings {
				r.hint(w.diagnostic(msg))
			}
		}
	}
	r.heading(r.w.messages().Label("editor.panel.profileLimits", "Profile limits"))
	for _, v := range []struct {
		name, help string
		ptr        *int
	}{
		{w.messages().Label("editor.material.more.ops", "IR ops"), w.messages().Label("editor.material.help.limitInstructions", "Sets the profile limit on compiled intermediate shader instructions across stages."), &budget.Instructions},
		{w.messages().Label("editor.field.samples", "Samples"), w.messages().Label("editor.material.help.limitReads", "Sets the profile limit on texture sampling instructions in the compiled shader."), &budget.Samples},
		{w.messages().Label("editor.material.more.texSize", "Texture MiB"), w.messages().Label("editor.material.help.limitMemory", "Sets the profile's texture memory budget in mebibytes, including mipmaps."), &budget.TextureMiB},
		{w.messages().Label("editor.material.more.objectSize", "Object bytes"), w.messages().Label("editor.material.help.limitBytes", "Sets the maximum bytes of material instance data per rendered object for this profile."), &budget.InstanceBytes},
	} {
		r.field(v.name, v.help, strconv.Itoa(*v.ptr), func(value string) {
			n, e := strconv.Atoi(value)
			if e != nil {
				w.report(e)
				return
			}
			*v.ptr = n
			w.edit(func(s *ms.State) error { return s.SetBudget(q.profile, budget) })
		})
	}
	comparing := q.candidate != nil && q.master == ms.Revision(w.state)
	if w.state.IsAlternative() {
		r.heading(r.w.messages().Label("editor.panel.publishedAlternative", "Published alternative"))
		bakeSummary(r, *w.state.Quality.Recipe, !comparing)
		r.button(r.w.messages().Label("editor.panel.restoreEditableSource", "Restore editable source"), w.messages().Label("editor.material.help.restore", "Replace this working alternative with the original editable graph stored with its bake recipe."), func() {
			w.edit(func(s *ms.State) error {
				src, e := s.SourceMaterial()
				if e == nil {
					*s = src
				}
				return e
			})
		})
		r.button(r.w.messages().Label("editor.panel.regenerateFromRecipe", "Regenerate from recipe"), w.messages().Label("editor.material.help.rebuild", "Rebuild a candidate from the stored editable source using the published bake settings."), func() {
			source, e := w.state.SourceMaterial()
			if e != nil {
				w.report(e)
				return
			}
			w.makeAlternative(source, *w.state.Quality.Recipe)
		})
	} else {
		r.heading(r.w.messages().Label("editor.panel.makeAnAlternative", "Make an alternative"))
		r.button(r.w.messages().Label("editor.panel.findCheaperAlternative", "Find cheaper alternative"), w.messages().Label("editor.material.help.optimize", "Search for a lower-cost variant of this material and preview the result before publishing it."), func() { w.makeAlternative(w.state, ms.BakeRecipe{}) })
		r.chooseFixed(r.w.messages().Label("editor.panel.operation", "Operation"), w.messages().Label("editor.material.help.operationType", "UV bakes a graph value into a texture. LUT samples one axis. Pack combines channels, Resize resamples a data texture and Optional skips a layer."), []string{"uv", "lut", "pack", "resize", "optional"}, q.kind, func(v string) { q.kind = v; q.node = ""; q.clock = "Static"; q.geometry = false; w.refresh() })
		nodes, axes := []string{}, []string{}
		if g, e := ms.OpenGraph(&w.state.Doc, ""); e == nil {
			for _, id := range g.Order {
				switch g.Types[id] {
				case m.Float:
					axes = append(axes, id)
					fallthrough
				case m.Color, m.Vec2, m.UV, m.Vec3, m.Vec4, m.ObjectPosition, m.WorldNormal, m.ObjectNormal:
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
			r.choose(r.w.messages().Label("editor.panel.skipLayer", "Skip layer"), w.messages().Label("editor.material.help.skip", "Choose the effect layer to omit from this alternative. The original stack stays intact."), append([]string{""}, opt...), q.layer, func(v string) { q.layer = v })
		case "pack":
			r.hint(r.w.messages().Label("editor.panel.scalarChannelNodeIDsInRGBAOrder", "Scalar channel node IDs, in RGBA order"))
			r.field(r.w.messages().Label("editor.panel.channels", "Channels"), w.messages().Label("editor.material.help.channels", "Enter space-separated scalar node IDs in red, green, blue and alpha order. They become channels of one texture."), q.channels, func(v string) { q.channels = v })
		case "resize":
			tex := []string{""}
			for _, p := range w.state.Doc.Parameters {
				if p.Type == m.Texture2D && !ms.IsPaintTexture(p.ID) {
					tex = append(tex, p.ID)
				}
			}
			r.choose(r.w.messages().Label("editor.panel.dataTexture", "Data texture"), w.messages().Label("editor.material.help.dataTexture", "Choose the data texture to resample at the requested output dimensions."), tex, q.node, func(v string) { q.node = v })
		default:
			r.choose(r.w.messages().Label("editor.panel.wire", "Wire"), w.messages().Label("editor.material.help.wire", "Choose the graph node whose output will be replaced by a texture lookup in this alternative."), append([]string{""}, nodes...), q.node, func(v string) { q.node = v })
			if q.kind == "lut" {
				r.choose(r.w.messages().Label("editor.panel.axis", "Axis"), w.messages().Label("editor.material.help.axis", "Choose the scalar input that indexes the lookup table. The bake samples the chosen wire along this axis."), append([]string{""}, axes...), q.axis, func(v string) { q.axis = v })
			}
			r.hint(r.w.messages().Label("editor.panel.freezeCurrentValuesByParameterID", "Freeze current values by parameter ID"))
			r.field(r.w.messages().Label("editor.panel.freeze", "Freeze"), w.messages().Label("editor.material.help.freeze", "Enter space-separated parameter IDs to bake at their current defaults. Those inputs can no longer change the baked result at runtime."), q.frozen, func(v string) { q.frozen = v })
			w.bakeInputs(r)
		}
		if q.kind != "optional" {
			r.heading(r.w.messages().Label("editor.panel.textureOutput", "Texture output"))
			r.chooseFixed(r.w.messages().Label("editor.panel.format", "Format"), w.messages().Label("editor.material.help.format", "Choose the channels and precision of each texel. Eight-bit formats store values from 0 to 1. Floating-point formats preserve a wider range."), []string{"r8", "rg8", "rgba8", "r16f", "rg16f", "rgba16f", "rgba32f"}, q.storage, func(v string) { q.storage = v; w.refresh() })
			if strings.HasSuffix(q.storage, "f") {
				r.hint(r.w.messages().Label("editor.panel.linearFloatingPointKTX", "Linear floating point · KTX"))
			} else {
				r.hint(r.w.messages().Label("editor.panel.linearDataValuesFrom0To1", "Linear data · values from 0 to 1"))
			}
			r.field(r.w.messages().Label("editor.panel.width", "Width"), w.messages().Label("editor.material.help.outputWidth", "Sets the width in texels of the output or each flipbook frame. For a lookup table this sets the number of samples along its axis."), strconv.Itoa(q.width), func(v string) {
				n, e := strconv.Atoi(v)
				if e != nil {
					w.report(e)
				} else {
					q.width = n
				}
			})
			if q.kind != "lut" {
				r.field(r.w.messages().Label("editor.panel.height", "Height"), w.messages().Label("editor.material.help.outputHeight", "Sets the output height in texels. For a flipbook this is the height of one frame before packing."), strconv.Itoa(q.height), func(v string) {
					n, e := strconv.Atoi(v)
					if e != nil {
						w.report(e)
					} else {
						q.height = n
					}
				})
			}
			if q.kind != "resize" {
				r.chooseFixed(r.w.messages().Label("editor.material.controls.filter", "Filter"), w.messages().Label("editor.material.help.filter", "Choose how the generated texture is sampled. Linear blends nearby texels and Nearest uses the closest texel."), []string{"linear", "nearest"}, q.filter, func(v string) { q.filter = v })
			}
		}
		r.button(r.w.messages().Label("editor.panel.generateAndCompare", "Generate and compare"), w.messages().Label("editor.material.help.compare", "Build a candidate using the chosen operation and compare it with the editable source before saving."), func() {
			recipe := ms.BakeRecipe{Kind: q.kind, Node: q.node, Width: q.width, Height: q.height, Filter: q.filter, Format: q.storage}
			switch q.kind {
			case "lut":
				recipe.Axis = q.axis
				fallthrough
			case "uv":
				if q.kind == "uv" && q.tiled {
					if q.tiles[0] < 1 || q.tiles[1] < 1 {
						w.status(w.messages().Label("editor.material.help.positiveTiles", "Enter positive tile counts."))
						return
					}
					recipe.Origin, recipe.Tiles = q.origin, q.tiles
				}
				if q.geometry && q.kind == "uv" {
					if w.preview.shape == nil {
						w.status(w.messages().Label("editor.material.help.mesh", "Choose a mesh in Preview first."))
						return
					}
					recipe.Mesh = w.preview.replayMesh()
					recipe.Padding = new(q.padding)
					if q.clip != "" {
						recipe.Clip, recipe.RootMotion, recipe.LoopClip = q.clip, q.rootMotion, q.loopClip
					}
				}
				if q.clock != "Static" {
					start := q.start
					recipe.Time = &start
					if q.clock == "Flipbook" {
						if q.frames < 2 {
							w.status(w.messages().Label("editor.material.help.minFrames", "A flipbook needs at least two frames."))
							return
						}
						recipe.FPS, recipe.Frames, recipe.Columns = q.fps, q.frames, q.columns
					}
				}
				recipe.Frozen = map[string][]matrix.Float{}
				for _, id := range strings.Fields(q.frozen) {
					p := ms.Parameter(&w.state.Doc, id)
					if p == nil {
						w.status(w.messages().Label("editor.panel.noParameter", "No parameter ") + id)
						return
					}
					recipe.Frozen[id] = slices.Clone(p.Default)
				}
			case "pack":
				recipe.Channels = strings.Fields(q.channels)
			case "optional":
				recipe = ms.BakeRecipe{Kind: "optional", Layers: []string{q.layer}}
			}
			if err := recipe.Normalize(); err != nil {
				w.report(err)
				return
			}
			w.makeAlternative(w.state, recipe)
		})
	}
	if comparing {
		r.heading(r.w.messages().Label("editor.panel.candidate", "Candidate"))
		if q.candidate.IsAlternative() {
			bakeSummary(r, *q.candidate.Quality.Recipe, true)
		}
		w.evaluatePanel(r, *q.candidate)
		if q.cost != nil {
			r.readout(w.messages().FormatLabel("editor.material.more.instructions", "{operations} IR ops  /  {samples} samples", localization.Args{"operations": q.cost.Instructions, "samples": q.cost.Samples}), w.messages().Label("editor.material.help.candidateCost", "Compiled shader operations and texture reads in the candidate material."))
			r.readout(w.messages().FormatLabel("editor.material.more.memory", "{size} MiB  /  {bytes} B per object", localization.Args{"size": fmt.Sprintf("%.2f", float64(q.cost.Bytes)/(1<<20)), "bytes": q.cost.Instance}), w.messages().Label("editor.material.help.candidateBytes", "The candidate's estimated texture memory and material data size per rendered object."))
		}
		r.field(r.w.messages().Label("editor.panel.savePath", "Save path"), w.messages().Label("editor.material.help.publishPath", "Sets the project path where Publish as new asset will write the candidate material."), q.file, func(v string) { q.file = v })
		r.button(r.w.messages().Label("editor.panel.publishAsNewAsset", "Publish as new asset"), w.messages().Label("editor.material.help.publish", "Save the candidate as a separate material including its bake recipe and editable source."), w.publishAlternative)
		r.button(r.w.messages().Label("editor.panel.dismissComparison", "Dismiss comparison"), w.messages().Label("editor.material.help.discard", "Discard the preview candidate and return to the working material. Published assets remain on disk."), func() { q.candidate = nil; w.clearAudition(); w.requestPreview(); w.refresh() })
	}
	r.heading(r.w.messages().Label("editor.panel.releaseProfile", "Release profile"))
	if w.state.Quality != nil {
		if a, ok := w.state.Quality.Approved[q.profile]; ok {
			r.readout(r.w.messages().Label("editor.panel.approved", "Approved ")+a.Asset, w.messages().Label("editor.material.help.replacement", "The asset selected to replace the master for this release profile."))
			r.button(r.w.messages().Label("editor.panel.removeApproval", "Remove approval"), w.messages().Label("editor.material.help.clearRelease", "Clear the release material assigned to this profile without deleting that asset."), func() { w.edit(func(s *ms.State) error { delete(s.Quality.Approved, q.profile); return nil }) })
		}
	}
	r.button(r.w.messages().Label("editor.panel.approvePublishedMaterial", "Approve published material"), w.messages().Label("editor.material.help.approve", "Choose a separate published material to use for this release profile. Save the master to keep the approval."), func() {
		w.pick("Material", func(key string) {
			if key == w.assetID {
				w.status(w.messages().Label("editor.panel.chooseASeparateMaterial", "Choose a separate material"))
				return
			}
			doc := authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
			w.edit(func(s *ms.State) error { return doc.ApproveStudio(s, q.profile, key, w.exploration.gallery.protect) })
		})
	})
	r.hint(w.messages().Label("editor.material.help.saveProfile", "Save the master, then set Material quality in project settings."))
}
func (w *Workspace) makeAlternative(source ms.State, recipe ms.BakeRecipe) {
	q := &w.quality
	if q.job != nil {
		return
	}
	if w.previewStatus() != "Live" {
		w.status(w.messages().Label("editor.material.help.waitPreview", "Wait for a live preview."))
		return
	}
	// Keep the original pinned for successive resolution comparisons.
	if !w.exploration.gallery.comparing {
		w.clearAudition()
	}
	locks := slices.Clone(w.exploration.gallery.protect)
	doc := &authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
	rev, profile, host := ms.Revision(w.state), q.profile, w.Host
	source = source.Clone()
	ctx := q.startJob()
	w.refresh()
	go func() {
		var candidate ms.State
		var err error
		if recipe.Kind == "" {
			candidate, err = doc.OptimizeStudio(ctx, source, profile, locks)
		} else {
			candidate, err = doc.BakeStudio(ctx, source, recipe, locks)
		}
		var cost authoring.MaterialCost
		if err == nil && ctx.Err() == nil {
			var program m.Program
			program, err = m.Compile(candidate.Doc)
			if err == nil {
				cost, err = doc.MaterialProfile(candidate, program, profile, nil)
			}
		}
		host.RunOnMainThread(func() {
			if q.job != ctx {
				return
			}
			q.cancelJob()
			w.refresh()
			if !w.active || w.inspector != "explore" || w.exploration.tool != "Quality" || rev != ms.Revision(w.state) {
				return
			}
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
			if candidate.IsAlternative() {
				rec := candidate.Quality.Recipe
				if rec.Frames > 1 {
					w.exploration.clock, w.exploration.frozen = 0, true
				} else if rec.Time != nil {
					w.exploration.clock, w.exploration.frozen = *rec.Time, true
				}
			}
			w.exploration.audition = &candidate
			w.exploration.gallery.comparing = true
			w.requestPreview()
			w.status(w.messages().Label("editor.material.help.comparison", "Original on left, alternative on right. The master is unchanged."))
		})
	}()
}
func (w *Workspace) publishAlternative() {
	q := &w.quality
	if q.job != nil || q.candidate == nil || q.master != ms.Revision(w.state) {
		return
	}
	doc := &authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
	if err := doc.CheckStudioPath(q.file); err != nil {
		w.report(err)
		return
	}
	file, host, source, rev, candidate := q.file, w.Host, w.assetID, ms.Revision(w.baseline), *q.candidate
	ctx := q.startJob()
	w.refresh()
	go func() {
		p, err := doc.PrepareStudioPublication(ctx, candidate, file)
		host.RunOnMainThread(func() {
			if q.job != ctx {
				return
			}
			defer q.cancelJob()
			if !w.active || w.inspector != "explore" || w.exploration.tool != "Quality" || w.assetID != source || q.master != ms.Revision(w.state) || doc.Files != w.ed.ProjectFileSystem() {
				return
			}
			w.refresh()
			if err == nil {
				err = doc.PublishStudio(ctx, p, source, rev)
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
			w.status(w.messages().Label("editor.panel.published", "Published ") + file + ". " + w.messages().Label("editor.material.more.approve", "Approve it on the master to include it in a profile."))
		})
	}()
}
