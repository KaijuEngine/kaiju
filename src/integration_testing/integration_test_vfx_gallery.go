//go:build editor

package integration_testing

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-gallery"] = testVFXGallery }

func testVFXGallery(host *engine.Host) {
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
	check := func(ok bool, msg string) {
		if !ok {
			must(fmt.Errorf("gallery: %s", msg))
		}
	}
	w := new(vfx_workspace.Workspace)
	must(w.Initialize(ed))
	w.Open()
	get := func(id string) *document.Element { e, ok := w.Doc.GetElementById(id); check(ok, id); return e }
	click := func(id string) { get(id).UI.ExecuteEvent(ui.EventTypeClick) }
	state := func() map[string]any { s, err := w.AutomationState(true); must(err); return s }
	sample := func(path string) {
		img, err := captureScreenshotImage(host)
		must(err)
		visible := false
		for y := 0; y < img.Bounds().Dy() && !visible; y += 5 {
			for x := 0; x < img.Bounds().Dx(); x += 5 {
				r, g, b, _ := img.At(x, y).RGBA()
				if max(r, g, b) > 0xd000 {
					visible = true
					break
				}
			}
		}
		check(visible, "empty screenshot")
		must(writeScreenshotImage(img, path))
	}
	frame, step := 0, 0
	var draft map[string]any
	var candidate []byte
	var expectedLive string
	// Thumbnail and temporal sampling run on CPU workers independently of
	// the GPU frame rate. Give each step its own wall-clock deadline.
	deadline := time.Now().Add(30 * time.Second)
	var advance func()
	advance = func() {
		frame++
		w.Update(vfx.Tick)
		if time.Now().After(deadline) {
			must(fmt.Errorf("gallery step %d timed out: %s", step, get("galleryMessage").InnerLabel().Text()))
		}
		if frame%12 == 0 {
			before := step
			switch step {
			case 0:
				click("playback")
				get("scrub").UI.ToSlider().SetValue(.45)
				field := get("effectName").UI
				field.ToInput().SetTextWithoutEvent("Artist copy")
				field.ExecuteEvent(ui.EventTypeSubmit)
				draft = state()
				check(draft["dirty"] == true, "missing draft")
				click("openGallery")
				step++
			case 1:
				cards := get("galleryCards").Children
				check(len(cards) == len(vfx.Library())+1, "preset count")
				if get("galleryRange").InnerLabel().Text() == "" || cards[len(cards)-1].Children[0].UIPanel.Color() != matrix.ColorWhite() {
					break
				}
				check(get("galleryFit").InnerLabel().Text() == "Reset view", "auto frame")
				sample("integration_test_vfx_gallery.png")
				click("galleryFit")
				check(get("galleryFit").InnerLabel().Text() == "Fit view", "reset framing")
				click("galleryFit")
				click("galleryOverdraw")
				check(get("galleryOverdraw").InnerLabel().Text() == "Full color", "overdraw")
				step++
			case 2:
				click("galleryClose")
				check(draft["revision"] == state()["revision"] && draft["time"] == state()["time"], "draft state changed")
				candidate, err = vfx.PresetSource("violet-ascension")
				must(err)
				must(w.ShareVariation("Violet flare", candidate))
				click("openGallery")
				check(w.ShareVariation("Concurrent", candidate) != nil, "shared during modal review")
				step++
			case 3:
				get("galleryName").UI.ToInput().SetTextWithoutEvent("My campfire")
				click("galleryStore")
				check(state()["galleryCount"] == 2, "pin")
				check(get("galleryUse").UI.IsDisabled(), "apply identical draft")
				get("galleryProfile").UI.ToSelect().PickOptionByLabel("Mobile")
				get("galleryName").UI.ToInput().SetTextWithoutEvent("Lighter campfire")
				click("galleryStore")
				check(state()["galleryCount"] == 3 && state()["revision"] == draft["revision"], "mobile profile")
				step++
			case 4:
				get("galleryCards").Children[1].UI.ExecuteEvent(ui.EventTypeClick)
				click("gallerySide")
				click("galleryCompare")
				check(get("galleryCompare").InnerLabel().Text() == "Show variation", "compare draft")
				check(get("galleryUse").UI.IsDisabled(), "apply enabled while viewing draft")
				step++
			case 5:
				click("galleryCompare")
				check(get("galleryCompare").InnerLabel().Text() == "Show draft", "compare candidate")
				click("galleryFront")
				get("galleryScrub").UI.ToSlider().SetValue(.38)
				check(w.Save(false) != nil, "save during review")
				step++
			case 6:
				if get("galleryDelta").InnerLabel().Text() == "" {
					break
				}
				step++
			case 7:
				check(draft["revision"] == state()["revision"], "comparison changed the document")
				sample("integration_test_vfx_gallery_review.png")
				click("galleryUse")
				check(state()["galleryOpen"] == false && bytes.Equal(state()["data"].([]byte), candidate), "apply")
				step++
			case 8:
				click("undoEffect")
				check(draft["revision"] == state()["revision"], "undo")
				click("layerLock")
				locked := state()["revision"]
				check(locked != draft["revision"], "lock a layer")
				click("openGallery")
				click("galleryUse")
				check(state()["galleryOpen"] == true && state()["revision"] == locked, "overwrote a locked layer")
				click("galleryDiscard")
				check(state()["galleryCount"] == 2, "discard")
				click("galleryDiscard")
				click("galleryDiscard")
				check(state()["galleryCount"] == 0 && get("galleryUse").UI.IsDisabled(), "empty list")
				click("galleryPresets")
				click("galleryClose")
				step++
			case 9:
				click("undoEffect")
				check(draft["revision"] == state()["revision"], "undo layer lock")
				// Only the triggered layer changes color. Motion alone cannot
				// produce an image difference, or more than 32 live particles.
				data := []byte(`{"version":1,"name":"Release","layers":[
					{"name":"Lights","capacity":35,"lifetime":[1,1],"offset":[0,1,0],"radius":1.4,
					 "events":[{"on":"trigger","name":"release","count":35}],
					 "appearance":{"shape":"glow","blend":"additive","size":[0.5],"color":["#45aaff"],"emission":4}},
					{"name":"Trail","capacity":32,"lifetime":[1,1],"offset":[0,1,0],"ratePerUnit":24,
					 "appearance":{"shape":"glow","blend":"additive","size":[0.15],"color":["#ffffff"]}}
				]}`)
				must(w.Publish(&authoring.VFXDraft{Data: data}, vfx_workspace.PreviewOptions{
					Revision: state()["revision"].(string), Time: new(0.5), Playing: new(false),
					Moving: new(true), Trigger: new("release"),
				}, nil))
				must(w.ShareVariation("Warm", bytes.ReplaceAll(data, []byte("45aaff"), []byte("ff9922"))))
				step++
			case 10:
				draft = state()
				if draft["seeking"] == true {
					break
				}
				check(draft["live"].(int) > 35 && draft["dropped"] == uint64(0), "missing burst or trail")
				expectedLive = fmt.Sprintf("%d live · 0 dropped", draft["live"])
				click("openGallery")
				step++
			case 11:
				delta := get("galleryDelta").InnerLabel().Text()
				if delta == "" {
					break
				}
				check(!strings.HasSuffix(delta, " 0.00%"), "diagnostics missed triggered color change")
				check(get("galleryLive").InnerLabel().Text() == expectedLive, "variation lost burst or trail")
				sample("integration_test_vfx_gallery_warm.png")
				click("galleryCompare")
				step++
			case 12:
				check(get("galleryLive").InnerLabel().Text() == expectedLive, "draft lost burst or trail")
				sample("integration_test_vfx_gallery_cool.png")
				click("galleryClose")
				restored := state()
				for _, key := range []string{"revision", "time", "trigger", "moving", "live", "playing"} {
					check(restored[key] == draft[key], "changed working "+key)
				}
				fmt.Println("VFX gallery draft and variation:", expectedLive)
				step++
			case 13:
				w.Close()
				w.Shutdown()
				ed.cleanup()
				fmt.Println("VFX gallery passed")
				os.Exit(0)
			}
			if before != step {
				deadline = time.Now().Add(30 * time.Second)
			}
		}
		host.RunAfterFrames(1, advance)
	}
	host.RunAfterFrames(1, advance)
}
