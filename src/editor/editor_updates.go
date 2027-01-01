package editor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/new_project"
	"kaijuengine.com/editor/internal/updater"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
	"kaijuengine.com/rendering"
)

// Keep the lease live until the OS closes our handles, after renderer and
// plugin teardown. Source builds never create updater state in the checkout.
var installationLease *os.File
var installUnavailable error
var trialOutput *os.File

func beginEditorSession() error {
	if updater.Trial() {
		// Reserve the pipe before the host starts any renderer or log workers.
		trialOutput, os.Stdout = os.Stdout, os.Stderr
		return nil
	}
	if !updater.Enabled() || autoTestEnabled() {
		return nil
	}
	i, err := updater.Current()
	if err != nil {
		installUnavailable = err
		return nil
	}
	installationLease, err = i.Session()
	if err != nil {
		return err
	}
	return nil
}

func updateFailure() string {
	if !updater.Enabled() {
		return ""
	}
	if i, err := updater.Current(); err == nil {
		if msg := i.Failure(); msg != "" {
			return "Update stopped. Running " + updater.Tag + ". " + msg
		}
	}
	return ""
}

func (ed *Editor) launchTrial() {
	r, err := updater.ReadTrial()
	if err != nil || !r.Rollback && !slices.Equal(r.Plugins, slices.Sorted(maps.Keys(editorPluginRegistry))) {
		slog.Error("updated editor failed plugin or build validation", "error", err)
		ed.host.Close()
		return
	}
	picker, err := new_project.Show(ed.host, ed.projectSelectConfig())
	if err != nil {
		ed.host.Close()
		return
	}
	picker.Pause()
	ed.host.RunAfterRender(func(*rendering.GPUDevice, engine.RenderFrame) {
		go func() {
			if !r.Ready(trialOutput) {
				ed.host.RunOnMainThread(ed.host.Close)
				return
			}
			i, err := updater.Current()
			if err == nil {
				installationLease, err = i.Session()
			}
			installUnavailable = err
			if err := crashreport.Start(editorCrashConfig(), "Kaiju Editor"); err != nil {
				slog.Warn("Crash reporter unavailable", "error", err)
			}
			ed.host.RunOnMainThread(func() {
				picker.Resume()
				if r.Project != "" && !r.Rollback {
					ed.openProject(r.Project, picker.Close)
				}
			})
		}()
	})
}

type editorUpdate struct {
	install updater.Install
	request updater.Request
	plugins pluginSnapshot
}

func (ed *Editor) cancelUpdate() {
	if u := ed.pendingUpdate; u != nil {
		os.Remove(u.install.Candidate(u.request.ID))
		ed.pendingUpdate = nil
	}
}

// acceptClose is the only path allowed to arm an installation.
func (ed *Editor) startUpdate() bool {
	u := ed.pendingUpdate
	if u == nil {
		return true
	}
	var err error
	if !u.request.Rollback {
		var snapshot pluginSnapshot
		snapshot, err = installedPlugins()
		if err == nil && !reflect.DeepEqual(snapshot, u.plugins) {
			err = errors.New("plugins changed during the update. Check again")
		}
		if err == nil && ed.projectSelected && ed.project.IsValid() {
			u.request.Project, err = filepath.Abs(ed.ProjectFileSystem().Name())
		}
	}
	if err == nil {
		err = u.install.CheckSessions(&installationLease)
	}
	if err == nil {
		err = u.install.Start(u.request)
	}
	if err != nil {
		ed.cancelClose()
		_, _ = confirm_prompt.Show(ed.host, confirm_prompt.Config{Title: ed.host.Messages.Label("editor.dialog.updateStop", "Update stopped"), Description: err.Error(), CancelText: ed.host.Messages.Label("editor.close", "Close")})
		return false
	}
	ed.pendingUpdate = nil
	return true
}

func (ed *Editor) EditorUpdates() {
	if ed.updateOpen || ed.closePending {
		return
	}
	ed.BlurInterface()
	ed.showUpdates(ed.FocusInterface)
}

type updateDialog struct {
	ed      *Editor
	resume  func()
	install updater.Install
}

func (ed *Editor) showUpdates(resume func()) {
	if ed.updateOpen || ed.closePending {
		resume()
		return
	}
	ed.updateOpen = true
	d := &updateDialog{ed: ed, resume: resume}
	cfg := confirm_prompt.Config{Title: ed.host.Messages.Label("editor.updates", "Editor updates"), CancelText: ed.host.Messages.Label("editor.close", "Close"), OnCancel: d.finish,
		Description: ed.host.Messages.Label("editor.dialog.installedNightly", "Installed nightly") + "  " + updater.Tag, ConfirmText: ed.host.Messages.Label("editor.dialog.updateCheck", "Check for updates"), OnConfirm: d.check}
	err := installUnavailable
	if updater.Enabled() && err == nil {
		d.install, err = updater.Current()
	}
	if !updater.Enabled() || err != nil {
		cfg.Description = ed.host.Messages.Label("editor.dialog.autoUpdate", "Automatic updates require a signed nightly in a writable folder. You can download a portable copy from GitHub.")
		if err != nil {
			cfg.Items = []string{err.Error()}
		}
		cfg.ConfirmText = ed.host.Messages.Label("editor.dialog.releases", "View releases")
		cfg.OnConfirm = func() { d.finish(); klib.OpenWebsite(updater.Repository) }
	} else if b, e := d.install.Previous(); e == nil {
		cfg.Items = []string{ed.host.Messages.Label("editor.dialog.previous", "Previous version") + "  " + b.Tag}
		cfg.DiscardText = ed.host.Messages.Label("editor.dialog.rollback", "Roll back")
		cfg.OnDiscard = func() { d.prepare(nil) }
	}
	d.show(cfg)
}

func (d *updateDialog) finish() {
	if d.ed.updateOpen {
		d.ed.updateOpen = false
		d.resume()
	}
}

func (d *updateDialog) show(c confirm_prompt.Config) *confirm_prompt.ConfirmPrompt {
	if c.CancelText == "" {
		c.CancelText = d.ed.host.Messages.Label("editor.close", "Close")
	}
	if c.OnCancel == nil {
		c.OnCancel = d.finish
	}
	p, err := confirm_prompt.Show(d.ed.host, c)
	if err != nil {
		slog.Error("update dialog", "error", err)
		c.OnCancel()
		return nil
	}
	return p
}

func (d *updateDialog) failed(err error) {
	slog.Error("editor update stopped", "error", err)
	detail := err.Error()
	if len(detail) > 2400 {
		detail = detail[:2400] + d.ed.host.Messages.Label("editor.dialog.log", "… See the editor log.")
	}
	d.show(confirm_prompt.Config{Title: d.ed.host.Messages.Label("editor.dialog.updateStop", "Update stopped"), Description: detail, ConfirmText: d.ed.host.Messages.Label("editor.dialog.releases", "View releases"), OnConfirm: func() { d.finish(); klib.OpenWebsite(updater.Repository) }})
}

func (d *updateDialog) check() {
	ctx, cancel := context.WithCancel(context.Background())
	p := d.show(confirm_prompt.Config{Title: d.ed.host.Messages.Label("editor.updates", "Editor updates"), Description: d.ed.host.Messages.Label("editor.dialog.checking", "Checking for compatible nightly builds…"), CancelText: d.ed.host.Messages.Label("editor.cancel", "Cancel"), OnCancel: func() { cancel(); d.finish() }})
	if p == nil {
		return
	}
	go func() {
		r, err := updater.GitHub().Check(ctx, updater.Tag)
		d.ed.host.RunOnMainThread(func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			p.Close()
			if err != nil {
				d.failed(err)
				return
			}
			if r == nil {
				d.show(confirm_prompt.Config{Title: d.ed.host.Messages.Label("editor.dialog.latest", "Editor is up to date"), Description: updater.Tag})
				return
			}
			d.show(confirm_prompt.Config{Title: d.ed.host.Messages.Label("editor.dialog.newNightly", "Nightly update available"), Description: d.ed.host.Messages.Label("editor.dialog.installed", "Installed") + "  " + updater.Tag + "\n" + d.ed.host.Messages.Label("editor.dialog.available", "Available") + "  " + r.Tag,
				Items:       []string{d.ed.host.Messages.Format("editor.dialog.downloadDescription", localization.Args{"size": fmt.Sprintf("%.1f", float64(r.Asset.Size)/(1<<20))})},
				ConfirmText: d.ed.host.Messages.Label("editor.dialog.download", "Download"), OnConfirm: func() { d.prepare(r) }})
		})
	}()
}

func (d *updateDialog) prepare(release *updater.Release) {
	ctx, cancel := context.WithCancel(context.Background())
	msg := d.ed.host.Messages.Label("editor.dialog.checkingEditor", "Checking the previous editor…")
	if release != nil {
		msg = d.ed.host.Messages.Format("editor.dialog.verifyUpdate", localization.Args{"version": release.Tag})
	}
	p := d.show(confirm_prompt.Config{Title: d.ed.host.Messages.Label("editor.updates", "Editor updates"), Description: msg, CancelText: d.ed.host.Messages.Label("editor.cancel", "Cancel"), OnCancel: func() { cancel(); d.finish() }})
	if p == nil {
		return
	}
	go func() {
		u, err := prepareUpdate(ctx, d.install, release, func() {
			d.ed.host.RunOnMainThread(func() {
				if ctx.Err() == nil {
					p.Close()
					p = d.show(confirm_prompt.Config{Title: d.ed.host.Messages.Label("editor.updates", "Editor updates"), Description: d.ed.host.Messages.Label("editor.dialog.rebuilding", "Rebuilding enabled native plugins…"), CancelText: d.ed.host.Messages.Label("editor.cancel", "Cancel"), OnCancel: func() { cancel(); d.finish() }})
				}
			})
		})
		d.ed.host.RunOnMainThread(func() {
			if ctx.Err() != nil {
				if u != nil {
					os.Remove(u.install.Candidate(u.request.ID))
				}
				return
			}
			cancel()
			p.Close()
			if err != nil {
				d.failed(err)
				return
			}
			title, action := d.ed.host.Messages.Label("editor.dialog.readyUpdate", "Ready to update"), d.ed.host.Messages.Label("editor.dialog.restartUpdate", "Restart and update")
			if release == nil {
				title, action = d.ed.host.Messages.Label("editor.dialog.restoreEditor", "Restore previous editor"), d.ed.host.Messages.Label("editor.dialog.restoreRestart", "Restore and restart")
			}
			d.show(confirm_prompt.Config{Title: title, Description: updater.Tag + " > " + u.request.New.Tag,
				Items:       []string{d.ed.host.Messages.Label("editor.dialog.rollbackDescription", "Rollback restores the editor and compiled plugins. Project files and SDK changes are separate.")},
				ConfirmText: action, CancelText: d.ed.host.Messages.Label("editor.cancel", "Cancel"),
				OnCancel: func() { os.Remove(u.install.Candidate(u.request.ID)); d.finish() },
				OnConfirm: func() {
					d.finish()
					d.ed.pendingUpdate = u
					d.ed.requestClose()
				}})
		})
	}()
}

func prepareUpdate(ctx context.Context, i updater.Install, release *updater.Release, building func()) (*editorUpdate, error) {
	lock, err := i.Writer()
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	r, err := i.Prepare(release == nil)
	if err != nil {
		return nil, err
	}
	helper, err := pfs.EngineFS.ReadFile(updater.Payload)
	if err != nil {
		return nil, err
	}
	if err = i.WriteHelper(helper); err != nil {
		return nil, err
	}
	u := &editorUpdate{install: i, request: r}
	if release == nil {
		return u, nil
	}
	u.plugins, err = installedPlugins()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(i.Dir, "download-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	stock := filepath.Join(dir, release.Asset.Name)
	if err = updater.GitHub().Download(ctx, *release, stock); err != nil {
		return nil, err
	}
	if len(u.plugins.Modules) > 0 {
		building()
	}
	path, err := u.plugins.rebuild(ctx, stock, dir)
	if err != nil {
		return nil, err
	}
	u.request.Plugins = u.plugins.Modules
	u.request.New.Tag = release.Tag
	u.request.New.Digest, err = updater.Digest(path)
	if err != nil {
		return nil, err
	}
	if path == stock && u.request.New.Digest != release.Asset.SHA256 {
		return nil, errors.New("verified editor changed during staging")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = os.Rename(path, i.Candidate(r.ID)); err != nil {
		return nil, err
	}
	return u, nil
}
