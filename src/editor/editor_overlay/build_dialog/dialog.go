package build_dialog

import (
	"io"
	"os"
	"runtime"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/hid"
)

type Config struct {
	PreferredMode string
	ProjectDir    string
	Remember      func(string)
	Start         func(Request) (string, error)
	OnClose       func()
}

type Dialog struct {
	manager       ui.Manager
	doc           *document.Document
	config        Config
	jobID, status string
	last          Request
	prompt        bool
}

func Show(host *engine.Host, cfg Config) (*Dialog, error) {
	d := &Dialog{config: cfg}
	d.manager.Init(host)
	doc, err := markup.DocumentFromHTMLAsset(&d.manager, "editor/ui/overlay/build.go.html", localizedTargets(runtime.GOOS, host.Messages), map[string]func(*document.Element){
		"closeBuild":     func(*document.Element) { d.Close() },
		"choosePlatform": func(*document.Element) { d.reset() },
		"chooseMode":     d.chooseMode,
		"submitBuild":    d.submit,
	})
	if err != nil {
		d.manager.Shutdown()
		return nil, err
	}
	d.doc = doc
	doc.EnableKeyboardNavigation()
	d.reset()
	return d, nil
}

func (d *Dialog) element(id string) *document.Element {
	el, _ := d.doc.GetElementById(id)
	return el
}

func (d *Dialog) JobID() string { return d.jobID }

func (d *Dialog) Close() {
	if d.doc == nil || d.jobID != "" || d.prompt {
		return
	}
	d.doc.Destroy()
	d.doc = nil
	d.manager.Host.RunNextFrame(d.manager.Shutdown)
	d.config.OnClose()
}

func (d *Dialog) Update() {
	if d.manager.Host.Window.Keyboard.KeyDown(hid.KeyboardKeyEscape) && !d.element("platform").UI.ToSelect().IsOpen() {
		d.Close()
	}
}

func (d *Dialog) selection() Request {
	r := Request{Platform: d.element("platform").UI.ToSelect().Value(), Mode: "debug"}
	if d.config.PreferredMode == "release" || r.Platform == "web" {
		r.Mode = "release"
	}
	return r
}

func (d *Dialog) chooseMode(el *document.Element) {
	if d.jobID != "" || d.prompt || el.UI.IsDisabled() {
		return
	}
	mode := el.Attribute("id")
	if mode != d.config.PreferredMode {
		d.config.PreferredMode = mode
		d.config.Remember(mode)
	}
	d.reset()
}

func (d *Dialog) reset() {
	d.last = Request{}
	d.status = ""
	d.draw()
}

func (d *Dialog) draw() {
	r := d.selection()
	busy := d.jobID != ""
	d.doc.SetElementDisabled(d.element("close"), busy)
	d.doc.SetElementDisabled(d.element("platform"), busy)
	for _, mode := range []string{"debug", "release"} {
		el := d.element(mode)
		if r.Mode == mode {
			d.doc.SetElementClasses(el, "mode", "active")
		} else {
			d.doc.SetElementClasses(el, "mode")
		}
		d.doc.SetElementDisabled(el, busy || mode == "debug" && r.Platform == "web")
	}
	for _, a := range []Action{Build, Open, BuildTo, Run} {
		request := r
		request.Action = a
		el := d.element(string(a))
		d.doc.SetElementDisabled(el, busy || r.Platform != "xbox" && request.Validate() != nil)
		label := el.Attribute("data-label")
		if d.last.Action == a && !busy && a != BuildTo {
			label = d.manager.Host.Messages.Label("editor.dialog.retry", "Retry")
			if d.last.RetryID != "" {
				if a == Open {
					label = d.manager.Host.Messages.Label("editor.dialog.retryOpen", "Retry Open")
				} else {
					label = d.manager.Host.Messages.Label("editor.dialog.retryRun", "Retry Run")
				}
			}
		}
		el.UI.ToButton().Label().SetText(label)
	}
	text := d.status
	if text == "" {
		r.Action = Run
		runErr := r.validateLocalized(runtime.GOOS, d.manager.Host.Messages)
		switch {
		case r.Platform == "xbox":
			text = d.manager.Host.Messages.Label("editor.dialog.xboxHelp", "Xbox requires a custom platform integration.")
		case runErr != nil:
			text = runErr.Error()
		case r.Platform == "android":
			text = d.manager.Host.Messages.Label("editor.dialog.apkHelp", "Build & Run installs the APK on a connected Android device.")
		case r.Platform == "ios":
			text = d.manager.Host.Messages.Label("editor.dialog.iosHelp", "Build & Open shows the app in Finder. Build & Run needs a paired device and an Apple team in Settings > Editor > Build tools.")
		case r.Platform == "ios-simulator":
			text = d.manager.Host.Messages.Label("editor.dialog.simHelp", "Build & Run uses a booted iPhone or iPad simulator. Some shaders require a physical device.")
		default:
			text = d.manager.Host.Messages.Label("editor.dialog.openOutput", "Build & Open shows the output folder in your file browser.")
		}
	}
	status := d.element("status")
	status.InnerLabel().SetText(text)
	if !busy && d.status != "" {
		d.doc.SetElementClasses(status, "modalDescription", "error")
	} else {
		d.doc.SetElementClasses(status, "modalDescription")
	}
}

func (d *Dialog) submit(el *document.Element) {
	if d.jobID != "" || d.prompt || el.UI.IsDisabled() {
		return
	}
	r := d.selection()
	r.Action = Action(el.Attribute("id"))
	if r.Platform == "xbox" {
		d.prompt = true
		d.manager.DisableUpdate()
		restore := func() { d.prompt = false; d.manager.EnableUpdate() }
		_, err := confirm_prompt.Show(d.manager.Host, confirm_prompt.Config{
			Title: d.manager.Host.Messages.Label("editor.dialog.xboxTitle", "Xbox platform integration"), Description: d.manager.Host.Messages.Label("editor.dialog.xbox", xboxMessage), CancelText: "OK", OnCancel: restore,
		})
		if err != nil {
			restore()
			d.status = d.manager.Host.Messages.Label("editor.dialog.xbox", xboxMessage)
			d.draw()
		}
		return
	}
	if r.Action == BuildTo {
		d.chooseOutput(r)
		return
	}
	if r.Action == d.last.Action && r.Platform == d.last.Platform && r.Mode == d.last.Mode {
		r.RetryID = d.last.RetryID
	}
	d.start(r)
}

func (d *Dialog) chooseOutput(r Request) {
	d.prompt = true
	d.manager.DisableUpdate()
	restore := func() {
		d.prompt = false
		d.manager.EnableUpdate()
	}
	// Escape belongs to the picker for the rest of this frame.
	cancel := func() { d.manager.Host.RunNextFrame(restore) }
	fail := func(err error) {
		restore()
		d.status = d.manager.Host.Messages.FormatLabel("editor.build.folderError", "Cannot open the output folder. {error}", localization.Args{"error": err.Error()})
		d.draw()
	}
	_, err := file_browser.Show(d.manager.Host, file_browser.Config{
		Title: d.manager.Host.Messages.Label("editor.dialog.chooseOutput", "Choose build output folder"), OnlyFolders: true,
		StartingPath: d.config.ProjectDir, OnCancel: cancel,
		OnConfirm: func(paths []string) {
			r.OutputDir = paths[0]
			start := func() {
				restore()
				d.start(r)
			}
			if err := d.confirmOutput(r.OutputDir, start, cancel); err != nil {
				fail(err)
			}
		},
	})
	if err != nil {
		fail(err)
	}
}

func (d *Dialog) confirmOutput(path string, start, cancel func()) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	if _, err := dir.Readdirnames(1); err == io.EOF {
		start()
		return nil
	} else if err != nil {
		return err
	}
	_, err = confirm_prompt.Show(d.manager.Host, confirm_prompt.Config{
		Title:       d.manager.Host.Messages.Label("editor.dialog.existing", "Build into an existing folder?"),
		Description: d.manager.Host.Messages.Label("editor.dialog.overwrite", "This folder already contains files. Matching build files will be replaced."),
		Items:       []string{path}, ConfirmText: d.manager.Host.Messages.Label("editor.dialog.build", "Build"), CancelText: d.manager.Host.Messages.Label("editor.cancel", "Cancel"),
		OnConfirm: start, OnCancel: cancel,
	})
	return err
}

func (d *Dialog) start(r Request) {
	d.last = r
	id, err := d.config.Start(r)
	if err != nil {
		d.status = err.Error()
	} else {
		d.jobID = id
		d.status = d.manager.Host.Messages.Label("editor.dialog.prepareBuild", "Preparing build...")
	}
	d.draw()
}

func (d *Dialog) Progress(status string) {
	if d.status != status {
		d.status = status
		d.element("status").InnerLabel().SetText(status)
	}
}

// Finish keeps the selection after errors. Only a completed build can retry
// the folder open or launch step without compiling again.
func (d *Dialog) Finish(message string, cancelled, retryOutput bool) {
	id := d.jobID
	d.jobID = ""
	switch {
	case cancelled:
		d.reset()
	case message == "":
		d.Close()
	default:
		d.status = message
		if retryOutput {
			d.last.RetryID = id
		}
		d.draw()
	}
}
