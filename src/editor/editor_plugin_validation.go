/******************************************************************************/
/* editor_plugin_validation.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"fmt"
	"log/slog"
	"strings"

	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/platform/profiler/tracing"
)

// validateCompiledPlugins is the startup-validation gate sandwiched
// between BlurInterface() and newProjectOverlay() inside the
// RunAfterFrames(2, ...) callback at editor_game_interface.go. It runs
// two checks against the user's plugin.json + on-disk plugin sources:
//
//   - MissingCompiledPlugins: enabled plugins in plugin.json whose Go
//     module path is NOT a key in the compiled-in editorPluginRegistry
//     (i.e. the user enabled a plugin since the last editor build, so
//     this binary cannot load it).
//   - StalePlugins: enabled plugins that ARE compiled in but whose source
//     tree contains a source, module or embedded file newer than the
//     editor binary's mtime (i.e. the user edited the plugin source since
//     the last build, so this binary is running the previous compile).
//
// The two checks are joined into a single confirm_prompt modal:
//
//   - Empty missing + empty stale or any per-step error: onResolved() is
//     invoked immediately so the editor proceeds to the project picker
//     (fail-open — a broken validation step must NEVER block startup).
//   - Non-empty: a confirm_prompt modal is opened with two choices,
//     "Recompile now" and "Continue". The modal title and description
//     adapt to which list(s) are populated; see CONTEXT decision 5 in
//     phases/10-plugin-stale-detection. The modal owns the resolution
//     flow — validateCompiledPlugins does NOT call onResolved on the
//     modal path; the OnConfirm/OnCancel closures handle it.
//
// OnConfirm restarts the editor on success. Both immediate and asynchronous
// failures reopen the project picker with the error.
//
// OnCancel records each MISSING plugin's module path in
// ed.sessionDisabledPlugins so the validator does not re-fire within the
// same process; STALE plugins are NOT tracked there because they will
// load (with their currently-compiled, stale code) and the natural
// startup flow proceeds. The plugin.json on disk is NOT modified —
// restart brings the modal back unless the user explicitly disables the
// plugin from the settings workspace, or recompiles to absorb the source
// changes.
func (ed *Editor) validateCompiledPlugins(onResolved func()) {
	defer tracing.NewRegion("Editor.validateCompiledPlugins").End()
	missing, mErr := ed.MissingCompiledPlugins()
	if mErr != nil {
		slog.Error("editor: validateCompiledPlugins missing-check failed; proceeding to project picker",
			"error", mErr)
		onResolved()
		return
	}
	stale, sErr := ed.StalePlugins()
	if sErr != nil {
		slog.Error("editor: validateCompiledPlugins stale-check failed; proceeding to project picker",
			"error", sErr)
		onResolved()
		return
	}
	if len(missing) == 0 && len(stale) == 0 {
		onResolved()
		return
	}
	m := ed.dialogMessages()
	title := m.Label("editor.dialog.plugins", "Plugins need attention")
	if len(stale) == 0 {
		title = m.Label("editor.dialog.pluginsMissing", "Plugins not compiled in")
	} else if len(missing) == 0 {
		title = m.Label("editor.dialog.pluginsStale", "Plugins have unbuilt source changes")
	}
	var items []string
	if len(missing) > 0 {
		items = append(items, m.Label("editor.dialog.pluginsDisabled", "Unavailable this session")+": "+strings.Join(pluginDisplayNames(missing), ", "))
	}
	if len(stale) > 0 {
		items = append(items, m.Label("editor.dialog.pluginsPrevious", "Using the last compiled version")+": "+strings.Join(pluginDisplayNames(stale), ", "))
	}
	if _, err := confirm_prompt.Show(ed.host, confirm_prompt.Config{
		Title:       title,
		Items:       items,
		Description: m.Label("editor.dialog.pluginsDescription", "Recompile to include all enabled plugins and their latest changes, or continue with the current editor."),
		ConfirmText: m.Label("editor.dialog.recompile", "Recompile now"),
		CancelText:  m.Label("editor.continue", "Continue"),
		OnConfirm: func() {
			recompileStartupPlugins(ed.RecompileWithPlugins, ed.host.RunOnMainThread, ed.retryNewProjectOverlay)
		},
		OnCancel: func() {
			// Session-disable only the MISSING plugins so the modal does
			// not re-fire for them within this process. STALE plugins are
			// intentionally NOT tracked: they will load with their
			// currently-compiled (stale) code and the user has explicitly
			// chosen "Continue" knowing that.
			for _, m := range missing {
				mp, mErr := modulePathFromInfo(m)
				if mErr != nil {
					slog.Warn("editor: cannot session-disable plugin (no module path); modal may re-appear on next launch",
						"path", m.Path, "package", m.Config.PackageName, "error", mErr)
					continue
				}
				ed.sessionDisabledPlugins[mp] = struct{}{}
			}
			onResolved()
		},
	}); err != nil {
		slog.Error("editor: failed to show startup-validation modal; proceeding to project picker",
			"error", err)
		onResolved()
	}
}

// The prompt has already closed. Only the main thread may open its replacement.
func recompileStartupPlugins(start func([]editor_plugin.PluginInfo, func(error)) error,
	runOnMainThread func(func()), reopen func(error)) {
	finish := func(err error) {
		if err != nil {
			slog.Error("startup plugin rebuild failed", "error", err)
			runOnMainThread(func() {
				reopen(fmt.Errorf("Plugin rebuild failed. Continuing with the current editor. See the log for details. %w", err))
			})
		}
	}
	if err := start(availablePluginsFn(), finish); err != nil {
		finish(err)
	}
}

// pluginDisplayNames extracts Config.Name from each PluginInfo in order
// so the modal description can list plugins in the same order the
// validation surfaced them.
func pluginDisplayNames(list []editor_plugin.PluginInfo) []string {
	names := make([]string, 0, len(list))
	for _, p := range list {
		names = append(names, p.Config.Name)
	}
	return names
}
