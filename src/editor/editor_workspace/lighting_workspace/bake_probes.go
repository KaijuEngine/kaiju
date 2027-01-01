// Copyright (c) 2015-present Brent Farris. MIT License.

package lighting_workspace

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/gibake"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

var probeBackends = []string{"auto", "cpu", "compute", "hardware"}
var probeDebug = []string{"off", "gi", "coverage"}
var probeSampling = []string{"auto", "pixel", "vertex"}
var probeQualities = []string{"draft", "medium", "high", "production", "custom"}
var probeNumbers = []numberField{
	{"bakeSpacing", "Spacing (m)", "Base distance between samples. Smaller spacing can improve detail and increase memory use."},
	{"bakeMemory", "Memory (MiB)", "Set to 0 for platform defaults, or 1 to 512 MiB. The baker reduces density to fit both the CPU field and the shared GPU buffer."},
	{"bakeSamples", "Samples", "Paths per probe for production. Use 0 for the default. Preview traces fewer paths."},
	{"bakeBounces", "Bounces", "Diffuse path depth. More bounces increase bake time. Zero selects the default."},
	{"bakeWorkers", "CPU workers", "Worker count. Set to 0 to let the baker choose."},
	{"bakeSeed", "Seed", "Repeatable sampling sequence. Use the same number for backend comparisons."},
	{"bakeStrength", "Strength", "Adjust the contribution of baked illumination at runtime. Zero selects the default."},
}

type probeUI struct {
	section         string
	issues          []gibake.CoverageIssue
	issue           int
	inspected       bool
	warnings        []string
	spacing         matrix.Float
	memory          int
	job             *authoring.GIJob
	observed        string
	regions         int
	preview         *lighting.GIBake
	stage, platform string
	revision        uint64
	pending         float64
	classes         []gibake.Classification
	offset          int
}

func (w *Workspace) probeDocument() *authoring.Document {
	m := w.ed.StageView().Manager()
	return &authoring.Document{Stage: m.Snapshot(), Name: m.StageName(), Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem(), Bindings: w.ed.Project().EntityData(), ProjectPPU: w.ed.Project().Settings.PixelsPerUnit}
}

func (w *Workspace) probeMessage(s string) { w.el("bakeMessage").InnerLabel().SetText(s) }

func (w *Workspace) editProbes(id string) {
	w.invalid = true
	p := w.config.Resolve(w.scope())
	g := &p.BakedGI
	switch id {
	case "bakeQuality":
		name := w.el(id).UI.ToSelect().Value()
		if name == "custom" {
			w.invalid = false
			w.probeSection("quality")
			w.refreshQuality(*g)
			w.probeMessage(w.Host.Messages.Label("editor.lightstatus.editSamplesOrBouncesForCustomQuality", "Edit samples or bounces for custom quality."))
			return
		}
		if err := g.SetQuality(name); err != nil {
			w.status(profileDiagnostic(w.Host.Messages, err.Error()))
			return
		}
	case "bakeEnabled":
		g.Enabled = w.el(id).UI.ToCheckbox().IsChecked()
	case "bakeAuto":
		g.AutoPreview = w.el(id).UI.ToCheckbox().IsChecked()
	case "bakeBackend":
		g.Backend = w.el(id).UI.ToSelect().Value()
	case "bakeDebug":
		g.Debug = w.el(id).UI.ToSelect().Value()
	case "bakeSampling":
		g.Sampling = w.el(id).UI.ToSelect().Value()
	case "bakeSeed":
		n, err := strconv.ParseUint(w.el(id).UI.ToInput().Text(), 10, 32)
		if err != nil {
			w.status(w.Host.Messages.Label("editor.lightstatus.enterASeedFrom0To4294967295", "Enter a seed from 0 to 4294967295."))
			return
		}
		g.Seed = uint32(n)
	default:
		fields := []any{&g.Spacing, &g.MemoryMiB, &g.Samples, &g.Bounces, &g.Workers, &g.Seed, &g.Strength}
		for i, f := range probeNumbers {
			if id == f.ID {
				if err := w.readField(field{ID: id, Label: f.Label, value: fields[i]}); err != nil {
					w.status(profileDiagnostic(w.Host.Messages, err.Error()))
					return
				}
				break
			}
		}
	}
	if err := p.Validate(); err != nil {
		w.status(profileDiagnostic(w.Host.Messages, err.Error()))
		return
	}
	previous := w.probes.preview
	w.change(p, false)
	if id == "bakeDebug" || id == "bakeStrength" || id == "bakeSampling" {
		if previous != nil {
			w.probes.preview = previous
			w.previewGI()
			w.probeSummary(previous)
		}
	} else {
		w.probes.pending = .6
	}
}

func (w *Workspace) refreshProbes(s lighting.BakedGI) {
	_, platform := w.scope()
	state := &w.probes
	stage := w.ed.StageView().Manager().StageId()
	if state.stage != stage || state.platform != platform {
		w.resetLayout()
		state.stage, state.platform = stage, platform
		state.pending = .6
		w.probeMessage(w.Host.Messages.Label("editor.lightstatus.inspectCoverageBeforeBaking", "Inspect coverage before baking."))
	}
	state.preview = nil
	w.el("bakeEnabled").UI.ToCheckbox().SetCheckedWithoutEvent(s.Enabled)
	w.el("bakeAuto").UI.ToCheckbox().SetCheckedWithoutEvent(s.AutoPreview)
	g := s.Defaults(platform)
	if state.inspected && (state.spacing != g.Spacing || state.memory != g.MemoryMiB) {
		w.resetLayout()
	}
	state.spacing, state.memory = g.Spacing, g.MemoryMiB
	w.refreshQuality(g)
	w.el("bakeBackend").UI.ToSelect().PickOptionWithoutEvent(max(0, slices.Index(probeBackends, g.Backend)))
	w.el("bakeDebug").UI.ToSelect().PickOptionWithoutEvent(max(0, slices.Index(probeDebug, g.Debug)))
	w.el("bakeSampling").UI.ToSelect().PickOptionWithoutEvent(max(0, slices.Index(probeSampling, g.Sampling)))
	w.refreshNumber("bakeSpacing", matrix.Float(g.Spacing))
	w.refreshNumber("bakeStrength", matrix.Float(g.Strength))
	for id, value := range map[string]int{"bakeMemory": s.MemoryMiB, "bakeSamples": g.Samples, "bakeWorkers": g.Workers, "bakeBounces": g.Bounces} {
		w.el(id).UI.ToInput().SetTextWithoutEvent(strconv.Itoa(value))
	}
	w.el("bakeSeed").UI.ToInput().SetTextWithoutEvent(strconv.FormatUint(uint64(g.Seed), 10))
	w.probeSummary(w.config.GIFor(stage, platform))
}

func (w *Workspace) probeSummary(g *lighting.GIBake) {
	text := w.Host.Messages.Label("editor.lighting.noBake", "No production bake")
	if g != nil {
		label := w.Host.Messages.Label("editor.choices.production", "Production")
		if g.Preview {
			label = w.Host.Messages.Label("editor.lighting.preview", "Preview")
		}
		device := probeLabel(w.Host.Messages, g.Backend)
		if strings.EqualFold(g.Backend, g.Adapter) {
			device = g.Adapter
		} else if g.Adapter != "" {
			device += " · " + g.Adapter
		}
		text = w.Host.Messages.FormatLabel("editor.lightDetail.summary", "{label} · {device}\n{count} probes · {regions} regions\n{ram} MiB CPU + GPU · {disk} MiB archive", localization.Args{
			"label":   label,
			"device":  device,
			"count":   g.Probes,
			"regions": g.Regions,
			"ram":     fmt.Sprintf("%.2f", float64(lighting.ProbeResidentBytes(g.Regions, g.Probes))/(1<<20)),
			"disk":    fmt.Sprintf("%.2f", float64(g.Bytes)/(1<<20)),
		})
		if g.Fallback != "" {
			text += "\n" + probeLabel(w.Host.Messages, g.Fallback)
		}
	}
	w.probes.warnings = nil
	if g != nil {
		w.probes.warnings = g.Warnings
	}
	w.refreshIssues()
	w.el("bakeSummary").InnerLabel().SetText(text)
}

const contributorsPerPage = 2

func (w *Workspace) showClassifications() {
	s := &w.probes
	var buf strings.Builder
	end := min(len(s.classes), s.offset+contributorsPerPage)
	w.el("bakeContributorNav").UI.SetVisibility(len(s.classes) > contributorsPerPage)
	if len(s.classes) == 0 {
		buf.WriteString(w.Host.Messages.Label("editor.lightDetail.noGeometry", "No geometry"))
	}
	for i := s.offset; i < end; i++ {
		row := s.classes[i]
		fmt.Fprintf(&buf, "%d. %s · %s\n%s\n", i+1, row.Name, probeLabel(w.Host.Messages, row.Mode), probeLabel(w.Host.Messages, row.Reason))
	}
	w.el("bakeEntities").InnerLabel().SetText(buf.String())
}

func (w *Workspace) probeAction(action string) {
	s := &w.probes
	jobs := &w.ed.StageView().GIJobs
	if action == "cancel" {
		s.pending = 0
		if j := jobs.Current(); j != nil && !j.Finished() {
			j.Cancel()
			w.probeMessage(w.Host.Messages.Label("editor.lightstatus.stoppingGiJob", "Stopping GI job…"))
		}
		return
	}
	if w.invalid {
		w.status(w.Host.Messages.Label("editor.lightstatus.correctInvalidValuesBeforeBaking", "Correct invalid values before baking."))
		return
	}
	switch action {
	case "focus", "prevIssue", "nextIssue", "markers", "inspect":
		w.reviewAction(action)
		return
	case "previous", "next":
		if action == "previous" {
			s.offset = max(0, s.offset-contributorsPerPage)
		} else if s.offset+contributorsPerPage < len(s.classes) {
			s.offset += contributorsPerPage
		}
		w.showClassifications()
		return
	}
	ctx := context.Background()
	d := w.probeDocument()
	stage := d.Stage.Id
	_, platform := w.scope()
	if stage == "" {
		w.probeMessage(w.Host.Messages.Label("editor.lightstatus.saveTheStageBeforeBaking", "Save the Stage before baking."))
		return
	}
	switch action {
	case "clear":
		if j := jobs.Current(); j != nil && !j.Finished() {
			w.probeMessage(w.Host.Messages.Label("editor.lightstatus.cancelTheCurrentJobBeforeClearing", "Cancel the current job before clearing."))
			return
		}
		s.job, s.preview = nil, nil
		p := w.config.Resolve(stage, platform)
		p.BakedGI.Enabled = false
		w.selectScope(stage, platform)
		w.commit(w.config.WithGI(stage, platform, nil).With(stage, platform, p, false))
		s.pending = 0
		w.probeMessage(w.Host.Messages.Label("editor.lightstatus.bakeClearedAtThisScopeSaveTo", "Bake cleared at this scope. Save to apply."))
	case "check":
		if err := d.CheckGI(ctx, w.config, platform); err != nil {
			w.probeMessage(profileDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		if _, err := w.config.GIFor(stage, platform).ReadField(d.Files); err != nil {
			w.probeMessage(profileDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		w.probeMessage(w.Host.Messages.Label("editor.lightstatus.productionBakeMatchesTheStage", "Production bake matches the Stage."))
	case "preview", "production":
		j, err := jobs.Start(d, w.config, platform, action == "preview")
		if err != nil {
			w.probeMessage(profileDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		s.job, s.pending = j, 0
		s.observed = j.ID
		w.probeMessage(w.Host.Messages.Label("editor.lightstatus.preparingStage", "Preparing Stage…"))
	}
}

func (w *Workspace) updateProbes(dt float64) {
	s := &w.probes
	active := w.el("probesTab").HasClass("active")
	if !active && s.job == nil {
		return
	}
	if rev := w.ed.History().Revision(); s.revision != rev {
		if s.inspected {
			w.resetLayout()
		}
		s.revision, s.pending = rev, .6
		if s.preview != nil {
			s.preview = nil
			w.previewGI()
			w.probeSummary(w.config.GIFor(s.stage, s.platform))
		}
	}
	if j := s.job; j != nil && j.Finished() {
		s.job = nil
		w.el("bakeMeter").UI.ToProgressBar().SetValue(0)
		cfg, err := j.Apply(context.Background(), w.probeDocument(), w.config)
		if err != nil {
			w.probeMessage(profileDiagnostic(w.Host.Messages, err.Error()))
			w.status(profileDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		if j.Preview {
			if j.Platform != s.platform {
				return
			}
			s.preview = cfg.GIFor(j.Stage, j.Platform)
			w.previewGI()
			w.probeSummary(s.preview)
			w.probeMessage(w.Host.Messages.Label("editor.lightstatus.temporaryPreviewBakeProductionToSave", "Temporary preview. Bake production to save."))
		} else {
			w.selectScope(j.Stage, j.Platform)
			w.commit(cfg)
			w.probeMessage(w.Host.Messages.Label("editor.lightstatus.productionReadySaveToPublish", "Production ready. Save to publish."))
		}
		return
	}
	if !active {
		return
	}
	stats := w.ed.StageView().ProbeStats()
	if w.delay <= 0 {
		w.refreshMarkers()
	}
	if w.delay <= 0 || stats.Regions != s.regions {
		s.regions = stats.Regions
		message := w.Host.Messages.Label("editor.lighting.noProbes", "No probes bound in this view")
		if stats.Regions > 0 {
			sampling := w.Host.Messages.Label("editor.choices.pixel", "Per pixel")
			if stats.VertexSampling {
				sampling = w.Host.Messages.Label("editor.choices.vertex", "Per vertex")
			}
			message = w.Host.Messages.FormatLabel("editor.lightDetail.sampling", "{mode} · {memory} MiB GPU · {upload} KiB uploaded\nLights · {live} live · {baked} baked", localization.Args{
				"mode":   sampling,
				"memory": fmt.Sprintf("%.2f", float64(stats.BufferBytes)/(1<<20)),
				"upload": stats.UploadedBytes / 1024,
				"live":   stats.LiveLights,
				"baked":  stats.BakedLights,
			})
		}
		w.el("bakeLive").InnerLabel().SetText(message)
	}
	j := w.ed.StageView().GIJobs.Current()
	if j != nil && !j.Finished() {
		if w.delay <= 0 {
			_, done, total, _ := j.Status()
			w.el("bakeMeter").UI.ToProgressBar().SetValue(float32(done) / float32(max(1, total)))
			w.probeMessage(w.Host.Messages.FormatLabel("editor.lightDetail.progress", "Baking · {done} / {total}", localization.Args{"done": done, "total": total}))
		}
		return
	}
	if j != nil && j.ID != s.observed {
		s.observed, s.pending = j.ID, 0
		w.el("bakeMeter").UI.ToProgressBar().SetValue(0)
		state, _, _, err := j.Status()
		message := w.Host.Messages.FormatLabel("editor.lightDetail.job", "Automation bake {state}", localization.Args{"state": probeLabel(w.Host.Messages, state)})
		if err != nil {
			message += " · " + err.Error()
		}
		w.probeMessage(message)
	}
	if s.pending > 0 && !w.invalid {
		s.pending -= dt
		if s.pending <= 0 && w.config.Resolve(w.scope()).BakedGI.AutoPreview {
			w.probeAction("preview")
		}
	}
}
