//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/build"
	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/hid"
)

func init() { tests["content-library"] = testContentLibrary }

// Exercise the real workspace against a temporary project, including empty
// folders that cannot be discovered from the content index.
func testContentLibrary(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	fail := func(msg string) { ed.cleanup(); panic("content-library: " + msg) }
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	fs := ed.ProjectFileSystem()
	for _, folder := range []string{"Audio", "Environment", "Interface"} {
		must(fs.MkdirAll("Content/"+folder, 0755))
	}
	must(ed.Cache().SetFolder("Content/Environment"))
	must(content_database.WriteManifest(fs, "Content", content_database.Manifest{
		ID: "root", Defaults: content_database.FolderDefaults{Filter: "Nearest"},
	}))
	const icons = "src/editor/editor_embedded_content/editor_content/editor/textures/icons"
	files := []string{"Texture", "Material", "Mesh", "Shader", "Stage", "Music", "Sound", "Html", "Template", "Font", "Css", "ShaderPipeline", "RenderPass", "Spv", "Effect"}
	var first string
	for i, name := range files {
		path, err := filepath.Abs(filepath.Join(icons, name+".png"))
		must(err)
		imported, err := content_database.Import(path, fs, ed.Cache(), "")
		must(err)
		cc, err := ed.Cache().Read(imported[0].Id)
		must(err)
		if name != "Css" {
			cc.Config.AddTag("editor")
		}
		if i%2 == 1 {
			cc.Config.AddTag("icons")
		}
		if name == "Css" {
			first = cc.Id()
		}
		must(content_database.WriteConfig(cc.Path, cc.Config, fs))
		ed.Cache().IndexCachedContent(cc)
	}
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = fs
	db.SetProjectContentIndex(ed.Cache().List())
	// Mirror the editor's metadata listener before the workspace refreshes.
	ed.Events().OnContentChangesSaved.Add(func(string) { db.SetProjectContentIndex(ed.Cache().List()) })
	must(ed.contentPreview.Initialize(ed))
	w := &content_workspace.ContentWorkspace{}
	must(w.Initialize(ed))
	var menu, prompt *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		if filepath.Base(path) == "context_menu.go.html" {
			menu = doc
		} else if filepath.Base(path) == "confirm_prompt.go.html" {
			prompt = doc
		}
	}
	// The editor starts in Stage. Let the first batch of tiles and previews
	// load while the Content document is inactive.
	w.Close()
	host.RunAfterFrames(9, w.Open)
	el := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			fail("missing " + id)
		}
		return e
	}
	shot := func(name string) *image.RGBA {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, "integration_test_library_"+name+".png"))
		return img
	}
	click := func(e *document.Element) { e.UI.ExecuteEvent(ui.EventTypeClick) }
	checkBadges := func(want int) {
		count := 0
		for _, tile := range el("contentList").Children[1:] {
			badge := tile.Children[5]
			art := tile.Children[0]
			if art.HasClass("ready") && art.Children[1].UI.IsActive() {
				fail("placeholder showing over a loaded preview")
			}
			if badge.UI.IsActive() != (tile.UI.IsActive() && tile.HasClass("selected")) {
				fail("incorrect badge visibility for " + tile.Children[1].InnerLabel().Text())
			}
			if badge.UI.IsActive() {
				count++
			}
		}
		if count != want {
			fail(fmt.Sprintf("got %d visible checks, want %d", count, want))
		}
	}
	host.RunAfterFrames(16, func() {
		shot("browse")
		checkBadges(0)
		moveToPaintedCenter(host, el(first).Children[0].UI)
	})
	host.RunAfterFrames(18, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(20, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(23, func() {
		host.Window.Mouse.SetPosition(1, 1, float32(host.Window.Width()), float32(host.Window.Height()))
	})
	host.RunAfterFrames(30, func() {
		img := shot("grid")
		checkBadges(1)
		// Measure the painted glyph, excluding the thumbnail visible outside
		// the rounded corners of the badge. Allow for pixel snapping.
		badge := elementBoundsRectangle(host, img.Bounds(), el(first).Children[5].UI)
		inner := badge.Inset(badge.Dx() / 6)
		var glyph image.Rectangle
		for y := inner.Min.Y; y < inner.Max.Y; y++ {
			for x := inner.Min.X; x < inner.Max.X; x++ {
				if img.RGBAAt(x, y).G > 155 {
					glyph = glyph.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		offset := glyph.Min.Add(glyph.Max).Sub(badge.Min.Add(badge.Max))
		if glyph.Empty() || offset.X < -3 || offset.X > 3 || offset.Y < -3 || offset.Y > 3 {
			fail(fmt.Sprintf("check %v is not centered in badge %v", glyph, badge))
		}
		if !el("rightBody").UI.IsActive() || el("entryName").UI.ToInput().Text() != "Css" {
			fail("selecting a tile did not populate Details")
		}
		filter := el("textureFilterMode").UI.ToSelect()
		if !el("textureFilterSettings").UI.IsActive() || filter.Value() != "Inherit" ||
			el("textureFilterStatus").InnerLabel().Text() != "Nearest from folder settings" {
			fail("missing inherited texture filter")
		}
		filter.PickOptionByLabel("Linear")
		if db.ContentFilter(first) != "Linear" {
			fail("texture override did not reach the editor index")
		}
		if el("contentList").UIPanel.GridColumns() < 2 || el("contentList").Children[1] != el(first) {
			fail("grid or default order")
		}
		click(el("listView"))
		click(el("direction"))
	})
	host.RunAfterFrames(40, func() {
		shot("list")
		checkBadges(1)
		filter := el("textureFilterMode").UI.ToSelect()
		if filter.Value() != "Linear" {
			fail("lost texture override after switching views")
		}
		filter.PickOptionByLabel("Inherit")
		if db.ContentFilter(first) != "Nearest" {
			fail("clearing the texture override did not restore the folder filter")
		}
		if el("contentList").UIPanel.GridColumns() != 1 || el("contentList").Children[len(files)] != el(first) {
			fail("list or reverse order")
		}
		el("contentSearch").UI.ToInput().SetText("tag:icons")
	})
	host.RunAfterFrames(49, func() {
		shot("search")
		checkBadges(0)
		if el("assetCount").InnerLabel().Text() != "7 assets" || el("rightBody").UI.IsActive() {
			fail("filter did not prune selection")
		}
		el("contentSearch").UI.ToInput().SetText("no-results")
	})
	host.RunAfterFrames(55, func() {
		shot("filtered")
		if !el("resetFilters").UI.IsActive() {
			fail("no results")
		}
		click(el("resetFilters"))
		for _, row := range el("folders").Children {
			if row.Attribute("data-path") == "Content/Interface" {
				click(row)
				return
			}
		}
		fail("missing sibling folder")
	})
	host.RunAfterFrames(65, func() {
		shot("empty")
		if !el("emptyImport").UI.IsActive() || ed.Cache().Destination() != "Content/Interface" {
			fail("empty destination")
		}
		click(el("crumbs").Children[1])
		click(el("gridView"))
	})
	host.RunAfterFrames(73, func() {
		if ed.Cache().Destination() != "Content" || el("assetCount").InnerLabel().Text() != "15 assets" || el("contentList").UIPanel.GridColumns() < 2 {
			fail("return to Content")
		}
		if el("contentList").Children[0] != el("entryTemplate") {
			fail("clones replaced the template id")
		}
		click(el("contentList").Children[1])
		host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyLeftShift)
		click(el("contentList").Children[3])
		host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyLeftShift)
		if el("multiSelectNote").InnerLabel().Text() != "3 assets selected" || len(el("entryTags").Children) != 2 {
			fail("shared tags")
		}
		click(el("addTag"))
	})
	host.RunAfterFrames(78, func() {
		el("newTagInput").UI.ToInput().SetText("review")
		host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
	})
	host.RunAfterFrames(84, func() {
		if len(el("entryTags").Children) != 3 {
			fail("adding shared tag")
		}
		click(el("entryTags").Children[2].Children[1])
		w.Close()
	})
	host.RunAfterFrames(87, w.Open)
	host.RunAfterFrames(92, func() {
		checkBadges(3)
		if len(el("entryTags").Children) != 2 || el("entryTemplate").UI.IsActive() || el("identity").UI.IsActive() {
			fail("removing shared tag or reopening Content")
		}
		el("sortBy").UI.ToSelect().PickOptionByLabel("Size")
		var previous int64 = 1<<63 - 1
		for _, row := range el("contentList").Children[1:] {
			cc, err := ed.Cache().Read(row.Attribute("data-content-id"))
			must(err)
			stat, err := fs.Stat(cc.Path)
			must(err)
			if stat.Size() > previous {
				fail("descending size order")
			}
			previous = stat.Size()
		}
		click(el(first))
	})
	mouseClick := func(frame int, target func() *document.Element) {
		host.RunAfterFrames(frame, func() { moveToPaintedCenter(host, target().UI) })
		host.RunAfterFrames(frame+2, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+4, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	host.RunAfterFrames(97, func() {
		el("addTag").Parent.Value().UIPanel.ScrollToChild(el("addTag").UI)
	})
	mouseClick(103, func() *document.Element { return el("addTag") })
	host.RunAfterFrames(113, func() {
		img := shot("tag-input")
		_, _, _, bottom := elementBoundsPixels(host, img.Bounds(), el("newTagInput").UI)
		_, _, _, edge := elementBoundsPixels(host, img.Bounds(), el("newTagInput").Parent.Value().UI)
		if bottom > edge+1 {
			fail(fmt.Sprintf("tag input extends past the inspector: %v > %v", bottom, edge))
		}
		if !el("newTagInput").UI.ToInput().IsFocused() {
			fail("Add tag did not focus the input")
		}
		for _, key := range []hid.KeyboardKey{hid.KeyboardKeyO, hid.KeyboardKeyA, hid.KeyboardKeyK} {
			host.Window.Keyboard.SetKeyDownUp(key)
		}
	})
	host.RunAfterFrames(118, func() {
		shot("typing")
		host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
	})
	host.RunAfterFrames(126, func() {
		shot("tagged")
		cc, err := ed.Cache().Read(first)
		must(err)
		m, err := content_database.ReadManifest(fs, filepath.Dir(cc.Path))
		must(err)
		if !cc.Config.Tags.Contains("oak") || !m.Files[filepath.Base(cc.Path)].Tags.Contains("oak") {
			fail("Enter did not persist the new tag")
		}
		tags := el("entryTags").Children
		if len(tags) != 2 || !tags[1].UI.IsActive() || tags[1].Children[0].InnerLabel().Text() != "oak" || el("newTagInput").UI.IsActive() {
			fail("missing tag chip after Enter")
		}
	})
	mouseClick(130, func() *document.Element { return w.Doc.GetElementsByClass("more")[0] })
	host.RunAfterFrames(138, func() {
		if !build.Debug || menu == nil {
			return
		}
		options := menu.GetElementsByClass("contextOption")
		if len(options) != 5 || options[2].InnerLabel().Text() != "Copy relative path" || options[3].InnerLabel().Text() != "Copy absolute path" ||
			!options[4].HasClass("destructive") || options[4].Attribute("data-idx") != "4" {
			fail("missing source paths or misplaced Delete after the divider")
		}
		moveToPaintedCenter(host, options[1].UI)
	})
	host.RunAfterFrames(142, func() {
		img := shot("menu")
		if build.Debug {
			if menu == nil {
				fail("more actions did not open")
			}
			win, _ := menu.GetElementById("window")
			left, top, right, bottom := elementBoundsPixels(host, img.Bounds(), win.UI)
			if left < -0.5 || top < -0.5 || right > float32(img.Bounds().Dx())+0.5 || bottom > float32(img.Bounds().Dy())+0.5 {
				fail(fmt.Sprintf("more actions outside viewport: %v %v %v %v", left, top, right, bottom))
			}
		}
		if build.Debug {
			// Exercise both deletion routes against a referenced, disposable source.
			must(fs.MkdirAll("src", 0755))
			must(fs.WriteFile("src/ref.go", []byte("package game\n// "+first), 0644))
			cc, err := ed.Cache().Read(first)
			must(err)
			var checkPrompt func(bool, int)
			checkPrompt = func(byTag bool, left int) {
				if prompt == nil {
					if left == 0 {
						fail("no deletion confirmation")
					}
					host.RunNextFrame(func() { checkPrompt(byTag, left-1) })
					return
				}
				items := prompt.GetElementsByClass("pendingItem")
				if len(items) != 1 || !strings.Contains(items[0].InnerLabel().Text(), cc.Path) || !fs.FileExists(cc.Path) {
					fail("missing reference warning before deletion")
				}
				if byTag {
					confirm, _ := prompt.GetElementById("confirm")
					click(confirm)
					if fs.FileExists(cc.Path) {
						fail("tag deletion did not remove the confirmed source")
					}
					ed.cleanup()
					fmt.Println("content-library passed")
					os.Exit(0)
				}
				cancel, _ := prompt.GetElementById("cancel")
				click(cancel)
				prompt = nil
				if !fs.FileExists(cc.Path) {
					fail("cancelled deletion removed the source")
				}
				for _, tag := range el("tagFilterList").Children {
					if tag.Attribute("data-tag") == "oak" {
						tag.UI.ExecuteEvent(ui.EventTypeRightClick)
						click(menu.GetElementsByClass("contextOption")[0])
						host.RunNextFrame(func() { checkPrompt(true, 240) })
						return
					}
				}
				fail("missing oak tag")
			}
			click(menu.GetElementsByClass("contextOption")[4])
			host.RunNextFrame(func() { checkPrompt(false, 240) })
			return
		}
		ed.cleanup()
		fmt.Println("content-library passed")
		os.Exit(0)
	})
}
