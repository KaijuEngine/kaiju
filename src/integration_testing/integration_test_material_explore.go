//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func init() {
	for _, name := range []string{"material-visual-authoring", "material-paint", "material-exploration"} {
		tests[name] = func(h *engine.Host) { testSurfaceTools(h, name) }
	}
	tests["automation-material-exploration"] = testExploreAutomation
}

func testSurfaceTools(h *engine.Host, name string) {
	ed, err := newWorkspaceTestEditorWithStageView(h)
	if err != nil {
		panic(err)
	}
	w := new(studio.Workspace)
	check := func(e error) {
		if e != nil {
			ed.cleanup()
			panic(fmt.Sprintf("%s: %v", name, e))
		}
	}
	check(ed.ProjectFileSystem().MkdirAll("Content", 0755))
	check(ed.ProjectFileSystem().WriteFile("database/project.json", []byte("{}"), 0600))
	check(w.Initialize(ed))
	w.Open()
	el := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			panic(id)
		}
		return e
	}
	click := func(id string) { el(id).UI.ExecuteEvent(ui.EventTypeClick) }
	choose := func(i int, label string) {
		el("properties").Children[i].Children[1].UI.ToSelect().PickOptionByLabel(label)
	}
	state := func() ms.State { d, e := w.AutomationState(); check(e); return d["state"].(ms.State) }
	// Compare the live R8 image with the replayable document after each
	// transition. A correct screenshot before erasing can hide stale pixels
	// from a dropped incremental upload or a cancelled undo build.
	var liveMask *rendering.Texture
	verifyMask := func(s ms.State) {
		mask := s.Masks[0]
		width, height, err := mask.Dimensions()
		check(err)
		key := fmt.Sprintf("__editor/materials/mask/0/0/%dx%d", width, height)
		tex, ok := h.TextureCache().Find(key, textures.TextureFilterLinear)
		if !ok || liveMask != nil && liveMask != tex {
			check(fmt.Errorf("missing or replaced live mask %s", key))
		}
		liveMask = tex
		var actual []byte
		h.RunOnRenderThread(func(device *rendering.GPUDevice) {
			actual, err = device.TextureRead(tex)
		})
		check(err)
		want, err := mask.Rasterize()
		check(err)
		if !bytes.Equal(actual, want.Pix) {
			check(fmt.Errorf("live mask does not match %d strokes", len(mask.Strokes)))
		}
	}
	finish := func() { w.Shutdown(); ed.cleanup(); fmt.Println(name, "passed"); os.Exit(0) }
	mouse := &h.Window.Mouse
	point := func(dx float32) {
		win := h.Window
		center := el("preview").UI.Entity().Transform.WorldPosition()
		width, height := float32(win.Width()), float32(win.Height())
		mouse.SetPosition(width/2+float32(center[0])+dx, height/2-float32(center[1]), width, height)
	}
	var start = time.Now()
	frame := 0
	var advance func()
	var before *image.RGBA
	var original, edited string
	var id string
	var erase bool
	advance = func() {
		frame++
		message := el("message").InnerLabel().Text()
		if time.Since(start) > 45*time.Second {
			check(fmt.Errorf("frame %d: %s, %s", frame, message, el("build").InnerLabel().Text()))
		}
		switch frame {
		case 6:
			el("mesh").UI.ToSelect().PickOptionByLabel("Bottle")
		case 10:
			if _, err := w.DiagnosticSnapshot(); err != nil {
				frame--
				break
			}
			original = ms.Revision(state())
			click("explore")
		case 14:
			if name == "material-exploration" {
				click("save")
				frame = 60
				break
			}
			if name == "material-paint" {
				choose(0, "Paint")
			} else {
				choose(0, "Sculpt")
			}
		case 18:
			choose(1, "layer.highlight")
		case 24:
			if _, err := w.DiagnosticSnapshot(); err != nil {
				frame--
				break
			}
			before, err = captureScreenshotImage(h)
			check(err)
			point(-25)
		case 26:
			point(-25)
			mouse.SetDown(hid.MouseButtonLeft)
		case 27, 28, 29, 30, 31:
			point(float32(frame-29) * 12)
		case 32:
			point(24)
			mouse.SetUp(hid.MouseButtonLeft)
		case 34:
			fmt.Println("received gesture", message)
		case 36:
			s := state()
			if name == "material-paint" {
				if len(s.Masks) != 1 || len(s.Masks[0].Strokes) == 0 {
					frame--
					break
				}
				if erase {
					if !s.Masks[0].Strokes[len(s.Masks[0].Strokes)-1].Erase {
						frame--
						break
					}
					if _, err := w.DiagnosticSnapshot(); err != nil {
						frame--
						break
					}
					frame = 109
					break
				}
			} else if len(s.Lighting) != 1 {
				frame--
				break
			}
			if _, err := w.DiagnosticSnapshot(); err != nil {
				frame--
				break
			}
			edited = ms.Revision(s)
		case 42:
			after, e := captureScreenshotImage(h)
			check(e)
			check(writeScreenshotImage(after, "integration_test_"+name+".png"))
			changed := 0
			for y := after.Rect.Dy() / 4; y < 3*after.Rect.Dy()/4; y++ {
				for x := after.Rect.Dx() / 3; x < 2*after.Rect.Dx()/3; x++ {
					a, b := after.RGBAAt(x, y), before.RGBAAt(x, y)
					if int(a.R)-int(b.R) > 3 || int(b.R)-int(a.R) > 3 {
						changed++
					}
				}
			}
			if changed < 10 {
				check(fmt.Errorf("surface unchanged after gesture (%d pixels)", changed))
			}
			fmt.Println(name, "changed pixels", changed)
			if name == "material-paint" {
				verifyMask(state())
			}
			click("undo")
			if ms.Revision(state()) != original {
				check(fmt.Errorf("gesture did not undo in one step"))
			}
			click("redo")
			if ms.Revision(state()) != edited {
				check(fmt.Errorf("gesture redo failed"))
			}
			if name == "material-visual-authoring" {
				finish()
				return
			}
		case 46:
			for _, row := range el("properties").Children {
				if len(row.Children) == 2 && row.Children[1].UI.IsType(ui.ElementTypeCheckbox) {
					row.Children[1].UI.ToCheckbox().SetChecked(true)
					break
				}
			}
			erase = true
			frame = 23
		case 50:
			click("save")
		case 112:
			verifyMask(state())
			click("undo")
			if ms.Revision(state()) != edited {
				check(fmt.Errorf("erase undo failed"))
			}
		case 115:
			if _, err := w.DiagnosticSnapshot(); err != nil {
				frame--
				break
			}
		case 118:
			verifyMask(state())
			frame = 49
		case 54:
			if !strings.HasPrefix(message, "Saved ") {
				frame--
				break
			}
			cc := ed.Cache().ListByType("Material")[0]
			if !w.OpenMaterial(cc.Id()) || ms.Revision(state()) != edited {
				check(fmt.Errorf("painted material did not round-trip"))
			}
			id = cc.Id()
			click("explore")
			frame = 90
		case 93:
			choose(0, "Paint")
		case 96:
			choose(1, "layer.highlight")
		case 99:
			found := false
			for _, row := range el("properties").Children {
				if len(row.Children) == 2 && row.Children[1].UI.IsType(ui.ElementTypeSelect) && row.Children[0].InnerLabel().Text() == "Texels / tile" {
					row.Children[1].UI.ToSelect().PickOptionByLabel("1024")
					found = true
					break
				}
			}
			if !found {
				check(fmt.Errorf("missing paint resolution control"))
			}
		case 103:
			s := state()
			if len(s.Masks) != 1 || s.Masks[0].Resolution != 1024 || el("build").InnerLabel().Text() != "Live" {
				frame--
				break
			}
			data, e := ms.EmbeddedPNG(ms.Parameter(&s.Doc, "layer.highlight.paint.texture").Asset)
			check(e)
			cfg, e := png.DecodeConfig(bytes.NewReader(data))
			check(e)
			if cfg.Width != 1024 || cfg.Height != 1024 || len(s.Masks[0].Strokes) == 0 {
				check(fmt.Errorf("resolution edit did not replay the mask"))
			}
			edited = ms.Revision(s)
			click("save")
		case 107:
			if !strings.HasPrefix(message, "Saved ") {
				frame--
				break
			}
			if !w.OpenMaterial(id) || ms.Revision(state()) != edited {
				check(fmt.Errorf("resized mask did not round-trip"))
			}
			finish()
			return
		case 61:
			if !strings.HasPrefix(message, "Saved ") {
				frame--
				break
			}
			id = ed.Cache().ListByType("Material")[0].Id()
			base := state()
			first, e := (ms.Generation{Seed: 21}).Generate(base, nil)
			check(e)
			second, e := (ms.Generation{Seed: 54}).Generate(first, nil)
			check(e)
			doc := authoring.Document{Files: ed.ProjectFileSystem(), Cache: ed.Cache()}
			_, e = doc.ForkGallery(context.Background(), id, "", ms.Branch{Name: "A"}, base, first)
			check(e)
			_, rev, e := authoring.LoadGallery(doc.Files, id)
			check(e)
			_, e = doc.ForkGallery(context.Background(), id, rev, ms.Branch{Name: "B", Parent: "A"}, first, second)
			check(e)
			choose(0, "Gallery")
		case 65:
			for _, row := range el("properties").Children {
				if row.Attribute("data-branch") == "B" {
					row.UI.ExecuteEvent(ui.EventTypeClick)
					break
				}
			}
		case 69:
			if _, e := w.DiagnosticSnapshot(); e != nil {
				frame--
				break
			}
			for _, row := range el("properties").Children {
				if len(row.Children) == 2 && row.Children[0].Attribute("data-review") == "compare" {
					row.Children[0].UI.ExecuteEvent(ui.EventTypeClick)
					break
				}
			}
		case 74:
			current, e := w.AutomationState()
			check(e)
			if current["compare"] != true {
				img, e := captureScreenshotImage(h)
				check(e)
				check(writeScreenshotImage(img, "integration_test_material-exploration.png"))
				check(fmt.Errorf("gallery did not enter comparison: %s", message))
			}
			if current["build"] != "Live" {
				frame--
				break
			}
		case 81:
			img, e := captureScreenshotImage(h)
			check(e)
			check(writeScreenshotImage(img, "integration_test_material-exploration.png"))
			click("explore")
			if ms.Revision(state()) != original {
				check(fmt.Errorf("preview changed the working graph"))
			}
			g, _, e := authoring.LoadGallery(ed.ProjectFileSystem(), id)
			check(e)
			s, e := ms.BlendControls(state(), g.Sources[g.Branches[1].Revision], .5, nil)
			check(e)
			if ms.Revision(s) == original || !w.OpenMaterial(id) || ms.Revision(state()) != original {
				check(fmt.Errorf("branch restoration failed"))
			}
			finish()
			return
		}
		w.Update(1.0 / 60)
		h.RunAfterFrames(1, advance)
	}
	h.RunAfterFrames(1, advance)
}

func testExploreAutomation(host *engine.Host) {
	check := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	root := automationEditorFixture()
	handler, cleanup, err := editor.IntegrationAutomation(host, root)
	check(err)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	token := rand.Text()
	server, err := session.Listen(ctx, 0, token, handler)
	check(err)
	client := mcp.Client("http://"+server.Addr+"/mcp", token)
	host.RunAfterFrames(6, func() {
		go func() {
			defer cancel()
			run := func(script string) {
				raw, err := json.Marshal(session.Args{"script": "local m=kaiju.material\n" + script})
				check(err)
				_, err = client(ctx, "execute", raw)
				check(err)
			}
			capture := func() []byte {
				r, err := client(ctx, "capture", json.RawMessage(`{"target":"studio"}`))
				check(err)
				_, err = png.Decode(bytes.NewReader(r.PNG))
				check(err)
				return r.PNG
			}
			_, err := client(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
			check(err)
			run(`m.create{preset="toon-glass"}; m.response{preset="charge"};m.preview{mesh="bottle"}`)
			original := capture()
			run(`m.current();m.save{path="Content/Glass.material"}`)
			run(`local s=m.current();m.audition{input="charge",value=1};assert(m.inspect().revision==s.revision);m.preview{}`)
			charged := capture()
			if bytes.Equal(original, charged) {
				panic("charge left the image unchanged")
			}
			check(os.WriteFile("integration_test_material-charge.png", charged, 0644))
			run(`local s=m.current();assert(not s.dirty);local q=m.probe{origin="nodes/tint"};assert(q.hit and q.value[3]>1)
 m.audition{};m.preview{}`)
			_ = capture()
			run(`m.current();assert(#m.sample{input="charge",value=.75}.parameters>0)
 m.generate{seed=17,ranges={opacity={.8,.98}}};m.variation{name="Bright"}`)
			run(`m.current();assert(#m.gallery().branches==0);m.share{variation="Bright"}`)
			run(`m.current();assert(#m.gallery().branches==1);m.checkout{branch='Bright'}
 local p=m.paint{mask={layer='layer.highlight',origin={-1,0},tiles={2,1},resolution=512,
    strokes={{points={{-.02,.5},{.5,.5}},pressure={.2,1},radius=.1,hardness=.5,strength=1,spacing=.2}}}}
 m.paint{mode='resize',revision=p.revision,mask={layer='layer.highlight',resolution=1024}}
 m.preview{}`)
			edited := capture()
			if bytes.Equal(original, edited) {
				panic("unchanged rendered material")
			}
			check(os.WriteFile("integration_test_automation-exploration.png", edited, 0644))
			run(`local s=m.current{compact=true};assert(s.source==nil and s.masks[1].width==2048)
 local v=m.probe{};assert(v.hit and #v.uv==2);assert(m.profile().instructions>0)`)
			run(`kaiju.history.undo()`)
			run(`local d=m.current();assert(not d.dirty and #m.gallery().branches==1)
 local opt=m.optimize{profile="Mobile",recipe={kind="optional",layers={"layer.highlight"}}}
 assert(opt.before.instructions>opt.after.instructions)
 m.publish{revision=opt.revision,path="Content/GlassMobile.material"}`)
			run(`m.current();local approval=m.approve{profile="Mobile",asset="Content/GlassMobile.material"}
 m.save{revision=approval.revision}`)
			run(`m.open{path="Content/Glass.material"};assert(m.quality{profile="Mobile"}.approved.Mobile)`)
			run(`m.create{name="Animated wash"}
 m.patch{edits={
    {op='node.add',node={id='clock',op='time'}},
    {op='node.add',node={id='coords',op='uv'}},
    {op='node.add',node={id='u',op='x',args={'coords'}}},
    {op='node.add',node={id='wash',op='color',args={'u','clock','u'}}},
    {op='connect',target='@output',pin='color',source='wash'}
 }}
 local b=m.bake{recipe={kind='uv',node='wash',width=256,height=128,origin={-1,0},tiles={2,1},
     format='rgba16f',time=0,frames=16,fps=12,columns=4}}
 assert(b.after.textures[1].storage=='rgba16f')
 m.preview{mesh="bottle"}`)
			check(os.WriteFile("integration_test_automation-flipbook.png", capture(), 0644))
			run(`m.current{compact=true};assert(m.quality().recipe.frames==16)
 m.bake{restore=true};assert(m.profile().textureSamples==0);m.preview{}`)
			_ = capture()
			host.RunOnMainThread(func() {
				cleanup()
				os.RemoveAll(root)
				fmt.Println("automation-material-exploration passed")
				os.Exit(0)
			})
		}()
	})
}
