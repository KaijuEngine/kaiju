package editor

import (
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/filesystem"
)

const editorLocaleRoot = "editor/editor_embedded_content/editor_content/editor/locales/"

func loadEditorMessages(files fs.FS, dir string, tag string) (*localization.Messages, error) {
	m, err := localization.Load(files, editorLocaleRoot+"manifest.json")
	if err != nil {
		return nil, err
	}
	if dir != "" {
		for _, l := range m.Languages() {
			path := filepath.Join(dir, l.Tag+".json")
			data, err := os.ReadFile(path)
			if os.IsNotExist(err) {
				continue
			}
			if err == nil {
				err = m.Override(l.Tag, data)
			}
			if err != nil {
				slog.Warn("Ignoring translation override", "path", path, "error", err)
			}
		}
	}
	if err := m.SetLocale(editorLocale(tag)); err != nil {
		slog.Warn("Invalid editor language", "error", err)
	}
	return m, nil
}

func editorLocale(pref string) string {
	if pref == "" {
		return localization.String()
	}
	return pref
}

func (ed *Editor) initMessages() {
	dir := ""
	if app, err := filesystem.GameDirectory(); err == nil {
		dir = filepath.Join(app, "locales")
	}
	m, err := loadEditorMessages(project_file_system.EngineFS, dir, ed.settings.Language)
	if err != nil {
		slog.Error("Loading editor translations", "error", err)
		return
	}
	ed.host.Messages = m
}

// The global bars and commands already exist when the launcher opens.
func (ed *Editor) changeLauncherLanguage(tag string) error {
	if err := ed.host.Messages.SetLocale(editorLocale(tag)); err != nil {
		return err
	}
	ed.settings.Language = tag
	if err := ed.settings.Save(); err != nil {
		slog.Error("Saving language preference", "error", err)
	}
	ed.translateActions()
	ed.globalInterfaces.menuBar.RebuildWorkspaceTabs(nil, "")
	ed.globalInterfaces.statusBar.RefreshLanguage()
	return nil
}

func (ed *Editor) translateActions() {
	m := ed.host.Messages
	if m == nil {
		return
	}
	ed.translateStageActions()
	ed.translateOtherActions()
	r := ed.actions.Registry()
	r.SetPresentation(ActionEditorSaveStage, m.Text("editor.saveStage.label"), m.Text("editor.saveStage.description"))
	r.SetPresentation(ActionEditorSaveAll, m.Text("editor.saveAll.label"), m.Text("editor.action.EditorSaveAll.description"))
	r.SetPresentation(ActionEditorUndo, m.Text("editor.undo"), m.Text("editor.action.EditorUndo.description"))
	r.SetPresentation(ActionEditorRedo, m.Text("editor.redo"), m.Text("editor.action.EditorRedo.description"))
	r.SetPresentation(ActionEditorOpenPalette, m.Text("editor.palette"), m.Text("editor.action.EditorOpenPalette.description"))
	r.SetPresentation(ActionEditorOpenStage, m.Text("editor.openStage.label"), m.Text("editor.action.EditorOpenStage.description"))
}
