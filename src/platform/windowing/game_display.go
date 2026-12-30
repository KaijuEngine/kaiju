package windowing

import (
	"encoding/json"
	"fmt"
	"image"
	"runtime"
	"slices"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/display"
)

type GameDisplay struct {
	Config display.Config
	Code   display.Size
}

type displayState struct {
	GameDisplay
	configured bool
	preview    bool
	selected   display.Size
	limits     func() (monitor, work display.Size)
	constrain  func(int, int)
}

func (w *Window) fitStartup(work display.Size) {
	s := w.game.Config.Launch(work, w.game.Code, display.Size{Width: w.width, Height: w.height})
	w.width, w.height = s.Width, s.Height
}

func (w *Window) GameBounds() image.Rectangle {
	if w.game.preview && !w.isFullScreen {
		return image.Rect(0, 0, w.width, w.height)
	}
	return w.game.Config.Area(display.Size{Width: w.width, Height: w.height})
}

func (w *Window) GameWidth() int  { return w.GameBounds().Dx() }
func (w *Window) GameHeight() int { return w.GameBounds().Dy() }

// Android can access application assets only once it has a native window.
// Ignore desktop aspect locks and window sizes on the device.
func (w *Window) loadAndroidRenderScale(db assets.Database) error {
	if !db.Exists(display.AssetKey) {
		return nil
	}
	raw, err := db.Read(display.AssetKey)
	if err != nil {
		return err
	}
	var settings display.Settings
	if err := json.Unmarshal(raw, &settings); err != nil {
		return err
	}
	cfg, err := (display.Settings{AndroidRenderPercent: settings.AndroidRenderPercent}).Parse()
	if err != nil {
		return err
	}
	w.game.Config.AndroidRenderPercent = cfg.AndroidRenderPercent
	return nil
}

// AndroidRenderPercent only scales the renderer's intermediate attachments.
func (w *Window) AndroidRenderPercent() int {
	if runtime.GOOS == "android" {
		return w.game.Config.AndroidRenderPercent
	}
	return 0
}

// SetDisplayPreview allows the game driver to emulate a different device
// surface in a window. This does not modify the project or the player choices.
func (w *Window) SetDisplayPreview(enabled bool) {
	if w.game.preview != enabled {
		w.game.preview = enabled
		w.resizedFromNativeAPI = true
	}
}

// GamePoint converts top-left window coordinates to the game viewport, reporting hits inside it.
func (w *Window) GamePoint(x, y int) (image.Point, bool) {
	r := w.GameBounds()
	p := image.Pt(x, y)
	return p.Sub(r.Min), p.In(r)
}

func (w *Window) displayLimits() (display.Size, display.Size) {
	if w.game.limits != nil {
		return w.game.limits()
	}
	s := display.Size{Width: w.width, Height: w.height}
	if w.hasNative() {
		if m := w.MonitorResolutions(); len(m) > 0 {
			s = display.Size(m[0])
		}
	}
	return s, s
}

// AddResolution registers a candidate. Filter against the active monitor at query time.
func (w *Window) AddResolution(s display.Size) error {
	c := &w.game.Config
	if !c.Compatible(s) {
		return fmt.Errorf("invalid or incompatible resolution %s", s)
	}
	if !slices.Contains(c.Sizes, s) {
		c.Sizes = append(c.Sizes, s)
	}
	return nil
}

func (w *Window) Resolutions() []display.Size {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return nil
	}
	limit, work := w.displayLimits()
	var sizes []display.Size
	for _, s := range w.game.Config.Sizes {
		if limit.Contains(s) && (w.isFullScreen || work.Contains(s)) && w.game.Config.Compatible(s) {
			sizes = append(sizes, s)
		}
	}
	return sizes
}

func (w *Window) ValidateResolution(s display.Size) error {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return fmt.Errorf("mobile display size follows the device surface")
	}
	limit, work := w.displayLimits()
	if !w.game.Config.Allows(s) || !limit.Contains(s) {
		return fmt.Errorf("resolution %s is unavailable", s)
	}
	if !w.isFullScreen && !work.Contains(s) {
		return fmt.Errorf("window %s exceeds the available desktop", s)
	}
	return nil
}

// ApplyResolution runs on the game thread. In fullscreen the monitor mode stays unchanged.
func (w *Window) ApplyResolution(s display.Size) error {
	if err := w.ValidateResolution(s); err != nil {
		return err
	}
	w.game.selected = s
	if !w.isFullScreen {
		w.SetSize(s.Width, s.Height)
	}
	return nil
}

func (w *Window) RequestedResolution() display.Size { return w.game.selected }
func (w *Window) SceneResolution() display.Size {
	area := w.GameBounds()
	size := display.Size{Width: area.Dx(), Height: area.Dy()}
	if s := w.game.selected; w.isFullScreen && s.Valid() && size.Valid() {
		return display.Fit(display.Size{Width: min(size.Width, s.Width), Height: min(size.Height, s.Height)}, size)
	}
	return size
}
