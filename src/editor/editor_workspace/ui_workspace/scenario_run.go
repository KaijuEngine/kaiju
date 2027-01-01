package ui_workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/localization"
)

// Only one native worker and one full resolution result are retained. Project
// and scene objects stay on the main thread. Edits cancel the pending queue.
type scenarioRun struct {
	queue              []automation.StudioScenario
	all, sweep         bool
	total              int
	snapshots          []*authoring.StudioDocument
	done               chan scenarioResult
	cancel             context.CancelFunc
	passed, unverified int
	log                strings.Builder
}
type scenarioResult struct {
	item   automation.StudioScenario
	report automation.StudioReport
	doc    *authoring.StudioDocument
	nodes  []kui.Node
	diff   bool
	err    error
}

func (w *UIWorkspace) clearReport() {
	if r := w.sc.result; r != nil && r.diff {
		if err := w.presentReplay(r.report.PNG); err != nil {
			w.status(err.Error())
		}
	}
	w.sc.result = nil
	w.label("scDiff", w.Host.Messages.Label("editor.studio.diff", "Diff"))
	view := w.element("scReport").UI.ToTextArea()
	view.SetTextWithoutEvent("")
	view.SetScrollY(0)
}
func (w *UIWorkspace) stopScenarios() {
	if r := w.sc.run; r != nil {
		r.cancel()
		w.sc.run = nil
	}
	w.clearReport()
	w.sc.replay, w.sc.lastAction = nil, ""
}
func scenarioWidths(s automation.StudioScenario, text string) ([]automation.StudioScenario, error) {
	values := strings.Split(text, ",")
	if len(values) > 32 {
		return nil, errors.New("Enter at most 32 widths.")
	}
	cases := make([]automation.StudioScenario, len(values))
	for i, value := range values {
		width, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return nil, errors.New("Enter logical widths separated by commas.")
		}
		item := s
		item.View.Width = width
		if err := item.Validate(); err != nil {
			return nil, fmt.Errorf("Width %d. %w", width, err)
		}
		cases[i] = item
	}
	return cases, nil
}
func (w *UIWorkspace) runScenarios(mode string) error {
	all := mode != "replay"
	if w.draft == nil || w.source.Text() != w.draft.Source() || w.shell.audition || (all && w.ready != nil) {
		return errors.New("Render your design before running scenarios.")
	}
	if len(w.sc.suite.Scenarios) == 0 {
		return errors.New("Pin a scenario first.")
	}
	queue := w.sc.suite.Scenarios
	if mode != "all" {
		s, ok := w.sc.suite.Find(w.sc.name)
		if !ok {
			return errors.New("Select a scenario.")
		}
		queue = []automation.StudioScenario{s}
		if mode == "widths" {
			var err error
			queue, err = scenarioWidths(s, w.input("scWidths"))
			if err != nil {
				return err
			}
		}
	}
	if all {
		w.clearReport()
	} else {
		w.stop()
		// A failed or cancelled replay cannot leave the previous paused
		// image pinnable after discarding its recording.
		w.shell.stale = true
	}
	w.sc.run = &scenarioRun{all: all, sweep: mode == "widths", total: len(queue), queue: queue}
	w.nextScenario()
	return nil
}
func (w *UIWorkspace) nextScenario() {
	run := w.sc.run
	item := run.queue[0]
	w.status(w.Host.Messages.Format("editor.studio.infoCheckingNameTotalRemaining", localization.Args{"name": item.Name, "total": len(run.queue)}))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan scenarioResult, 1)
	run.cancel, run.done = cancel, done
	result := scenarioResult{item: item, doc: w.draft.Clone()}
	project := w.project()
	compiled, err := automation.PrepareStudioScenario(project, result.doc, item)
	if err != nil {
		result.err = err
		done <- result
		return
	}
	var baseline []byte
	if !run.sweep {
		baseline, err = w.sc.suite.Baseline(project.Files, item.Name)
		if err != nil {
			result.err = err
			done <- result
			return
		}
	}
	result.nodes = compiled.Nodes
	root := project.Files.Root.Name()
	go func() {
		result.report, result.err = automation.RunStudioScenario(ctx, root, compiled.HTML, compiled.Actions, item, baseline)
		done <- result
	}()
}

func (w *UIWorkspace) checkResult(r *scenarioResult) error {
	if r.err != nil {
		return r.err
	}
	if w.draft == nil || w.draft.Revision() != r.doc.Revision() || w.draft.ID() != r.doc.ID() || w.source.Text() != r.doc.Source() {
		return errors.New("The screen changed. Replay again.")
	}
	if err := r.doc.Check(w.project()); err != nil {
		return err
	}
	current, err := automation.LoadStudioSuite(w.project().Files, r.doc.ID())
	if err != nil {
		return err
	}
	if current.Revision != w.sc.suite.Revision {
		return errors.New("Scenario settings changed. Reload first.")
	}
	return nil
}
func (w *UIWorkspace) updateScenarios() {
	run := w.sc.run
	if run == nil {
		return
	}
	select {
	case r := <-run.done:
		run.cancel()
		r.err = w.checkResult(&r)
		if run.all && r.err == nil {
			run.snapshots = append(run.snapshots, r.doc)
		}
		if !run.all && r.err == nil {
			r.err = w.displayReplay(&r)
			if r.err == nil {
				w.sc.result = &r
			}
		}
		var status string
		if run.all {
			// Bound the combined log. Individual Replay includes all findings.
			name := r.item.Name
			if run.sweep {
				name = fmt.Sprintf("%dpx", r.item.View.Width)
			}
			fmt.Fprintln(&run.log, scenarioLine(name, &r))
		} else {
			status = scenarioSummary(&run.log, &r)
		}
		if r.err != nil {
			run.unverified++
		} else if r.report.Passed {
			run.passed++
		}
		w.element("scReport").UI.ToTextArea().SetTextWithoutEvent(run.log.String())
		run.queue = run.queue[1:]
		if len(run.queue) != 0 {
			w.nextScenario()
			return
		}
		if run.all {
			status = w.Host.Messages.Format("editor.studio.infoPassedOfTotalPassedUnverifiedUnverified", localization.Args{"passed": run.passed, "total": run.total, "unverified": run.unverified})
			// A fixture earlier in the queue may depend on different textures.
			// Reject the batch if any have changed during later checks.
			for _, snapshot := range run.snapshots {
				if err := snapshot.Check(w.project()); err != nil {
					status = "Unverified    " + err.Error()
					w.element("scReport").UI.ToTextArea().SetTextWithoutEvent(status)
					break
				}
			}
		}
		w.sc.run = nil
		w.status(status)
	default:
	}
}
func scenarioLine(name string, r *scenarioResult) string {
	if r.err != nil {
		return fmt.Sprintf("Unverified    %s    %.180s", name, r.err.Error())
	}
	p := r.report
	if len(p.Failures) > 0 {
		f := p.Failures[0]
		return fmt.Sprintf("Failed    %s    %.100s    %.180s", name, f.Path, f.Message)
	}
	if !p.Passed {
		return "Failed    " + name
	}
	return fmt.Sprintf("Passed    %s    %.2f ms    %d warnings", name, p.Profile.FrameMs, len(p.Warnings))
}
func scenarioSummary(log *strings.Builder, r *scenarioResult) string {
	if log.Len() > 0 {
		log.WriteString("\n")
	}
	if r.err != nil {
		msg := "Unverified    " + r.item.Name + "    " + r.err.Error()
		fmt.Fprintln(log, msg)
		return msg
	}
	p := r.report
	status := "Passed    " + r.item.Name
	if !p.Passed {
		status = "Failed    " + r.item.Name
	}
	fmt.Fprintln(log, status)
	for _, f := range p.Failures {
		fmt.Fprintf(log, "%s  %s  %s\n", f.Kind, f.Path, f.Message)
	}
	if p.Compared {
		fmt.Fprintf(log, "Image    %d pixels changed    RMS %.6f\n", p.ChangedPixels, p.RMS)
	} else {
		fmt.Fprintln(log, "No approved image")
	}
	if p.Focus != "" {
		fmt.Fprintln(log, "Focus    "+p.Focus)
	}
	for _, a := range p.Actions {
		name, path, _ := strings.Cut(a, "  /  ")
		fmt.Fprintln(log, "Simulated    "+name)
		if path != "" && path != p.Focus {
			fmt.Fprintln(log, path)
		}
	}
	f := p.Profile
	fmt.Fprintf(log, "%d frames    %.2f ms/frame\n%.2f ms update    %.2f ms render\n%.0f bytes/frame    %.2f ms peak\n", f.Frames, f.FrameMs, f.UpdateMs, f.RenderMs, f.AllocBytes, f.PeakMs)
	for _, f := range p.Warnings {
		fmt.Fprintf(log, "Warning    %s  %s  %s\n", f.Kind, f.Path, f.Message)
	}
	return status
}
func (w *UIWorkspace) presentReplay(raw []byte) error {
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	rgba := image.NewRGBA(decoded.Bounds())
	draw.Draw(rgba, rgba.Bounds(), decoded, image.Point{}, draw.Src)
	return w.present(rgba.Pix, rgba.Rect.Dx(), rgba.Rect.Dy())
}
func (w *UIWorkspace) displayReplay(r *scenarioResult) error {
	data := r.item.Data
	if data == nil {
		data = automation.Args{}
	}
	sample, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err = w.presentReplay(r.report.PNG); err != nil {
		return err
	}
	v := r.item.View
	w.sample.SetTextWithoutEvent(string(sample))
	w.setInput("width", strconv.Itoa(v.Width))
	w.setInput("height", strconv.Itoa(v.Height))
	w.setInput("dpr", strconv.FormatFloat(v.DPR, 'f', -1, 64))
	w.setInput("seconds", strconv.FormatFloat(r.report.Seconds, 'f', -1, 64))
	w.shell.backdrop = v.Backdrop
	item := r.item
	w.sc.replay = &item
	if n := len(r.report.Actions); n > 0 {
		w.sc.lastAction = r.report.Actions[n-1]
	}
	w.viewport = [2]int{v.Width, v.Height}
	w.canvas.png = r.report.PNG
	w.nodes, w.metrics = r.nodes, r.report.Metrics
	w.shell.stale = false
	w.fitCanvas()
	w.frameCanvas()
	w.scenarioTarget()
	w.refreshLayers()
	w.refreshDesign()
	return nil
}
func (w *UIWorkspace) locateFinding() {
	if r := w.sc.result; r != nil {
		for _, issues := range [][]automation.StudioFinding{r.report.Failures, r.report.Warnings} {
			for _, f := range issues {
				if b := w.canvas.box(f.Path); b.key != "" {
					w.canvas.occurrence = b.path
					w.selectKeys(b.key)
					w.status(f.Message)
					return
				}
			}
		}
	}
	w.status(w.Host.Messages.Label("editor.studio.replayAScenarioWithAVisible", "Replay a scenario with a visible failing element to locate it."))
}
func (w *UIWorkspace) showDiff() error {
	r := w.sc.result
	if r == nil || len(r.report.Diff) == 0 {
		return errors.New("Replay a scenario with an approved image first.")
	}
	raw, label := r.report.PNG, "Diff"
	if !r.diff {
		raw, label = r.report.Diff, "Actual"
	}
	if err := w.presentReplay(raw); err != nil {
		return err
	}
	r.diff = !r.diff
	w.label("scDiff", label)
	return nil
}
func (w *UIWorkspace) approveScenario() error {
	r := w.sc.result
	if r == nil || r.item.Name != w.sc.name {
		return errors.New("Replay a scenario before approving its image.")
	}
	if r.doc.ID() == "" {
		return errors.New("Save the screen and replay before approving a reference.")
	}
	return w.confirmReview(w.Host.Messages.Label("editor.studio.approveReferenceImage", "Approve reference image?"), w.Host.Messages.Format("editor.studio.scenarioWillUseThisReplayS", localization.Args{"scenario": r.item.Name}), w.Host.Messages.Label("editor.studio.approve", "Approve"), func() error {
		if r != w.sc.result {
			return errors.New("Replay the current screen first.")
		}
		if err := w.checkResult(r); err != nil {
			return err
		}
		suite := w.sc.suite
		if err := suite.Approve(w.project().Files, r.item.Name, r.report.PNG); err != nil {
			return err
		}
		return w.persistSuite(suite, r.item.Name)
	})
}
