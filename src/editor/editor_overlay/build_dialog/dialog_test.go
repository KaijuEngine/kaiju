package build_dialog

import (
	"runtime"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestTargetActions(t *testing.T) {
	for _, host := range []string{"windows", "linux", "darwin"} {
		options := targets(host)
		if len(options) != 7 || options[0].ID != host {
			t.Fatal(host, options)
		}
		seen := map[string]bool{}
		for _, target := range options {
			if seen[target.ID] {
				t.Fatal("duplicate platform", target.ID)
			}
			seen[target.ID] = true
			android := target.ID == "android" && host == "windows"
			available := target.ID == host || android || target.ID == "web"
			if (target.Unavailable == "") != (available || target.ID == "xbox") {
				t.Errorf("wrong availability for %s on %s", target.ID, host)
			}
			for _, mode := range []string{"debug", "release"} {
				for _, action := range []Action{Build, Open, Run} {
					r := Request{Platform: target.ID, Mode: mode, Action: action}
					want := target.ID == host || android && (mode == "debug" || action != Run) ||
						target.ID == "web" && mode == "release" && action != Run
					if err := r.validate(host); (err == nil) != want {
						t.Errorf("%s %+v: %v", host, r, err)
					}
				}
			}
		}
	}
}

func TestBuildDialog(t *testing.T) {
	db, err := assets.NewFileDatabase("../../editor_embedded_content/editor_content")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	host := engine.NewHost("Build", nil, db)
	*host.TextureCache() = rendering.NewTextureCache(nil, db)
	host.Window = windowing.NewHeadless(1280, 720)
	host.UIUpdater, host.UILateUpdater = engine.NewUpdater(), engine.NewUpdater()
	host.UIThreads().Start()
	host.Threads().Start()
	defer host.UIThreads().Stop()
	defer host.Threads().Stop()

	var requests []Request
	var remembered string
	closed := 0
	cfg := Config{
		Remember: func(mode string) { remembered = mode },
		OnClose:  func() { closed++ },
		Start:    func(r Request) (string, error) { requests = append(requests, r); return "test", nil },
	}
	d, err := Show(host, cfg)
	if err != nil {
		t.Fatal(err)
	}
	click := func(id string) { d.element(id).UI.ExecuteEvent(ui.EventTypeClick) }
	platform := d.element("platform").UI.ToSelect()
	if d.selection().Platform != runtime.GOOS || !d.element("debug").HasClass("active") {
		t.Fatal(d.selection())
	}
	platform.PickOptionByLabel("Web")
	if !d.element("debug").UI.IsDisabled() || !d.element("run").UI.IsDisabled() || d.element("open").UI.IsDisabled() {
		t.Fatal("unexpected Web controls")
	}
	click("open")
	d.Close()
	if closed != 0 || len(requests) != 1 || requests[0].Mode != "release" || remembered != "" {
		t.Fatal(requests, closed, remembered)
	}
	d.Finish("", true, false)
	platform.PickOption(0)
	if d.selection().Mode != "debug" || d.element("run").UI.IsDisabled() {
		t.Fatal("lost desktop mode after Web")
	}
	click("release")
	click("run")
	d.Finish("compile failed", false, false)
	if !strings.Contains(d.element("status").InnerLabel().Text(), "compile failed") || closed != 0 {
		t.Fatal("error not displayed")
	}
	click("run")
	if len(requests) != 3 || requests[1] != requests[2] || requests[2].Mode != "release" || remembered != "release" {
		t.Fatal(requests, remembered)
	}
	d.Finish("", false, false)
	if closed != 1 {
		t.Fatal("expected automatic close")
	}

	cfg.PreferredMode = remembered
	d, err = Show(host, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !d.element("release").HasClass("active") || d.selection().Platform != runtime.GOOS {
		t.Fatal("lost saved configuration")
	}
	var popup *document.Document
	prev := markup.InspectDocument
	defer func() { markup.InspectDocument = prev }()
	markup.InspectDocument = func(_ string, doc *document.Document) { popup = doc }
	d.element("platform").UI.ToSelect().PickOptionByLabel("Xbox")
	click("build")
	if popup == nil || len(requests) != 3 || !d.prompt {
		t.Fatal("Xbox must explain integration without starting a build")
	}
	ok, _ := popup.GetElementById("cancel")
	ok.UI.ExecuteEvent(ui.EventTypeClick)
	d.Close()
	if closed != 2 {
		t.Fatal("Xbox popup retained focus")
	}
}
