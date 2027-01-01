package stage_workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"time"

	"golang.org/x/image/draw"
	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// A single reusable upload surface bounds GPU memory across window resizes.
const liveEdge = 1024

type liveCamera struct {
	Position, LookAt         matrix.Vec3
	Width, Height, Near, Far float32
	Orthographic             bool
	Projection               matrix.Mat4
}
type gameFrame struct {
	navigation    string
	liveStats     *liveNavigationStats
	Frame         uint64
	Camera        *liveCamera
	width, height int
	rgba          *image.RGBA
	err           error
}
type liveGame struct {
	navigation          liveNavigation
	job, state, message string
	wait                func() (mcp.Handler, error)
	cancel              context.CancelFunc
	frames              <-chan gameFrame
	last                gameFrame
	guides              bool
	image               *ui.Image
	header              *ui.Panel
	caption             *ui.Label
}

func (w *StageWorkspace) LiveGameStatus() map[string]any {
	p := &w.live
	state := p.state
	if state == "" {
		state = "off"
	}
	return map[string]any{"state": state, "jobId": p.job, "width": p.last.width, "height": p.last.height, "frame": p.last.Frame, "guides": p.guides, "camera": p.last.Camera, "error": p.message, "navigation": w.LiveNavigationEnabled(), "navigationStatus": w.liveNavigationLabel(nil), "navigationStats": p.last.liveStats}
}
func (w *StageWorkspace) ToggleLiveGuides() { w.live.guides = !w.live.guides }
func (w *StageWorkspace) WaitForLiveGame(id string, ready func() (mcp.Handler, error)) {
	w.StopLiveGame()
	w.live.job, w.live.state, w.live.wait = id, "building", ready
}
func (w *StageWorkspace) StartLiveGame(id string, call mcp.Handler) {
	w.StopLiveGame()
	ctx, cancel := context.WithCancel(context.Background())
	frames := make(chan gameFrame)
	w.live.job, w.live.state, w.live.cancel, w.live.frames = id, "connecting", cancel, frames
	w.live.navigation.send = make(chan liveNavigationPatch, 1)
	go streamGame(ctx, call, frames, w.live.navigation.send)
}
func (w *StageWorkspace) StopLiveGame() {
	p := &w.live
	if p.cancel != nil {
		p.cancel()
	}
	if p.image != nil {
		p.image.Base().Hide()
		p.header.Base().Hide()
		p.caption.Base().Hide()
	}
	*p = liveGame{image: p.image, header: p.header, caption: p.caption, guides: p.guides}
}

func streamGame(ctx context.Context, call mcp.Handler, frames chan<- gameFrame, overlay <-chan liveNavigationPatch) {
	// Do not queue screenshots behind a slow renderer or occupy the game driver
	// continuously. Capture is read-only, even during a fixed-step playtest.
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var shown bool
	var label string
	var sendErr error
	defer func() {
		if shown {
			_, _ = sendLiveNavigation(context.Background(), call, liveNavigationPatch{})
		}
	}()
	for ctx.Err() == nil {
		select {
		case patch := <-overlay:
			label, sendErr = sendLiveNavigation(ctx, call, patch)
			if sendErr == nil {
				shown = patch.options.Visible
			} else {
				label = sendErr.Error()
			}
		default:
		}
		req, done := context.WithTimeout(ctx, 5*time.Second)
		result, err := call(req, "capture", json.RawMessage(`{"target":"game"}`))
		done()
		f := gameFrame{err: err}
		if err == nil {
			f, err = decodeGameFrame(result)
			f.err = err
		}
		f.navigation = label
		if shown && f.err == nil && sendErr == nil {
			f.liveStats, f.navigation = inspectLiveNavigation(ctx, call)
		}
		select {
		case frames <- f:
		case <-ctx.Done():
			return
		}
		if f.err != nil {
			return
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

func decodeGameFrame(r mcp.Result) (gameFrame, error) {
	var f gameFrame
	data, err := json.Marshal(r.Data)
	if err != nil {
		return f, err
	}
	if err = json.Unmarshal(data, &f); err != nil {
		return f, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(r.PNG))
	if err != nil {
		return f, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 16384 || cfg.Height > 16384 || int64(cfg.Width)*int64(cfg.Height) > 36<<20 {
		return f, errors.New("unsupported game framebuffer dimensions")
	}
	img, err := png.Decode(bytes.NewReader(r.PNG))
	if err != nil {
		return f, err
	}
	f.width, f.height = cfg.Width, cfg.Height
	scale := max(liveEdge, f.width, f.height)
	tw, th := max(1, f.width*liveEdge/scale), max(1, f.height*liveEdge/scale)
	f.rgba = image.NewRGBA(image.Rect(0, 0, tw, th))
	if tw == f.width && th == f.height {
		draw.Draw(f.rgba, f.rgba.Bounds(), img, image.Point{}, draw.Src)
	} else {
		// PNG decoding and sampling stay off the editor thread.
		draw.ApproxBiLinear.Scale(f.rgba, f.rgba.Bounds(), img, img.Bounds(), draw.Src, nil)
	}
	return f, nil
}

// UpdateLiveGame presents the next sample without dispatching any Stage input.
func (w *StageWorkspace) UpdateLiveGame() {
	p := &w.live
	fail := func(err error) {
		id := p.job
		w.StopLiveGame()
		p.job, p.state, p.message = id, "disconnected", err.Error()
		slog.Warn("Live preview disconnected", "reason", err)
	}
	if p.wait != nil {
		call, err := p.wait()
		if err != nil {
			fail(err)
			return
		}
		if call != nil {
			w.StartLiveGame(p.job, call)
		}
	}
	if p.frames == nil {
		return
	}
	if p.navigation.enabled {
		p.navigation.sync(w.stageView.Navigation.State())
	}
	select {
	case f := <-p.frames:
		if f.err != nil {
			fail(f.err)
			return
		}
		if err := w.presentLiveGame(f); err != nil {
			fail(err)
			return
		}
		p.state, p.last = "live", f
		p.last.rgba = nil
	default:
	}
	if p.last.width == 0 {
		return
	}
	area := w.stageViewport.area
	scale := w.Host.UIScale()
	var occupied matrix.Vec2
	if preview := w.cameraPreview.image; preview != nil && preview.Base().IsActive() {
		occupied = preview.Base().Layout().Offset()
		// A pinned preview also reserves a source label above its image.
		if caption := w.cameraPreview.caption; caption != nil && caption.Base().IsActive() {
			occupied = caption.Base().Layout().Offset()
		}
	}
	frame := liveBounds(area, p.last.width, p.last.height, scale, occupied)
	if w.NavigationPanel.open {
		// Keep both the live image and panel controls accessible on narrow layouts.
		panelWidth := float32(w.NavigationPanel.el("navPanel").UI.Layout().PixelSize().X())
		frame.width = min(frame.width, area.width-panelWidth-24*scale)
		frame.height = frame.width * float32(p.last.height) / float32(p.last.width)
	}
	if frame.width <= 8*scale || frame.height <= 0 || w.viewMenu.page != nil || w.DisplayPanel.IsOpen() {
		p.image.Base().Hide()
		p.header.Base().Hide()
		p.caption.Base().Hide()
		return
	}
	applyStageWorkspaceUIBounds(p.image.Base(), frame, 5)
	applyStageWorkspaceUIBounds(p.header.Base(), stageWorkspaceUIBounds{left: frame.left, top: frame.top - 24*scale, width: frame.width, height: 24 * scale}, 5)
	applyStageWorkspaceUIBounds(p.caption.Base(), stageWorkspaceUIBounds{left: frame.left + 8*scale, top: frame.top - 21*scale, width: frame.width - 8*scale, height: 21 * scale}, 6)
	p.header.Base().Show()
	p.image.Base().Show()
	p.caption.Base().Show()
}

func liveBounds(area stageWorkspaceUIBounds, width, height int, scale float32, occupied matrix.Vec2) stageWorkspaceUIBounds {
	inset := 12 * scale
	top := area.top + inset + 24*scale
	ratio := float32(width) / float32(height)
	size := min((area.width-2*inset)*.75, (area.height-2*inset-24*scale)*ratio)
	// The camera preview is anchored at bottom right. Pick the larger
	// aspect-preserving fit beside it or above it, including the gap.
	if occupied != (matrix.Vec2{}) {
		beside := occupied.X() - matrix.Float(area.left) - matrix.Float(2*inset)
		above := (occupied.Y() - matrix.Float(top) - matrix.Float(inset)) * matrix.Float(ratio)
		size = min(size, float32(max(beside, above)))
	}
	return stageWorkspaceUIBounds{area.left + inset, top, size, size / ratio}
}

func (w *StageWorkspace) presentLiveGame(f gameFrame) error {
	p := &w.live
	cache := w.Host.TextureCache()
	const key = "__editor/live-game"
	img := f.rgba
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	if p.guides {
		c := color.RGBA{66, 241, 210, 255}
		x, y := width/20, height/20
		for i := x; i < width-x; i++ {
			img.SetRGBA(i, y, c)
			img.SetRGBA(i, height-y-1, c)
		}
		for i := y; i < height-y; i++ {
			img.SetRGBA(x, i, c)
			img.SetRGBA(width-x-1, i, c)
		}
	}
	tex, ok := cache.Find(key, textures.TextureFilterLinear)
	if !ok {
		buf := image.NewRGBA(image.Rect(0, 0, liveEdge, liveEdge))
		draw.Draw(buf, img.Bounds(), img, image.Point{}, draw.Src)
		var err error
		tex, err = cache.InsertRawTexture(key, buf.Pix, liveEdge, liveEdge, textures.TextureFilterLinear)
		if err != nil {
			return err
		}
	} else if tex.TextureId.IsValid() {
		tex.WritePixels(w.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, int32(width), int32(height)}, Pixels: img.Pix}})
	}
	if p.image == nil {
		solid, err := cache.Texture(assets.TextureSquare, textures.TextureFilterLinear)
		if err != nil {
			return err
		}
		p.header = w.UiMan.Add().ToPanel()
		p.header.Init(solid, ui.ElementTypePanel)
		p.header.DontFitContent()
		p.header.SetColor(matrix.Color{.06, .07, .09, 1})
		p.image = w.UiMan.Add().ToImage()
		p.image.Init(tex)
		p.caption = w.UiMan.Add().ToLabel()
		p.caption.Init("")
		p.caption.SetWrap(false)
		p.caption.SetFontSize(13 * w.Host.UIScale())
		p.caption.SetBGColor(matrix.Color{.06, .07, .09, 1})
		p.caption.SetColor(matrix.Color{.5, 1, .9, 1})
	}
	p.caption.SetText(fmt.Sprintf("%s    %d × %d", w.messages().Label("editor.stage.ui.liveGame", "LIVE GAME"), f.width, f.height))
	v := float32(height) / liveEdge
	p.image.Base().ShaderData().UVs = matrix.Vec4{0, matrix.Float(1 - v), matrix.Float(float32(width) / liveEdge), matrix.Float(v)}
	return nil
}

func (w *StageWorkspace) HasLiveCamera() bool { return w.live.last.Camera != nil }

// Standard Stage cameras use a world-up pose. Reconstruct their X/Y Euler
// angles from the camera's backward axis, including vertical views.
func (c liveCamera) settings() (camera.CameraEntityData, matrix.Vec3, error) {
	cfg := camera.NewCameraDataBinding()
	dir := c.Position.Subtract(c.LookAt)
	if dir.Length() < matrix.Tiny || c.Width <= 0 || c.Height <= 0 || c.Near >= c.Far {
		return cfg, matrix.Vec3{}, errors.New("invalid live camera")
	}
	cfg.Width, cfg.Height, cfg.NearPlane, cfg.FarPlane = c.Width, c.Height, c.Near, c.Far
	if c.Orthographic {
		cfg.Type = camera.CameraTypeOrthographic
	} else {
		focal := matrix.Abs(c.Projection[5])
		if focal < matrix.Tiny {
			return cfg, matrix.Vec3{}, errors.New("invalid perspective projection")
		}
		cfg.FOV = float32(matrix.Rad2Deg(2 * matrix.Atan(1/focal)))
	}
	rot := matrix.Vec3{matrix.Rad2Deg(matrix.Atan2(-dir[1], dir[2])), matrix.Rad2Deg(matrix.Atan2(dir[0], matrix.Sqrt(dir[1]*dir[1]+dir[2]*dir[2]))), 0}
	return cfg, rot, nil
}

func (w *StageWorkspace) CopyLiveCamera() (*editor_stage_manager.StageEntity, error) {
	c := w.live.last.Camera
	if c == nil {
		return nil, errors.New("live camera unavailable")
	}
	cfg, rotation, err := c.settings()
	if err != nil {
		return nil, err
	}
	g, ok := w.ed.Project().EntityDataBinding(camera.BindingKey())
	if !ok {
		return nil, errors.New("camera binding unavailable")
	}
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	manager := w.stageView.Manager()
	e := manager.AddEntity("Game Camera Snapshot", c.Position)
	e.Transform.SetRotation(rotation)
	binding := w.attachEntityData(e, g)
	binding.SetFieldByName("Type", int(cfg.Type))
	binding.SetFieldByName("Width", cfg.Width)
	binding.SetFieldByName("Height", cfg.Height)
	binding.SetFieldByName("FOV", cfg.FOV)
	binding.SetFieldByName("NearPlane", cfg.NearPlane)
	binding.SetFieldByName("FarPlane", cfg.FarPlane)
	binding.SetFieldByName("IsMainCamera", false)
	// The Inspector reads binding fields when selection changes.
	manager.ClearSelection()
	manager.SelectEntity(e)
	return e, nil
}
