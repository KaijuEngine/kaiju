//go:build editor

// Copyright (c) 2015-present Brent Farris. MIT License.

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/engine"
)

func init() {
	tests["material-probe"] = func(h *engine.Host) { testMaterialDiagnostics(h, false) }
	tests["material-profiler"] = func(h *engine.Host) { testMaterialDiagnostics(h, true) }
}

// Exercise the asynchronous workspace path, including snapshotting a live
// turntable, child process rendering and delivery on the editor thread.
func testMaterialDiagnostics(host *engine.Host, profile bool) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	must(os.WriteFile(filepath.Join(ed.projectDir, "database", "project.json"), []byte("{}"), 0600))
	if err := os.Mkdir(filepath.Join(ed.projectDir, "Content"), 0755); err != nil && !os.IsExist(err) {
		must(err)
	}
	w := new(studio.Workspace)
	must(w.Initialize(ed))
	w.Open()
	deadline := time.Now().Add(140 * time.Second)
	var revision string
	finish := func() {
		snapshot, err := w.DiagnosticSnapshot()
		must(err)
		if snapshot.Revision != revision || len(ed.Cache().ListByType("Material")) != 0 {
			must(fmt.Errorf("diagnostic modified Studio or Content"))
		}
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	}
	started := false
	var tick func()
	tick = func() {
		if time.Now().After(deadline) {
			must(fmt.Errorf("diagnostic timeout"))
		}
		w.Update(1.0 / 60)
		host.RunAfterFrames(1, tick)
		if started {
			return
		}
		f, err := w.DiagnosticSnapshot()
		if err != nil || f.Width < 64 || f.Height < 64 {
			return
		}
		started = true
		revision = f.Revision
		if profile {
			w.RequestProfile(12, func(report ms.GPUProfile, err error) {
				must(err)
				if report.Supported && (report.Frames < 1 || report.P95MS < report.MedianMS || report.MedianMS <= 0) || !report.Supported && report.Reason == "" {
					must(fmt.Errorf("invalid timestamps %+v", report))
				}
				fmt.Printf("material-profiler %+v\n", report)
				w.RequestOverdraw(func(img *image.RGBA, err error) {
					must(err)
					size := img.Bounds().Size()
					if size.X != f.Width || size.Y != f.Height || img.RGBAAt(size.X/2, size.Y/2) == img.RGBAAt(0, 0) {
						must(fmt.Errorf("flat or incorrectly sized coverage"))
					}
					must(writeScreenshotImage(img, "integration_test_material_coverage.png"))
					finish()
				})
			})
			return
		}
		w.RequestProbe(f.Width/2, f.Height/2, "nodes/tint", func(p ms.ProbeResult, err error) {
			must(err)
			if !p.Hit || p.Position.Length() < .1 || p.Normal.Length() < .99 || p.Light.Length() < .99 || len(p.Differences) != 3 || len(p.Origins) == 0 || p.Display == p.HDR {
				must(fmt.Errorf("invalid studio probe %+v", p))
			}
			fmt.Printf("material-probe %+v\n", p)
			w.RequestSurfaceStroke([]image.Point{{X: 0, Y: 0}, {X: f.Width / 2, Y: f.Height / 2}}, func(v []ms.ProbeResult, err error) {
				must(err)
				if len(v) != 2 || v[0].Hit || !v[1].Hit || v[1].UV != p.UV {
					must(fmt.Errorf("surface samples %+v", v))
				}
				finish()
			})
		})
	}
	host.RunAfterFrames(10, tick)
}
