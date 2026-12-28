/******************************************************************************/
/* project_settings.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package project

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type Settings struct {
	PixelsPerUnit        float32 `json:"PixelsPerUnit,omitempty"`
	Display              display.Settings
	PreviewPresets       string
	Name                 string
	EntryPointStage      string
	Renderer             string
	ArchiveEncryptionKey string
	MaterialQuality      string // Blank ships the authored material. See Studio > Quality.
	KeepAssets           string `json:"KeepAssets,omitempty"` // Additional release roots for runtime lookups.
	WebChunkSizeMB       uint32 `json:"WebChunkSizeMB,omitempty"`
	VirtualizedGeometry  vg.Settings
	EditorSettings       EditorSettings `visible:"false"`
	Android              AndroidSettings
	IOS                  IOSSettings
	CrashReporting       crashreport.Config
	EditorVersion        float64 `visible:"false"`
}

func (c *Settings) EffectiveWebChunkSizeMB() uint32 {
	if c.WebChunkSizeMB == 0 {
		return 64
	}
	return c.WebChunkSizeMB
}

type EditorSettings struct {
	CameraMode      int    `visible:"false"`
	LatestOpenStage string `visible:"false"`
}

type AndroidSettings struct {
	RootProjectName string
	ApplicationId   string
}

type IOSSettings struct {
	BundleID string
}

func (c *Settings) Save(fs *project_file_system.FileSystem) error {
	defer tracing.NewRegion("Settings.Save").End()
	if err := c.ValidateDisplay(); err != nil {
		return err
	}
	if c.PixelsPerUnit != 0 && !textures.ValidPPU(c.PixelsPerUnit) {
		return fmt.Errorf("invalid pixels per unit: %v", c.PixelsPerUnit)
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
	c.PixelsPerUnit = textures.DefaultPixelsPerUnit
	c.VirtualizedGeometry = vg.DefaultSettings()
	c.Renderer = rendering.BackendVulkan
	err = json.NewDecoder(f).Decode(c)
	f.Close()
	if err != nil {
		return err
	}
	if !textures.ValidPPU(c.PixelsPerUnit) {
		return fmt.Errorf("invalid pixels per unit: %v", c.PixelsPerUnit)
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
