package settings_workspace

import (
	"cmp"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/hid"
)

type packageDialog struct {
	w       *SettingsWorkspace
	manager ui.Manager
	doc     *document.Document
	tip     common_workspace.Tooltip
	key     hid.KeyCallbackId
	review  project.AlwaysPackageReview
}

func (w *SettingsWorkspace) reviewPackaging() project.AlwaysPackageReview {
	w.packageDelay = 0
	review, err := project.ReviewAlwaysPackage(w.editor.ProjectFileSystem(), w.editor.Cache(), w.projectSettings.KeepAssets)
	label := w.messages().Label("editor.settings.showPackage", "Show always packaged content")
	if err != nil {
		review.Warnings = append(review.Warnings, err.Error())
	} else {
		label += fmt.Sprintf(" (%d)", len(review.Assets))
	}
	if len(review.Warnings) > 0 {
		label += " !"
	}
	w.element("showPackaging").InnerLabel().SetText(label)
	return review
}

func (w *SettingsWorkspace) showPackaging(*document.Element) {
	if w.packageDialog != nil {
		return
	}
	d := &packageDialog{w: w}
	d.manager.Init(w.Host)
	if err := d.render("", "All sources"); err != nil {
		d.manager.Shutdown()
		slog.Error("opening package review", "error", err)
		return
	}
	w.packageDialog = d
	w.editor.BlurInterface()
	d.tip.InitAt(&d.manager, 110)
	d.key = w.Host.Window.Keyboard.AddKeyCallback(func(key int, state hid.KeyState) {
		if key == hid.KeyboardKeyEscape && (state == hid.KeyStateDown || state == hid.KeyStatePressedAndReleased) && !context_menu.IsOpen() && d.doc.IsActive() && !d.el("packageSource").UI.ToSelect().IsOpen() {
			w.Host.RunNextFrame(func() {
				if w.packageDialog == d {
					w.closePackageDialog()
				}
			})
		}
	})
}

func (w *SettingsWorkspace) PrepareForClose() func() {
	if d := w.packageDialog; d != nil {
		d.tip.Hide()
		d.doc.Deactivate()
		return func() {
			if w.packageDialog == d {
				d.doc.Activate()
			}
		}
	}
	return w.CommonWorkspace.PrepareForClose()
}

func (w *SettingsWorkspace) closePackageDialog() {
	if d := w.packageDialog; d != nil {
		w.packageDialog = nil
		w.Host.Window.Keyboard.RemoveKeyCallback(d.key)
		d.doc.Destroy()
		d.manager.Shutdown()
		w.editor.FocusInterface()
	}
}

func (d *packageDialog) el(id string) *document.Element {
	e, _ := d.doc.GetElementById(id)
	return e
}

func (d *packageDialog) render(query, source string) error {
	review := d.w.reviewPackaging()
	rows := slices.SortedFunc(maps.Values(review.Assets), func(a, b *project.PackageInclusion) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.ID, b.ID))
	})
	doc, err := markup.DocumentFromHTMLAsset(&d.manager, "editor/ui/overlay/always_package.go.html",
		struct {
			Rows     []*project.PackageInclusion
			Warnings []string
		}{rows, localizedPackageWarnings(d.w.messages(), review.Warnings)},
		map[string]func(*document.Element){
			"filter": d.filter, "menu": d.menu,
			"hint": d.hint, "hideHint": func(*document.Element) { d.tip.Hide() },
			"reveal": func(e *document.Element) { d.reveal(d.row(e), "") },
			"close":  func(*document.Element) { d.w.closePackageDialog() },
		})
	if err != nil {
		return err
	}
	if d.doc != nil {
		d.doc.Destroy()
	}
	d.doc = doc
	d.review = review
	d.el("packageSearch").UI.ToInput().SetTextWithoutEvent(query)
	d.el("packageSource").UI.ToSelect().PickOptionByLabelWithoutEvent(source)
	d.filter(nil)
	return nil
}

func (d *packageDialog) row(e *document.Element) *project.PackageInclusion {
	return d.review.Assets[e.Attribute("data-id")]
}

func matchesSource(row *project.PackageInclusion, source string) bool {
	switch source {
	case "Expression":
		return len(row.Expressions) > 0
	case "Folder":
		return len(row.Folders) > 0
	case "Asset":
		return row.Asset
	case "Exposed to Go":
		return row.Export != ""
	case "Stock":
		return row.Stock
	}
	return true
}

func (d *packageDialog) filter(*document.Element) {
	if d.doc == nil {
		return
	}
	d.tip.Hide()
	query := strings.ToLower(strings.TrimSpace(d.el("packageSearch").UI.ToInput().Text()))
	source := d.el("packageSource").UI.ToSelect().Value()
	count := 0
	for _, e := range d.doc.GetElementsByClass("packageRow") {
		row := d.row(e)
		show := matchesSource(row, source) && (query == "" || strings.Contains(strings.ToLower(row.Path+" "+row.ID+" "+editor_workspace.LocalizedPackageReasons(row, d.w.messages())), query))
		e.UI.SetVisibility(show)
		if show {
			count++
		}
	}
	d.el("emptyPackages").UI.SetVisibility(count == 0)
	d.el("packageRows").UIPanel.ResetScroll()
	d.el("packageCount").InnerLabel().SetText(fmt.Sprintf("%d / %d   ·   %s", count, len(d.review.Assets), d.w.messages().Label("editor.settings.packageTip", "Double-click to reveal, right-click for actions")))
}

func (d *packageDialog) hint(e *document.Element) {
	if context_menu.IsOpen() {
		return
	}
	row := d.row(e)
	d.tip.Show(row.Path+"\n"+editor_workspace.LocalizedPackageReasons(row, d.w.messages()), 500)
}

func (d *packageDialog) reveal(row *project.PackageInclusion, folder string) {
	if row.Stock {
		return
	}
	w := d.w
	w.closePackageDialog()
	if err := w.editor.SelectWorkspace("content"); err != nil {
		slog.Error("opening Content", "error", err)
		return
	}
	if folder != "" {
		workspace, _ := w.editor.Workspace("content")
		if content, ok := workspace.(interface{ OpenPackageFolder(string) }); ok {
			content.OpenPackageFolder(folder)
			return
		}
	}
	w.editor.Events().OnFocusContent.Execute(row.ID)
}

func (d *packageDialog) menu(e *document.Element) {
	row := d.row(e)
	host := d.w.Host
	d.tip.Hide()
	var options []context_menu.ContextMenuOption
	if !row.Stock {
		options = append(options, context_menu.ContextMenuOption{Label: d.w.messages().Label("editor.settings.showInBrowser", "Show in content browser"), Call: func() { d.reveal(row, "") }})
	}
	for _, dir := range row.Folders {
		options = append(options, context_menu.ContextMenuOption{Label: d.w.messages().Label("editor.settings.editFolder", "Edit folder") + ": " + dir, Call: func() { d.reveal(row, dir) }})
	}
	if row.Asset {
		options = append(options, context_menu.ContextMenuOption{Label: d.w.messages().Label("editor.settings.removeRule", "Remove individual rule"), Call: func() {
			ed := d.w.editor
			if err := ed.Cache().SetAlwaysPackage(ed.ProjectFileSystem(), []string{row.ID}, false); err != nil {
				slog.Error("removing package rule", "error", err)
				d.el("packageCount").InnerLabel().SetText(d.w.messages().Label("editor.settings.saveFail", "Could not save the change. See the editor log."))
				return
			}
			if err := d.render(d.el("packageSearch").UI.ToInput().Text(), d.el("packageSource").UI.ToSelect().Value()); err != nil {
				slog.Error("refreshing package review", "error", err)
			}
		}})
	}
	options = append(options, context_menu.ContextMenuOption{Label: d.w.messages().Label("editor.settings.copyPath", "Copy path"), Call: func() { host.Window.CopyToClipboard(row.Path) }})
	d.manager.DisableUpdate()
	if _, err := context_menu.Show(host, options, host.Window.Cursor.ScreenPosition(), d.manager.EnableUpdate); err != nil {
		slog.Error("package menu", "error", err)
	}
}

// AlwaysPackageReview is shared with project tooling. Keep the original
// patterns and errors in the review, and format a copy for display.
func localizedPackageWarnings(m *localization.Messages, warnings []string) []string {
	if m.Locale() == "" {
		return warnings
	}
	out := slices.Clone(warnings)
	for i, warning := range out {
		rest, ok := strings.CutPrefix(warning, "always package ")
		if !ok {
			continue
		}
		pattern, err := strconv.QuotedPrefix(rest)
		if err != nil {
			continue
		}
		suffix := rest[len(pattern):]
		if suffix == " matches no content or stock assets" {
			out[i] = m.FormatLabel("editor.settings.noMatches", "always package {pattern} matches no content or stock assets", localization.Args{"pattern": pattern})
		} else if reason, ok := strings.CutPrefix(suffix, ": "); ok {
			out[i] = m.FormatLabel("editor.settings.patternError", "always package {pattern}: {reason}", localization.Args{"pattern": pattern, "reason": reason})
		}
	}
	return out
}
