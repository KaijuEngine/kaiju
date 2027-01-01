package settings_workspace

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_plugin"
	"kaijuengine.com/engine/ui/markup/document"
)

type extensionController interface {
	LuaExtensions() ([]editor_plugin.LuaExtension, string)
	ReloadLuaExtensions()
}

func (w *SettingsWorkspace) extensionStatus(message string) {
	w.luaInstallStatus = message
	if w.Doc != nil {
		w.element("luaInstallStatus").InnerLabel().SetText(message)
	}
}

func (w *SettingsWorkspace) toggleExtension(e *document.Element) {
	controller, ok := w.editor.(extensionController)
	i, err := strconv.Atoi(e.Attribute("data-idx"))
	if !ok || err != nil || i < 0 || i >= len(w.extensions) {
		return
	}
	ext := &w.extensions[i]
	if err := editor_plugin.SetLuaEnabled(*ext, !ext.Enabled); err != nil {
		e.UI.ToCheckbox().SetCheckedWithoutEvent(ext.Enabled)
		w.extensionStatus(err.Error())
		return
	}
	ext.Enabled = !ext.Enabled
	controller.ReloadLuaExtensions()
}

func (w *SettingsWorkspace) installLua(*document.Element) {
	controller, ok := w.editor.(extensionController)
	if !ok || w.downloadingPlugin || w.recompiling {
		return
	}
	url := strings.TrimSpace(w.element("luaPluginUrl").UI.ToInput().Text())
	if url == "" {
		w.extensionStatus(w.messages().Label("editor.settings.luaUrl", "Enter a public GitHub repository URL or a local project extension directory."))
		return
	}
	project := ""
	if w.element("projectLua").UI.ToCheckbox().IsChecked() {
		project = w.editor.ProjectFileSystem().FullPath("")
	}
	w.downloadingPlugin = true
	w.extensionStatus(w.messages().Label("editor.settings.luaCheck", "Validating Lua extension…"))
	host := w.Host
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		var message string
		var err error
		if project != "" {
			var ext editor_plugin.LuaExtension
			ext, err = editor_plugin.InstallProjectLua(ctx, project, url)
			message = ext.Name + " · " + w.messages().Label("editor.settings.luaLocal", "Installed for this project. Share Extensions and extensions.lock together.")
		} else {
			err = editor_plugin.InstallGitHubLua(ctx, url, func(id, source string) error {
				tool, err := session.PrepareExtension(ctx, id, source)
				if err == nil {
					message = w.messages().Label("editor.settings.luaGlobal", "Installed. Search the command palette for") + ": " + tool.Info().Label
				}
				return err
			})
		}
		host.RunOnMainThread(func() {
			w.downloadingPlugin = false
			if err != nil {
				w.extensionStatus(w.messages().Label("editor.settings.luaFail", "Install failed.") + " " + err.Error())
				return
			}
			if w.Doc != nil {
				input := w.element("luaPluginUrl").UI.ToInput()
				if strings.TrimSpace(input.Text()) == url {
					input.SetTextWithoutEvent("")
				}
			}
			w.extensionStatus(message)
			controller.ReloadLuaExtensions()
		})
	}()
}

// Preserve the user's search, scroll position and pending URLs on reload.
func (w *SettingsWorkspace) refreshPluginSettings() {
	query := w.element("settingsSearch").UI.ToInput().Text()
	url := w.element("luaPluginUrl").UI.ToInput().Text()
	project := w.element("projectLua").UI.ToCheckbox().IsChecked()
	nativeURL := w.element("gitPluginUrl").UI.ToInput().Text()
	scroll := w.element("settingsScroll").UIPanel.ScrollY()
	if err := w.ReloadUI(uiFile, w.uiData(), w.funcMap()); err != nil {
		slog.Error("Refreshing Lua extensions", "error", err)
		return
	}
	w.reloadedUI()
	w.element("settingsSearch").UI.ToInput().SetTextWithoutEvent(query)
	w.element("luaPluginUrl").UI.ToInput().SetTextWithoutEvent(url)
	w.element("projectLua").UI.ToCheckbox().SetCheckedWithoutEvent(project)
	w.element("gitPluginUrl").UI.ToInput().SetTextWithoutEvent(nativeURL)
	w.CommonOpen()
	w.refreshMCPStatus()
	w.refreshStages()
	w.filterSettings(nil)
	w.element("settingsScroll").UIPanel.SetScrollY(scroll)
}
