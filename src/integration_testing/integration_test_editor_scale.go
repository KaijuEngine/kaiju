//go:build debug && editor

package integration_testing

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"
	"weak"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	layer "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/hid"
)

func init() { tests["editor-scale"] = integrationEditorScale }
func integrationEditorScale(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	check := func(ok bool, reason string) {
		if !ok {
			panic("editor-scale: " + reason)
		}
	}
	source := os.Getenv("KAIJU_SCENE2D_PROJECT")
	check(filepath.IsAbs(source) && filepath.Base(source) == "Tiles", "set KAIJU_SCENE2D_PROJECT to a TestScene2D/Tiles project")
	root, err := os.MkdirTemp(".cache", "scale-")
	must(err)
	root, err = filepath.Abs(root)
	must(err)
	for _, folder := range []string{"Content", "database", "src"} {
		must(os.CopyFS(filepath.Join(root, folder), os.DirFS(filepath.Join(source, folder))))
	}
	for _, file := range []string{"go.work", "engine.json"} {
		data, err := os.ReadFile(filepath.Join(source, file))
		must(err)
		must(os.WriteFile(filepath.Join(root, file), data, 0644))
	}
	fmt.Println("editor-scale isolated project", root)
	validate := func() {
		p, err := authoring.Open(root, "")
		must(err)
		report, err := p.ValidateProject(context.Background())
		must(err)
		check(report.Valid, fmt.Sprintf("project validation %+v", report))
		p.Close()
		fmt.Println("validation passed, materials", report.Materials)
	}
	validate()
	p, err := authoring.Open(root, "")
	must(err)
	cc, err := p.Cache.Resolve("Content/Terrain.sprite")
	must(err)
	sprite, err := authoring.OpenSprite(p.Files, p.Cache, cc.Id())
	must(err)
	d := sprite.Document()
	const count = 4096
	for i := len(d.Tiles); i < count; i++ {
		a, b := d.Regions[i%3], d.Tiles[i%3]
		id := fmt.Sprintf("sample%d", i)
		label := fmt.Sprintf("Tile %04d", i)
		a.ID = id
		a.Name = label
		b.ID = id
		b.Region = id
		b.Name = label
		d.Regions = append(d.Regions, a)
		d.Tiles = append(d.Tiles, b)
	}
	must(sprite.Edit(d))
	timed := func(detail string, fn func()) {
		var timer chrono.HighResolutionTimer
		timer.Start()
		fn()
		fmt.Printf("editor-scale %s %v\n", detail, timer.Elapsed())
	}
	timed("save", func() { must(sprite.Save()) })
	timed("load", func() { _, err := authoring.OpenSprite(p.Files, p.Cache, cc.Id()); must(err) })
	p.Close()
	var stage *document.Document
	markup.InspectDocument = func(path string, d *document.Document) {
		if filepath.Base(path) == "stage_workspace.go.html" {
			stage = d
		}
	}
	ed, studio, _, cleanup, err := editor.IntegrationTileEditor(host, root)
	must(err)
	markup.InspectDocument = nil
	w, v := ed.StageWorkspace(), ed.StageView()
	el := w.TilePaintElement
	field := func(id string) *document.Element {
		e, ok := studio.Doc.GetElementById(id)
		check(ok, "missing "+id)
		return e
	}
	click := func(e *document.Element) {
		check(e.UI.IsActive(), "inactive "+e.Attribute("id"))
		e.UI.ExecuteEvent(ui.EventTypeClick)
	}
	list := func(parent *ui.UI) *ui.VirtualList {
		for _, c := range parent.Entity().Children {
			u := ui.FirstOnEntity(c)
			if u != nil && u.IsType(ui.ElementTypeVirtualList) {
				return u.ToVirtualList()
			}
		}
		panic("missing collection")
	}
	row := func(l *ui.VirtualList, name string) *ui.UI {
		slots := l.Content().Base().Entity().Children
		check(len(slots) > 0 && len(slots) < 256, fmt.Sprintf("unexpected realized count %d", len(slots)))
		for _, card := range slots {
			for _, child := range card.Children {
				if u := ui.FirstOnEntity(child); u != nil && u.IsType(ui.ElementTypeLabel) && u.ToLabel().Text() == name {
					fmt.Println("editor-scale found", name, "in", len(slots), "realized of", count)
					return ui.FirstOnEntity(card)
				}
			}
		}
		lo, hi := l.VisibleRange()
		panic(fmt.Sprintf("missing %s, visible [%d,%d] slots %d", name, lo, hi, len(slots)))
	}
	capture := func(name string) *image.RGBA {
		shot, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(shot, ".cache/editor-scale-"+name+".png"))
		return shot
	}
	device := host.Window.GpuInstance.PrimaryDevice()
	stopObserving := device.ObserveGPUTiming()
	measure := func(start int, label string) {
		var peak, total time.Duration
		var samples int
		for i := range 8 {
			host.RunAfterFrames(start+i, func() {
				if gpu := device.GPUTiming(); gpu.Supported && gpu.CPU.Record > 0 {
					samples++
					total += gpu.CPU.Record
					peak = max(peak, gpu.CPU.Record)
				}
				if i == 7 {
					fmt.Println("editor-scale", label, "CPU record", samples, "frames, max", peak, "mean", total/time.Duration(max(1, samples)))
				}
			})
		}
	}
	var flowers *editor_stage_manager.StageEntity
	var grid, regions *ui.VirtualList
	at := host.RunAfterFrames
	at(12, func() {
		btn, _ := stage.GetElementById("dimensionToggle")
		if btn.UI.ToButton().Label().Text() == "3D" {
			click(btn)
		}
		for _, e := range v.Manager().List() {
			if e.Name() == "Flowers" {
				flowers = e
				b := e.DataBindingsByKey(layer.LayerBindingKey())[0]
				must(b.TrySetFieldByName("Stream", true))
				data_binding_renderer.Updated(b, weak.Make(host), e)
				v.Manager().ClearSelection()
				v.Manager().SelectEntity(e)
				break
			}
		}
	})
	measure(17, "Stage")
	at(25, func() { timed("mount", func() { click(el("paintTiles")) }) })
	measure(33, "palette")
	at(41, func() {
		stopObserving()
		check(el("tileGridViewport").UI.IsActive(), el("tileHint").InnerLabel().Text())
		grid = list(el("tileGridViewport").UI)
		row(grid, "Tile 0003")
		capture("palette")
		timed("jump", func() { grid.ScrollToIndex(count-1, ui.VirtualAlignEnd) })
	})
	at(44, func() { capture("tail"); moveToPaintedCenter(host, row(grid, "Tile 4095")) })
	at(45, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
	at(46, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	at(49, func() {
		check(strings.Contains(el("tileStatus").InnerLabel().Text(), "4095"), "recycled palette selection")
		timed("open related", func() { click(el("tileEdit")) })
	})
	at(58, func() {
		check(field("tileName").UI.ToInput().Text() == "Tile 4095", "tile handoff")
		regions = list(field("virtualRegions").UI)
		row(regions, "Tile 4095")
		capture("regions")
		regions.ScrollToIndex(2048, ui.VirtualAlignCenter)
	})
	at(65, func() {
		timed("select region", func() { row(regions, "Tile 2048").ExecuteEvent(ui.EventTypeClick) })
		check(field("name").UI.ToInput().Text() == "Tile 2048", "recycled region selection")
		timed("return", func() {
			r := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorReturnFromAsset})
			check(r.OK, r.Message)
		})
	})
	at(74, func() {
		row(grid, "Tile 4095")
		check(strings.Contains(el("tileStatus").InnerLabel().Text(), "4095"), "lost selection on return")
	})
	for i := range 4 {
		at(77+i*14, func() { timed("reopen", func() { click(el("tileEdit")) }) })
		at(84+i*14, func() {
			row(regions, "Tile 4095")
			timed("resume", func() {
				r := ed.Actions().Run(editor_action.Request{ID: editor.ActionEditorReturnFromAsset})
				check(r.OK, r.Message)
			})
		})
	}
	end := func() {
		validate()
		cleanup()
		fmt.Println("editor-scale passed")
		os.Exit(0)
	}
	var originalID string
	var reimport func(int)
	reimport = func(run int) {
		const source = "Scale.json"
		const dest = "Content/Scale.sprite"
		const frames = 1024
		pos := run % 2
		var data strings.Builder
		data.WriteString(`{"meta":{"image":"Content/Terrain.png"},"frames":[`)
		for i := range frames {
			if i != 0 {
				data.WriteByte(',')
			}
			x := i % 3
			if i == 0 {
				x = pos
			}
			fmt.Fprintf(&data, `{"filename":"frame%d","frame":{"x":%d,"y":0,"w":16,"h":16},"duration":100}`, i, x*16)
		}
		data.WriteString("]}")
		must(os.WriteFile(filepath.Join(root, source), []byte(data.String()), 0644))
		click(field("importArt"))
		field("artworkSource").UI.ToInput().SetText(source)
		field("artworkPath").UI.ToInput().SetText(dest)
		begin := time.Now()
		first := host.Frame()
		timed("queue artwork", func() { click(field("artworkPreview")) })
		regions.ScrollToIndex(15, ui.VirtualAlignCenter)
		var poll func()
		poll = func() {
			msg := field("status").InnerLabel().Text()
			if strings.Contains(msg, "Preparing") && time.Since(begin) < 10*time.Second {
				at(1, poll)
				return
			}
			check(strings.Contains(msg, "Review"), msg)
			fmt.Println("editor-scale artwork", run, time.Since(begin), host.Frame()-first, "frames")
			if run == 0 {
				row(regions, "Tile 0015")
				click(field("artworkNext"))
				check(strings.Contains(field("artworkCount").InnerLabel().Text(), "2 /"), "missing change page")
			} else {
				row(regions, "frame15")
			}
			timed("apply artwork", func() { click(field("artworkApply")) })
			msg = field("status").InnerLabel().Text()
			check(strings.Contains(msg, "Imported"), msg)
			cc, err := ed.Cache().Resolve(dest)
			must(err)
			s, err := authoring.OpenSprite(ed.ProjectFileSystem(), ed.Cache(), cc.Id())
			must(err)
			d := s.Document()
			if run == 0 {
				originalID = d.Regions[0].ID
			}
			check(len(d.Regions) == frames && d.Regions[0].ID == originalID && d.Regions[0].Source[0] == int32(16*pos), "artwork change not retained")
			if run == 2 {
				at(6, end)
			} else {
				at(6, func() { reimport(run + 1) })
			}
		}
		at(4, poll)
	}
	at(134, func() {
		row(grid, "Tile 4095")
		old, _ := data_binding_renderer.TileLayer(flowers)
		before := data_binding_renderer.TileStats(flowers)
		click(el("tileRectangle"))
		first := host.Frame()
		begin := time.Now()
		timed("queue large fill", func() {
			check(w.BeginTileRegion(tilemap.Coord{X: 4096, Y: 4096}, tilemap.Coord{X: 4351, Y: 4351}), "queue large fill")
		})
		grid.ScrollToIndex(2048, ui.VirtualAlignCenter)
		longest := time.Duration(0)
		now := time.Now()
		var poll func()
		poll = func() {
			longest = max(longest, time.Since(now))
			now = time.Now()
			if w.TileRegionPending() && time.Since(begin) < 10*time.Second {
				host.RunNextFrame(poll)
				return
			}
			after := data_binding_renderer.TileStats(flowers)
			fmt.Println("editor-scale filled", time.Since(begin), host.Frame()-first, "frames max", longest, "before", before, "after", after)
			row(grid, "Tile 2048")
			check(after.Chunks == before.Chunks+64 && after.Resident == before.Resident && after.Rebuilt == before.Rebuilt, el("tileStatus").InnerLabel().Text())
			timed("undo", func() { ed.History().Undo() })
			layer, _ := data_binding_renderer.TileLayer(flowers)
			check(layer.Cells == old.Cells && data_binding_renderer.TileStats(flowers).Chunks == before.Chunks, "undo failed")
			at(5, func() {
				check(w.BeginTileRegion(tilemap.Coord{X: -128, Y: -128}, tilemap.Coord{X: 127, Y: 127}), "queue cancellation")
				click(el("paintTiles"))
				check(!w.TileRegionPending(), "pending fill survived tool stop")
				at(5, func() {
					click(el("paintTiles"))
					at(6, func() {
						layer, _ := data_binding_renderer.TileLayer(flowers)
						check(layer.Cells == old.Cells, "cancelled fill wrote stale data")
						click(el("tileEdit"))
						at(7, func() { reimport(0) })
					})
				})
			})
		}
		host.RunNextFrame(poll)
	})
}
