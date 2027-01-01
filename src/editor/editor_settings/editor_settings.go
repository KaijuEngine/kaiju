/******************************************************************************/
/* editor_settings.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_settings

import (
	"cmp"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/internal/userfiles"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

const (
	DefaultMCPPort         = 39393
	MinUIScalePercent      = 100
	MaxUIScalePercent      = 300
	settingsFileName       = "settings.json"
	maxRecentProjectsCount = 5

	// Existing installations start at standard detail and ask before reducing it.
	StagePreviewAsk      = ""
	StagePreviewStandard = "standard"
	StagePreviewFaster   = "faster"

	SupportsD3D12 = runtime.GOOS == "windows" && runtime.GOARCH == "amd64"
)

type Settings struct {
	Language              string // Empty follows the OS.
	EditorRenderer        string
	TouchpadMode          string
	StagePreview          string
	LastBuildMode         string   `visible:"false"`
	RecentProjects        []string `visible:"false"`
	RefreshRate           int32    `clamp:"60,0,320"`
	UseBatteryRefreshRate bool     `default:"false" label:"Use Battery Refresh Rate"`
	BatteryRefreshRate    int32    `default:"30" clamp:"30,0,320" label:"Battery Refresh Rate"`
	CodeEditor            string   `default:"code"`
	ImageEditor           string
	SVGEditor             string
	MeshEditor            string
	AudioEditor           string
	UIScalePercent        int                       // Zero follows the display.
	UIScrollSpeed         float32                   `default:"20" label:"UI Scroll Speed"`
	ShowGrid              bool                      `default:"true" label:"Show Viewport Grid"`
	ViewportGrid          rendering.ViewportGrid    `visible:"false"`
	ViewportMarkers       rendering.ViewportMarkers `visible:"false"`
	StagePanels           StagePanelSizes           `visible:"false"`
	UseSystemFileBrowser  bool                      `default:"false" label:"Use System File Browser"`
	// ShowFirstTimePopups toggles the first-time developer experience prompts
	// (ftde) shown in the stage and content workspaces for new projects.
	ShowFirstTimePopups bool `default:"true" label:"Show First Time Popups"`
	EditorCamera        EditorCameraSettings
	Snapping            SnapSettings
	Gizmo               GizmoSettings
	BuildTools          BuildToolSettings
	MCP                 MCPSettings                   `visible:"false" label:"MCP"`
	ActionBindings      []editor_action.ActionBinding `visible:"false" label:"Action Bindings"`
	// Workspaces is the persisted enable / visible / order state for every
	// known workspace, keyed by Workspace.ID(). Slice order is the load /
	// tab order. The editor's reconcile step on startup adds defaults for
	// any registered workspace that is missing from this slice and drops
	// entries whose workspace is no longer registered. Hidden from the
	// reflection-rendered settings UI because the Workspaces panel renders
	// it with a bespoke drag-to-reorder + toggle layout.
	Workspaces []WorkspaceConfig `visible:"false"`
}

// EffectiveSVGEditor keeps source editing available before a vector tool is configured.
func (s *Settings) EffectiveSVGEditor() string {
	return cmp.Or(strings.TrimSpace(s.SVGEditor), s.CodeEditor)
}

// StagePanelSizes stores preferred logical pixels. Zero keeps the responsive
// default for a panel the user has never resized.
type StagePanelSizes struct {
	HierarchyWidth int
	DetailsWidth   int
	ContentHeight  int
}

// WorkspaceConfig is a single workspace's persisted state.
//
// Enabled=false skips initialization entirely: the workspace is not added
// to the active set, its tab is not rendered, and event subscriptions are
// not wired up. Enabled=true means initialized and tabbed.
type WorkspaceConfig struct {
	ID      string `visible:"false"`
	Enabled bool
}

type EditorCameraSettings struct {
	ViewDistance       float32 `default:"10000" label:"View Distance"`
	ZoomSpeed          float32 `default:"120" label:"Zoom Speed"`
	FlySpeed           float32 `default:"10"`
	FlyBoostMultiplier float32 `default:"4" label:"Fly Boost Multiplier"`
	FlyXSensitivity    float32 `default:"0.2"`
	FlyYSensitivity    float32 `default:"0.2"`
}

func (s *EditorCameraSettings) EffectiveViewDistance() float32 {
	if s == nil || !rendering.ValidViewportDistance(s.ViewDistance) {
		return rendering.DefaultViewportDistance
	}
	return s.ViewDistance
}

type SnapSettings struct {
	TranslateIncrement float32
	RotateIncrement    float32
	ScaleIncrement     float32
}

type GizmoSettings struct {
	Size, Thickness, HitRadius float32
	Opacity, Animation         float32
}

func DefaultGizmoSettings() GizmoSettings {
	return GizmoSettings{Size: 106, Thickness: 3, HitRadius: 9, Opacity: 1, Animation: 1}
}

type BuildToolSettings struct {
	AndroidNDK string `label:"Android NDK"`
	JavaHome   string
	IOSTeamID  string
	IOSDevice  string
	MoltenVK   string
}

type MCPSettings struct {
	AllowSave          bool
	AllowBuild         bool
	AllowLaunch        bool
	AllowPluginRebuild bool
	Enabled            bool
	Port               int32  `default:"39393"`
	APIKey             string `label:"API Key"`
}

// setDefaults explicitly sets default values for all settings.
// Struct tag defaults are informational for the Editor UI, we
// must still explicitly set them in code.
func (s *Settings) setDefaults() {
	s.EditorRenderer = rendering.BackendVulkan
	s.LastBuildMode = "debug"
	s.RefreshRate = 60
	s.BatteryRefreshRate = 60
	s.CodeEditor = "code"
	s.UIScalePercent = 0
	s.UIScrollSpeed = 20
	s.ShowGrid = true
	s.ViewportGrid = rendering.DefaultViewportDisplay().Grid
	s.ViewportMarkers = rendering.DefaultViewportDisplay().Markers
	s.StagePanels = StagePanelSizes{}
	s.UseSystemFileBrowser = false
	s.ShowFirstTimePopups = true
	s.EditorCamera.ViewDistance = rendering.DefaultViewportDistance
	s.EditorCamera.ZoomSpeed = 120
	s.EditorCamera.FlySpeed = 10
	s.EditorCamera.FlyBoostMultiplier = 4
	s.EditorCamera.FlyXSensitivity = 0.2
	s.EditorCamera.FlyYSensitivity = 0.2
	s.Gizmo = DefaultGizmoSettings()
	s.NormalizeMCP()
}

func (s *Settings) NormalizeMCP() {
	if s.MCP.Port <= 0 || s.MCP.Port > 65535 {
		s.MCP.Port = DefaultMCPPort
	}
	if strings.TrimSpace(s.MCP.APIKey) == "" {
		s.MCP.APIKey = GenerateMCPKey()
	}
}

func GenerateMCPKey() string {
	key := make([]byte, 32)
	rand.Read(key)
	return base64.RawURLEncoding.EncodeToString(key)
}

func (s *Settings) AddRecentProject(path string) error {
	if runtime.GOOS == "windows" {
		// The next launch may have a different working directory.
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
	}
	return s.save(func(paths []string) []string {
		paths = slices.DeleteFunc(paths, func(p string) bool { return strings.EqualFold(p, path) })
		paths = slices.Insert(paths, 0, path)
		return paths[:min(len(paths), maxRecentProjectsCount)]
	})
}

func (s *Settings) RemoveRecentProject(path string) error {
	return s.save(func(paths []string) []string {
		return slices.DeleteFunc(paths, func(p string) bool { return strings.EqualFold(p, path) })
	})
}

// ReadRecentProjects takes a snapshot without initializing editor settings or
// scanning for build tools. A Jump List refresh may run in another process.
func ReadRecentProjects(dir string) ([]string, error) {
	unlock, err := userfiles.Lock(filepath.Join(dir, "settings.lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	return readRecentProjects(dir)
}

func readRecentProjects(dir string) ([]string, error) {
	var history struct{ RecentProjects []string }
	data, err := os.ReadFile(filepath.Join(dir, settingsFileName))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &history); err != nil {
		return nil, err
	}
	return history.RecentProjects[:min(len(history.RecentProjects), maxRecentProjectsCount)], nil
}

func (s *Settings) Save() error {
	return s.save(nil)
}

func (s *Settings) save(editHistory func([]string) []string) error {
	defer tracing.NewRegion("Settings.Save").End()
	s.NormalizeMCP()
	appData, err := filesystem.GameDirectory()
	if err != nil {
		return AppDataMissingError{err}
	}
	unlock, err := userfiles.Lock(filepath.Join(appData, "settings.lock"))
	if err != nil {
		return WriteError{err, false}
	}
	defer unlock()
	// A settings change in an older window must not roll back the picker
	// history. Apply only the requested history edit to the latest snapshot.
	if runtime.GOOS == "windows" {
		paths, err := readRecentProjects(appData)
		if err == nil {
			s.RecentProjects = paths
		} else if !os.IsNotExist(err) {
			return ReadError{err, false}
		}
	}
	if editHistory != nil {
		paths := editHistory(slices.Clone(s.RecentProjects))
		if slices.Equal(paths, s.RecentProjects) {
			return nil
		}
		s.RecentProjects = paths
	}
	f, err := os.Create(filepath.Join(appData, settingsFileName))
	if err != nil {
		return WriteError{err, false}
	}
	defer f.Close()
	if err := json.NewEncoder(f).Encode(*s); err != nil {
		return WriteError{err, true}
	}
	return nil
}

func (s *Settings) Load() error {
	defer tracing.NewRegion("Settings.Load").End()
	appData, err := filesystem.GameDirectory()
	if err != nil {
		return AppDataMissingError{err}
	}
	// Set defaults before attempting to load.
	// An existing settings file overrides these values during decode,
	// but also populates previously untracked settings with non-zero
	// value defaults.
	s.setDefaults()
	path := filepath.Join(appData, settingsFileName)
	if _, err := os.Stat(path); err != nil {
		// If the settings file doesn't exist, then create it. It is returning
		// here as there is no need to continue with the load if we're saving
		return s.Save()
	}
	unlock, err := userfiles.Lock(filepath.Join(appData, "settings.lock"))
	if err != nil {
		return ReadError{err, false}
	}
	defer unlock()
	f, err := os.Open(path)
	if err != nil {
		return ReadError{err, false}
	}
	defer f.Close()
	if err := s.decodeSettings(json.NewDecoder(f)); err != nil {
		return ReadError{err, true}
	}
	if s.BuildTools.AndroidNDK == "" {
		s.tryFindAndroidNDKPath()
	}
	if s.BuildTools.JavaHome == "" {
		s.tryFindJavaHomePath()
	}
	return nil
}
func (s *Settings) decodeSettings(decoder *json.Decoder) error {
	// Import credentials only. Legacy enablement never opts a user into MCP.
	var stored struct {
		*Settings
		WebAPI         *MCPSettings
		EditorRenderer json.RawMessage
		UIScalePercent json.RawMessage
	}
	stored.Settings = s
	if err := decoder.Decode(&stored); err != nil {
		return err
	}
	// Invalid startup preferences must not prevent loading other settings.
	var renderer string
	s.EditorRenderer = rendering.BackendVulkan
	if SupportsD3D12 && json.Unmarshal(stored.EditorRenderer, &renderer) == nil && renderer == rendering.BackendD3D12 {
		s.EditorRenderer = renderer
	}
	var percent int
	if json.Unmarshal(stored.UIScalePercent, &percent) != nil || percent < MinUIScalePercent || percent > MaxUIScalePercent {
		percent = 0
	}
	s.UIScalePercent = percent
	if s.StagePreview != StagePreviewStandard && s.StagePreview != StagePreviewFaster {
		s.StagePreview = StagePreviewAsk
	}
	if stored.WebAPI != nil {
		s.MCP = MCPSettings{Port: stored.WebAPI.Port, APIKey: stored.WebAPI.APIKey}
	}
	display := s.SavedViewportDisplay()
	s.EditorCamera.ViewDistance = display.ViewDistance
	s.ViewportGrid, s.ViewportMarkers = display.Grid, display.Markers
	s.NormalizeMCP()
	return nil
}

// Environment overrides and helper visibility belong to the editor session.
// ShowGrid remains authoritative for the View menu and the general settings UI.
func (s *Settings) SavedViewportDisplay() rendering.ViewportDisplay {
	d := rendering.DefaultViewportDisplay()
	d.Grid = s.ViewportGrid
	if d.Validate() != nil {
		d = rendering.DefaultViewportDisplay()
	}
	d.Grid.Visible = s.ShowGrid
	d.ViewDistance = s.EditorCamera.EffectiveViewDistance()
	if s.ViewportMarkers.Validate() == nil {
		d.Markers = s.ViewportMarkers
	}
	return d
}

func (s *Settings) tryFindAndroidNDKPath() {
	if env := os.Getenv("ANDROID_NDK_HOME"); env != "" {
		if info, err := os.Stat(env); err == nil && info.IsDir() {
			s.BuildTools.AndroidNDK = env
			return
		}
	}
	for _, ndk := range androidNDKSearchFolders() {
		if latest := latestNDKInFolder(ndk); latest != "" {
			s.BuildTools.AndroidNDK = latest
			return
		}
	}
}

// androidNDKSearchFolders lists the "ndk" folders of the Android SDK locations
// that the SDK manager and Android Studio use by default on each platform.
func androidNDKSearchFolders() []string {
	folders := []string{}
	for _, env := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if sdk := os.Getenv(env); sdk != "" {
			folders = append(folders, filepath.Join(sdk, "ndk"))
		}
	}
	if appdata, err := os.UserConfigDir(); err == nil && runtime.GOOS == "windows" {
		folders = append(folders, filepath.Join(appdata, "../Local/Android/Sdk/ndk"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		switch runtime.GOOS {
		case "darwin":
			folders = append(folders, filepath.Join(home, "Library/Android/sdk/ndk"))
		case "linux":
			folders = append(folders, filepath.Join(home, "Android/Sdk/ndk"))
		}
	}
	return folders
}

func latestNDKInFolder(ndk string) string {
	dir, err := os.ReadDir(ndk)
	if err != nil {
		return ""
	}
	dir = slices.DeleteFunc(dir, func(e os.DirEntry) bool { return !e.IsDir() })
	if len(dir) == 0 {
		return ""
	}
	slices.SortFunc(dir, func(a, b os.DirEntry) int {
		return strings.Compare(a.Name(), b.Name())
	})
	return filepath.Join(ndk, dir[len(dir)-1].Name())
}

func (s *Settings) tryFindJavaHomePath() {
	if env := os.Getenv("JAVA_HOME"); env != "" {
		if info, err := os.Stat(env); err == nil && info.IsDir() {
			s.BuildTools.JavaHome = env
			return
		}
	}
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		candidates = []string{
			`C:\Program Files\Android\Android Studio\jbr`,
			`C:\Program Files\Java`,
		}
	case "darwin":
		candidates = []string{
			"/Applications/Android Studio.app/Contents/jbr",
			"/Library/Java/JavaVirtualMachines",
		}
	default:
		candidates = []string{
			"/usr/lib/jvm",
			"/usr/java",
		}
	}
	for _, base := range candidates {
		if info, err := os.Stat(base); err != nil || !info.IsDir() {
			continue
		}
		s.BuildTools.JavaHome = base
		return
	}
}
