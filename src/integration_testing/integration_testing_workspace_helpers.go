//go:build editor

/******************************************************************************/
/* integration_testing_workspace_helpers.go                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package integration_testing

import (
	"image"
	"os"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_database/content_previews"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func isTooltipEdge(img *image.RGBA, x, y int) bool {
	p := img.RGBAAt(x, y)
	return (matrix.Color8{p.R, p.G, p.B, 255}).Similar(editor_theme.Edge.AsColor8(), 6)
}

// Look for the horizontal border and dark padding. The tooltip can flip
// horizontally or vertically to stay inside the window.
func tooltipBorder(img *image.RGBA, cursor matrix.Vec2, gap int) (image.Point, int) {
	for _, dx := range []int{1, -1} {
		x := int(cursor.X()) + dx*gap
		for _, dy := range []int{1, -1} {
			for offset := -2; offset <= 2; offset++ {
				y := int(cursor.Y()) + dy*gap + offset
				if img.RGBAAt(x, y+dy*4).R > 80 {
					continue
				}
				width := 0
				for width < img.Bounds().Dx() && isTooltipEdge(img, x+dx*width, y) {
					width++
				}
				if width >= 60 {
					return image.Pt(x+dx*(width-5), y), width
				}
			}
		}
	}
	return image.Point{}, 0
}

type workspaceTestEditor struct {
	host           *engine.Host
	actions        *editor_action.Service
	settings       editor_settings.Settings
	events         editor_events.EditorEvents
	history        memento.History
	project        project.Project
	projectDir     string
	projectFS      project_file_system.FileSystem
	cache          *content_database.Cache
	contentPreview content_previews.ContentPreviewer
	stageView      editor_stage_view.StageView
}

func newWorkspaceTestEditorWithStageView(host *engine.Host) (*workspaceTestEditor, error) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		return nil, err
	}
	ed.stageView.Initialize(host, ed)
	return ed, nil
}

func newWorkspaceTestEditor(host *engine.Host) (*workspaceTestEditor, error) {
	projectDir, err := os.MkdirTemp("", "kaiju-workspace-")
	if err != nil {
		return nil, err
	}
	fs, err := project_file_system.New(projectDir)
	if err != nil {
		return nil, err
	}
	if err = fs.Mkdir(project_file_system.DatabaseFolder, os.ModePerm); err != nil && !os.IsExist(err) {
		return nil, err
	}
	ed := &workspaceTestEditor{
		host:       host,
		projectDir: projectDir,
		projectFS:  fs,

		settings: editor_settings.Settings{
			RefreshRate:           60,
			BatteryRefreshRate:    60,
			UIScrollSpeed:         20,
			ShowGrid:              false,
			UseBatteryRefreshRate: false,
			EditorCamera: editor_settings.EditorCameraSettings{
				ZoomSpeed:          120,
				FlySpeed:           10,
				FlyBoostMultiplier: 4,
				FlyXSensitivity:    0.2,
				FlyYSensitivity:    0.2,
			},
		},
	}
	// Publish and PackageDebug must use the same files and index as the editor.
	*ed.project.FileSystem() = fs
	ed.cache = ed.project.CacheDatabase()
	*ed.cache = content_database.New()
	ed.history.Initialize(512)
	ed.project.Settings.Name = "Workspace Integration"
	ed.project.Settings.EditorSettings.CameraMode = editor_controls.EditorCameraMode3d
	return ed, nil
}

func (e *workspaceTestEditor) cleanup() {
	if e.projectFS.Root != nil {
		_ = e.projectFS.Close()
	}
	if e.projectDir != "" {
		_ = os.RemoveAll(e.projectDir)
	}
}

func (e *workspaceTestEditor) Host() *engine.Host { return e.host }

func (e *workspaceTestEditor) Cache() *content_database.Cache { return e.cache }

func (e *workspaceTestEditor) ContentPreviewer() *content_previews.ContentPreviewer {
	return &e.contentPreview
}

func (e *workspaceTestEditor) Actions() *editor_action.Service { return e.actions }

func (e *workspaceTestEditor) Settings() *editor_settings.Settings { return &e.settings }

func (e *workspaceTestEditor) Events() *editor_events.EditorEvents { return &e.events }

func (e *workspaceTestEditor) History() *memento.History { return &e.history }

func (e *workspaceTestEditor) Project() *project.Project { return &e.project }

func (e *workspaceTestEditor) ProjectFileSystem() *project_file_system.FileSystem {
	return &e.projectFS
}

func (e *workspaceTestEditor) StageView() *editor_stage_view.StageView {
	return &e.stageView
}

func (e *workspaceTestEditor) BlurInterface() {}

func (e *workspaceTestEditor) FocusInterface() {}

func (e *workspaceTestEditor) IsInputFocused() bool { return false }

func (e *workspaceTestEditor) SelectWorkspace(string) error { return nil }

func (e *workspaceTestEditor) Workspace(string) (editor_workspace.Workspace, bool) {
	return nil, false
}

func (e *workspaceTestEditor) Workspaces() []editor_workspace.Workspace { return nil }

func (e *workspaceTestEditor) UpdateSettings() {}

func (e *workspaceTestEditor) ShowReferences(string) {}
