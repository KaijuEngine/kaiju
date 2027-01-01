package ui_workspace

import (
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/localization"
)

func TestStudioScenarioRecording(t *testing.T) {
	v := automation.StudioView{Width: 800, Height: 600, DPR: 1.5, Seconds: 3}
	p := playback{view: v}
	frames := []automation.StudioInput{
		{X: 14, Y: 15, Delta: .016, Down: true},
		{X: 14, Y: 15, Delta: .016, Up: true},
		{X: 14, Y: 15, Pause: true},
		{X: -1, Y: -1, Navigate: "Tab"},
		{X: -1, Y: -1, Pause: true},
	}
	for _, frame := range frames {
		p.record(frame)
	}
	pin := automation.StudioScenario{Name: "Paused", View: p.view, Inputs: slices.Clone(p.recording)}
	if err := pin.Validate(); err != nil {
		t.Fatal(err)
	}
	for range automation.StudioRecordingLimit + 10 {
		p.record(automation.StudioInput{})
	}
	if len(p.recording) != automation.StudioRecordingLimit+1 {
		t.Fatal("recording must stop growing after overflow")
	}
	if pin.View != v || !reflect.DeepEqual(pin.Inputs, frames) {
		t.Fatal("recording changed after resume", pin)
	}
	pin.Inputs = p.recording
	if err := pin.Validate(); err == nil {
		t.Fatal("overflow must not silently trim frames")
	}
}

func TestScenarioReportDistinguishesUnverified(t *testing.T) {
	var b strings.Builder
	r := scenarioResult{item: automation.StudioScenario{Name: "Empty"}, report: automation.StudioReport{
		Passed: true, Focus: "root/button", Actions: []string{"buy  /  root/button"},
		Compared: true, RMS: .002, Warnings: []automation.StudioFinding{{Message: "small target"}},
	}}
	if got := scenarioSummary(nil, &b, &r); got != "Passed    Empty" {
		t.Fatal(got)
	}
	r.report.Passed = false
	r.report.Failures = []automation.StudioFinding{{Path: "root/price", Message: "overlap"}}
	if got := scenarioSummary(nil, &b, &r); got != "Failed    Empty" {
		t.Fatal(got)
	}
	r.err = errors.New("stale revision")
	if got := scenarioSummary(nil, &b, &r); !strings.HasPrefix(got, "Unverified") {
		t.Fatal(got)
	}
	for _, s := range []string{"root/price", "overlap", "root/button", "Simulated", "buy", "small target", "RMS 0.002", "stale revision"} {
		if !strings.Contains(b.String(), s) {
			t.Errorf("missing %s in %s", s, b.String())
		}
	}
}
func TestProposalNumbers(t *testing.T) {
	if nums, err := proposalIndices(" ", 3); err != nil || len(nums) != 0 {
		t.Fatal(nums, err)
	}
	if nums, err := proposalIndices(" 3, 1 ", 3); err != nil || !slices.Equal(nums, []int{3, 1}) {
		t.Fatal(nums, err)
	}
	for _, s := range []string{"0", "1,", "1, 1", "1 2", "4", "no"} {
		if _, err := proposalIndices(s, 3); err == nil {
			t.Errorf("invalid proposal subset %q accepted", s)
		}
	}
}

func TestScenarioSecondOccurrence(t *testing.T) {
	w := UIWorkspace{selected: []string{"price"}}
	w.canvas.boxes = []canvasBox{{key: "price", path: "root/card[a]/price"}, {key: "price", path: "root/card[b]/price"}, {key: "title", path: "root/title"}}
	w.canvas.occurrence = "root/card[b]/price"
	w.scenarioTarget()
	w.selected = append(w.selected, "title")
	w.canvas.occurrence = "root/title"
	w.scenarioTarget()
	if got, err := w.separationPath(); err != nil || got != "root/card[b]/price" {
		t.Fatal(got, err)
	}
	w.sc.firstPath = "root/card[stale]/price"
	if _, err := w.separationPath(); err == nil {
		t.Fatal("silently targeted wrong repeated occurrence")
	}
}

func TestScenarioWidthCases(t *testing.T) {
	s := automation.StudioScenario{Name: "Card", View: automation.StudioView{Width: 1280, Height: 720, DPR: 1.5}, Data: automation.Args{"location": "North"}, Requirements: []automation.StudioRequirement{{Kind: "focus", Path: "root/button"}}}
	cases, err := scenarioWidths(s, " 760, 762 ")
	if err != nil || len(cases) != 2 || cases[0].View.Width != 760 || cases[1].View.Width != 762 {
		t.Fatal(cases, err)
	}
	for _, item := range cases {
		item.View.Width = 1280
		if !reflect.DeepEqual(item, s) {
			t.Fatal("sweep changed fixture", item)
		}
	}
	for _, text := range []string{"", "64,", "761", "1", strings.Repeat("640,", 32) + "800"} {
		if _, err := scenarioWidths(s, text); err == nil {
			t.Errorf("accepted invalid sweep %q", text)
		}
	}
}
func TestScenarioLine(t *testing.T) {
	r := scenarioResult{report: automation.StudioReport{Passed: true}}
	if got := scenarioLine(nil, "760px", &r); !strings.HasPrefix(got, "Passed    760px") {
		t.Fatal(got)
	}
	r.report.Passed = false
	r.report.Failures = []automation.StudioFinding{{Path: "root/caption", Message: "clipped"}}
	if got := scenarioLine(nil, "761px", &r); !strings.HasPrefix(got, "Failed    761px") || !strings.Contains(got, "root/caption") {
		t.Fatal(got)
	}
	r.err = errors.New("asset changed")
	if got := scenarioLine(nil, "761px", &r); !strings.HasPrefix(got, "Unverified") {
		t.Fatal(got)
	}
}

func TestStudioLocalizedReportsAndDiagnostics(t *testing.T) {
	m, err := localization.Load(os.DirFS("../../editor_embedded_content/editor_content/editor/locales"), "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	_, parseErr := kui.ParseEnumValues("small,medium,small")
	if parseErr == nil {
		t.Fatal("expected duplicate enum error")
	}
	for _, lang := range m.Languages() {

		if err := m.SetLocale(lang.Tag); err != nil {
			t.Fatal(err)
		}
		translated := studioDiagnostic(m, parseErr.Error())
		if !strings.Contains(translated, "small") || (lang.Tag != "en" && translated == parseErr.Error()) {
			t.Fatal(lang.Tag, translated)
		}
		var log strings.Builder
		r := scenarioResult{item: automation.StudioScenario{Name: "Draft {example}"}, report: automation.StudioReport{
			Compared: true, RMS: .0035, Failures: []automation.StudioFinding{{Kind: "visible", Path: "root/item", Message: "missing rendered path"}},
		}}
		scenarioSummary(m, &log, &r)
		if !strings.Contains(log.String(), "Draft {example}") || !strings.Contains(log.String(), "root/item") || !strings.Contains(log.String(), "0.003500") || strings.Contains(log.String(), "editor.studio.") {
			t.Fatal(lang.Tag, log.String())
		}
		const msg = "edit 2 (attr): CSS at byte 13: unterminated string"
		got := studioDiagnostic(m, msg)
		if !strings.Contains(got, "13") || !strings.Contains(got, "attr") || strings.Contains(got, "editor.studio.") || (lang.Tag != "en" && (strings.Contains(got, "unterminated string") || strings.Contains(log.String(), "missing rendered path"))) {
			t.Fatal(lang.Tag, got, log.String())
		}
		if raw := "plugin returned {field}"; studioDiagnostic(m, raw) != raw {
			t.Fatal(lang.Tag, raw)
		}
	}
}
