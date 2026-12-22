/******************************************************************************/
/* project_settings.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project

import (
	"encoding/json"
	"log/slog"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type Settings struct {
	Display              display.Settings
	PreviewPresets       string
	Name                 string
	EntryPointStage      string
	Renderer             string
	ArchiveEncryptionKey string
	MaterialQuality      string // Blank ships the authored material. See Studio > Quality.
	VirtualizedGeometry  vg.Settings
	EditorSettings       EditorSettings `visible:"false"`
	Android              AndroidSettings
	CrashReporting       crashreport.Config
	EditorVersion        float64 `visible:"false"`
}

type EditorSettings struct {
	CameraMode      int    `visible:"false"`
	LatestOpenStage string `visible:"false"`
}

type AndroidSettings struct {
	RootProjectName string
	ApplicationId   string
}

func (c *Settings) Save(fs *project_file_system.FileSystem) error {
	defer tracing.NewRegion("Settings.Save").End()
	if err := c.ValidateDisplay(); err != nil {
		return err
	}
	f, err := fs.Create(project_file_system.ProjectConfigFile)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(f).Encode(*c); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (c *Settings) load(fs *project_file_system.FileSystem) error {
	defer tracing.NewRegion("Settings.load").End()
	f, err := fs.Open(project_file_system.ProjectConfigFile)
	if err != nil {
		return err
	}
	// Both new projects and older project files can omit this section. Seed
	// before decoding so a saved false value overrides the enabled default.
	c.VirtualizedGeometry = vg.DefaultSettings()
	c.Renderer = rendering.BackendVulkan
	err = json.NewDecoder(f).Decode(c)
	f.Close()
	if err != nil {
		return err
	}
	if c.EditorSettings.CameraMode == 0 {
		slog.Info("defaulting to 3D camera mode")
		c.EditorSettings.CameraMode = editor_controls.EditorCameraMode3d
	}
	c.VirtualizedGeometry = c.VirtualizedGeometry.Normalized()
	if c.Renderer != rendering.BackendD3D12 {
		c.Renderer = rendering.BackendVulkan
	}
	return c.Save(fs)
}
