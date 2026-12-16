// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"slices"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
)

var uiScenarioMethods = []method{
	table("ui.scenarios", session.Read, "kaiju.ui.scenarios{path='Content/UI/Menu.kui'} lists pinned scenarios, baseline hashes and protections. Omit path for current draft. Pass name for a full fixture.", studioScenarios),
	table("ui.scenario", session.Save, "kaiju.ui.scenario{revision=d.revision,suiteRevision=list.suiteRevision,scenario={name='Small',view={width=640,height=360,dpr=1},requirements={{kind='visible',path='root'}}}} adds a new scenario to a saved screen. Existing checks and approved images are artist-owned.", studioScenarios),
	table("ui.check", session.Draft, "kaiju.ui.check{revision=d.revision} replays all pinned cases in Vulkan. Optional name, measure={'root/title'}, requireBaseline=true, suiteRevision or variation. Sweep a single case without baselines using widths={639,640,641} or resolutions={{width=480,height=800,dpr=2},{width=1280,height=720}}. Pass scenario={name='Trial',view={width=640,height=360,dpr=1},requirements={{kind='hud',min=4.5}}} for a private HUD layout and text contrast check. Inspect passed, reports, views and unverified.", studioScenarios),
}

func studioScenarios(b *batch, name string, a Args) (any, error) {
	doc := b.ui.doc
	if name == "ui.check" {
		// Routing and concurrency checks below depend on exact key names.
		// JSON decoding alone would also accept e.g. "SuiteRevision".
		if err := materialOptions(name, a, "name", "scenario", "suiteRevision", "variation", "measure", "requireBaseline", "widths", "resolutions"); err != nil {
			return nil, err
		}
	}
	if name == "ui.scenarios" {
		if err := materialOptions(name, a, "path", "name"); err != nil {
			return nil, err
		}
		if path, ok := a["path"].(string); ok {
			var err error
			doc, err = authoring.OpenStudio(b.doc, path)
			if err != nil {
				return nil, err
			}
		}
	}
	if name == "ui.check" && a["variation"] != nil {
		variation, _ := a["variation"].(string)
		draft, err := b.uiVariationDraft(variation)
		if err != nil {
			return nil, err
		}
		if err = draft.checkProtections(b.doc); err != nil {
			return nil, err
		}
		doc = draft.doc
	}
	if doc == nil {
		return nil, errors.New("open, create or resume a .kui draft first")
	}
	if (name != "ui.scenarios" || a["revision"] != nil) && a["revision"] != doc.Revision() {
		return nil, errors.New("expected current UI revision")
	}
	if err := doc.Clone().Check(b.doc); err != nil {
		return nil, err
	}
	suite, err := LoadStudioSuite(b.doc.Files, doc.ID())
	if err != nil {
		return nil, err
	}
	if (name == "ui.scenario" || a["suiteRevision"] != nil) && a["suiteRevision"] != suite.Revision {
		return nil, errors.New("expected current suiteRevision from ui.scenarios")
	}
	switch name {
	case "ui.scenarios":
		out := Args{"revision": doc.Revision(), "suiteRevision": suite.Revision, "asset": doc.ID(), "protections": suite.Protections}
		if key, ok := a["name"].(string); ok {
			item, found := suite.Find(key)
			if !found {
				return nil, fmt.Errorf("unknown UI scenario %q", key)
			}
			out["scenario"], out["baseline"] = item, suite.Baselines[key]
		} else {
			items := []Args{}
			for _, c := range suite.Scenarios {
				items = append(items, Args{"name": c.Name, "view": c.View, "frames": len(c.Inputs), "steps": len(c.Steps), "requirements": len(c.Requirements), "baseline": suite.Baselines[c.Name]})
			}
			out["scenarios"] = items
		}
		return out, nil
	case "ui.scenario":
		if err := materialOptions(name, a, "scenario", "suiteRevision"); err != nil {
			return nil, err
		}
		if err := b.independent(); err != nil {
			return nil, err
		}
		if doc.ID() == "" || doc.Dirty() {
			return nil, errors.New("open a saved UI revision before pinning")
		}
		var item StudioScenario
		if err := materialDecode(a["scenario"], &item); err != nil {
			return nil, err
		}
		if _, ok := suite.Find(item.Name); ok {
			return nil, errors.New("scenario already exists, use a new name or edit in Studio")
		}
		draft := doc.Clone()
		if _, err := PrepareStudioScenario(b.doc, draft, item); err != nil {
			return nil, err
		}
		if err := suite.Put(item); err != nil {
			return nil, err
		}
		b.write = func(ctx context.Context, d *Document) (Args, error) {
			if !b.live {
				release, err := authoring.AcquireEditorLock(d.Files.Root.Name())
				if err != nil {
					return nil, err
				}
				defer release()
			}
			if err := draft.Check(d); err != nil {
				return nil, err
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			saved, err := SaveStudioSuite(d.Files, draft.ID(), suite)
			if err != nil {
				return nil, err
			}
			if p := &b.uiPreview; p.doc != nil && p.doc.ID() == draft.ID() && p.review.suiteRevision == suite.Revision {
				p.review.suiteRevision = saved.Revision
			}
			return Args{"name": item.Name, "suiteRevision": saved.Revision, "asset": draft.ID()}, nil
		}
		return Args{"name": item.Name, "revision": doc.Revision()}, nil
	default:
		return b.checkScenarios(a, doc, suite)
	}
}

type scenarioCheckOptions struct {
	Revision, SuiteRevision, Variation, Name string
	Scenario                                 *StudioScenario
	Measure                                  []string
	Widths                                   []int
	Resolutions                              []studioResolution
	RequireBaseline                          bool
}

type studioResolution struct {
	Width, Height int
	DPR           *float64
}

// Resolve all cases before starting a worker. Every case inherits the
// original fixture, including its DPR when the resolution omits it.
func (opt scenarioCheckOptions) sweep(item StudioScenario) ([]StudioScenario, error) {
	if len(opt.Resolutions) > 0 && len(opt.Widths) > 0 {
		return nil, errors.New("choose widths or resolutions")
	}
	views := opt.Resolutions
	for _, w := range opt.Widths {
		views = append(views, studioResolution{Width: w, Height: item.View.Height})
	}
	cases := make([]StudioScenario, len(views))
	for i, v := range views {
		c := item
		c.View.Width, c.View.Height = v.Width, v.Height
		if v.DPR != nil {
			c.View.DPR = *v.DPR
		}
		if err := c.Validate(); err != nil {
			return nil, fmt.Errorf("resolution %d (%d x %d): %w", i+1, v.Width, v.Height, err)
		}
		cases[i] = c
	}
	return cases, nil
}

func (b *batch) checkScenarios(a Args, doc *authoring.StudioDocument, suite StudioSuite) (Args, error) {
	var opt scenarioCheckOptions
	if err := materialDecode(a, &opt); err != nil {
		return nil, err
	}
	if len(opt.Measure) > 32 || len(opt.Widths) > 32 || len(opt.Resolutions) > 32 {
		return nil, errors.New("at most 32 measured paths and 32 widths or resolutions")
	}
	if a["resolutions"] != nil && len(opt.Resolutions) == 0 {
		return nil, errors.New("supply at least one resolution")
	}
	cases := suite.Scenarios
	if opt.Scenario != nil {
		if opt.Name != "" || opt.RequireBaseline {
			return nil, errors.New("private scenario cannot select a pinned case or require its baseline")
		}
		cases = []StudioScenario{*opt.Scenario}
	} else if opt.Name != "" {
		item, ok := suite.Find(opt.Name)
		if !ok {
			return nil, fmt.Errorf("unknown UI scenario %q", opt.Name)
		}
		cases = []StudioScenario{item}
	}
	if len(cases) == 0 {
		return nil, errors.New("no pinned scenarios, supply a private scenario or pin one in Studio")
	}
	sweep := len(opt.Widths) > 0 || len(opt.Resolutions) > 0
	if sweep {
		if len(cases) != 1 || opt.RequireBaseline {
			return nil, errors.New("a sweep requires a single case without requireBaseline")
		}
		var err error
		cases, err = opt.sweep(cases[0])
		if err != nil {
			return nil, err
		}
	}
	reports := make([]StudioReport, 0, len(cases))
	passed := true
	unverified := 0
	snapshots := make([]*authoring.StudioDocument, 0, len(cases))
	for _, item := range cases {
		if err := b.ctx.Err(); err != nil {
			return nil, err
		}
		snapshot := doc.Clone()
		// Sweeps and ad hoc scenarios can never inherit an unrelated golden.
		compare := opt.Scenario == nil && !sweep
		report, err := runCheckedScenario(b.ctx, b.doc, snapshot, suite, item, compare, opt.RequireBaseline)
		if err != nil {
			unverified++
			report = StudioReport{Name: item.Name, Failures: []StudioFinding{{Kind: "unverified", Message: err.Error()}}}
		} else {
			snapshots = append(snapshots, snapshot)
			selected := Args{}
			for _, path := range opt.Measure {
				v, ok := report.Metrics[path]
				if !ok {
					report.Passed = false
					report.Failures = append(report.Failures, StudioFinding{Kind: "measure", Path: path, Message: "missing measured path"})
				} else {
					selected[path] = v
				}
			}
			report.Metrics = selected
		}
		report.PNG, report.Diff = nil, nil
		passed = passed && report.Passed
		reports = append(reports, report)
	}
	// Earlier runs can become stale while later workers are rendering.
	for _, snapshot := range snapshots {
		if err := snapshot.Check(b.doc); err != nil {
			return nil, err
		}
	}
	if err := checkSuiteRevision(b.doc, doc.ID(), suite.Revision); err != nil {
		return nil, err
	}
	views := make([]StudioView, len(cases))
	for i, c := range cases {
		views[i] = c.View
	}
	return Args{"revision": doc.Revision(), "suiteRevision": suite.Revision, "reports": reports, "views": views, "passed": passed, "unverified": unverified, "simulated": true}, nil
}

func checkSuiteRevision(d *Document, asset, revision string) error {
	current, err := LoadStudioSuite(d.Files, asset)
	if err != nil {
		return err
	}
	if current.Revision != revision {
		return errors.New("UI suite changed during verification")
	}
	return nil
}

func runCheckedScenario(ctx context.Context, d *Document, doc *authoring.StudioDocument, suite StudioSuite, item StudioScenario, compare, required bool) (StudioReport, error) {
	compiled, err := PrepareStudioScenario(d, doc, item)
	if err != nil {
		return StudioReport{}, err
	}
	var baseline []byte
	if compare {
		baseline, err = suite.Baseline(d.Files, item.Name)
		if err != nil {
			return StudioReport{}, err
		}
		if required && len(baseline) == 0 {
			return StudioReport{}, errors.New("no approved image for scenario")
		}
	}
	report, err := RunStudioScenario(ctx, d.Files.Root.Name(), compiled.HTML, compiled.Actions, item, baseline)
	if err != nil {
		return StudioReport{}, err
	}
	if err = doc.Check(d); err != nil {
		return StudioReport{}, err
	}
	return report, nil
}

// Scenario captures cannot override an approved case's view, clock or data.
func (w *workspace) captureScenario(ctx context.Context, a Args) (mcp.Result, error) {
	var empty mcp.Result
	var req struct {
		Target, Path, Revision, SuiteRevision, Variation, Scenario, Image, Against string
	}
	if err := materialDecode(a, &req); err != nil {
		return empty, err
	}
	if !slices.Contains([]string{"", "actual", "baseline", "diff", "review"}, req.Image) || req.Variation != "" && req.Path != "" {
		return empty, errors.New("choose path or variation, and image actual, baseline, diff or review")
	}
	if req.Image == "review" && req.Variation == "" || req.Against != "" && req.Image != "review" {
		return empty, errors.New("image review requires a named variation and accepts optional against")
	}
	d, err := w.a.Snapshot(ctx)
	if err != nil {
		return empty, err
	}
	draft := w.uiPreview
	if req.Path != "" {
		draft.doc, err = authoring.OpenStudio(d, req.Path)
	} else if req.Variation != "" {
		draft, err = w.uiVariationDraft(req.Variation)
	}
	if err != nil {
		return empty, err
	}
	if draft.doc == nil {
		return empty, errors.New("preview a UI draft or supply a saved path")
	}
	if req.Variation != "" {
		if err = draft.checkProtections(d); err != nil {
			return empty, err
		}
	}
	doc := draft.doc.Clone()
	if req.Revision != "" && req.Revision != doc.Revision() {
		return empty, errors.New("stale UI capture revision")
	}
	suite, err := LoadStudioSuite(d.Files, doc.ID())
	if err != nil {
		return empty, err
	}
	if a["suiteRevision"] != nil && req.SuiteRevision != suite.Revision {
		return empty, errors.New("stale UI suite")
	}
	item, ok := suite.Find(req.Scenario)
	if !ok {
		return empty, fmt.Errorf("unknown UI scenario %q", req.Scenario)
	}
	data := Args{"revision": doc.Revision(), "suiteRevision": suite.Revision, "scenario": item.Name, "image": req.Image, "view": item.View, "baseline": suite.Baselines[item.Name]}
	if req.Image == "review" {
		return w.scenarioReview(ctx, d, suite, item, draft, req.Against, data)
	}
	if req.Image == "baseline" {
		if err := doc.Check(d); err != nil {
			return empty, err
		}
		raw, err := suite.Baseline(d.Files, item.Name)
		if err != nil {
			return empty, err
		}
		if len(raw) == 0 {
			return empty, errors.New("no approved image for scenario")
		}
		if err = checkSuiteRevision(d, doc.ID(), suite.Revision); err != nil {
			return empty, err
		}
		return mcp.Result{Data: data, PNG: raw}, nil
	}
	report, err := runCheckedScenario(ctx, d, doc, suite, item, true, req.Image == "diff")
	if err != nil {
		return empty, err
	}
	if err = checkSuiteRevision(d, doc.ID(), suite.Revision); err != nil {
		return empty, err
	}
	raw := report.PNG
	if req.Image == "diff" {
		raw = report.Diff
	}
	if len(raw) == 0 {
		return empty, errors.New("requested scenario image unavailable")
	}
	report.Metrics = nil
	data["report"] = report
	return mcp.Result{Data: data, PNG: raw}, nil
}

// A visual proposal can be reviewed before any golden has been approved.
// Both documents use the very same fixture, including the action trace.
func (w *workspace) scenarioReview(ctx context.Context, d *Document, suite StudioSuite, item StudioScenario, draft uiDraft, against string, data Args) (mcp.Result, error) {
	var empty mcp.Result
	base := draft.doc.Clone()
	if against != "" {
		other, err := w.uiVariationDraft(against)
		if err != nil {
			return empty, err
		}
		if other.review.revision != draft.review.revision || other.doc.ID() != base.ID() || other.editorBase != draft.editorBase {
			return empty, errors.New("UI proposals have different bases")
		}
		if err = other.checkProtections(d); err != nil {
			return empty, err
		}
		base = other.doc
	} else {
		if err := base.CollapseReview(draft.review.source, draft.review.revision); err != nil {
			return empty, err
		}
		if base.Revision() != draft.review.revision {
			if err := base.Undo(base.Revision()); err != nil {
				return empty, err
			}
		}
	}
	if item.View.DPR*item.View.DPR*float64(item.View.Width*item.View.Height) > 4096*2048 {
		return empty, errors.New("review supports up to 8 megapixels per view, capture each proposal separately")
	}
	before, err := runCheckedScenario(ctx, d, base, suite, item, false, false)
	if err != nil {
		return empty, err
	}
	after, err := runCheckedScenario(ctx, d, draft.doc, suite, item, false, false)
	if err != nil {
		return empty, err
	}
	if err = base.Check(d); err != nil {
		return empty, err
	}
	if err = checkSuiteRevision(d, draft.doc.ID(), suite.Revision); err != nil {
		return empty, err
	}
	diff, rms, changed, err := CompareStudioPNGs(before.PNG, after.PNG)
	if err != nil {
		return empty, err
	}
	width, height := int(float64(item.View.Width)*item.View.DPR), int(float64(item.View.Height)*item.View.DPR)
	sheet := image.NewNRGBA(image.Rect(0, 0, 3*width, height))
	for i, raw := range [][]byte{before.PNG, after.PNG, diff} {
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			return empty, err
		}
		draw.Draw(sheet, image.Rect(i*width, 0, (i+1)*width, height), img, image.Point{}, draw.Src)
	}
	data["againstRevision"], data["rms"], data["changedPixels"] = base.Revision(), rms, changed
	data["beforeFailures"], data["afterFailures"] = before.Failures, after.Failures
	return encodeSheet(ctx, sheet, data)
}
