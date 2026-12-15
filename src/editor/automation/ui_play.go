package automation

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

// StudioInput represents a native UI frame. Coordinates are logical CSS
// pixels. Press and release are distinct frames, even on slow machines.
type StudioInput struct {
	X        float32 `json:"x"`
	Y        float32 `json:"y"`
	ScrollX  float32 `json:"scrollX,omitempty"`
	ScrollY  float32 `json:"scrollY,omitempty"`
	Down     bool    `json:"down,omitempty"`
	Up       bool    `json:"up,omitempty"`
	Keys     []int   `json:"keys,omitempty"`
	Releases []int   `json:"releases,omitempty"`
	Navigate string  `json:"navigate,omitempty"`
	Delta    float64 `json:"delta"`
	Pause    bool    `json:"pause,omitempty"`
}

type UIPlayFrame struct {
	Pixels        []byte `json:"-"`
	Changed       bool
	Width, Height int
	Seconds       float64
	Actions       []string
	Focus         string
	Metrics       Args
	Paused        bool
	Err           error `json:"-"`
}

// Play keeps a single hidden native host alive for the current
// document. One request in flight bounds the image queue. A pause leaves
// the document, including scroll positions and focused controls, intact.
func (v StudioView) Play(ctx context.Context, root, html string, actions []string, inputs <-chan StudioInput, frames chan<- UIPlayFrame) error {
	s := &uiShot{HTML: html, Width: v.Width, Height: v.Height, DPR: v.DPR, Seconds: v.Seconds, Backdrop: v.Backdrop, Play: true, Actions: actions}
	w, h, err := s.dimensions()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "production-worker")
	cmd.Env = append(os.Environ(), "KAIJU_UI_SCALE="+strconv.FormatFloat(v.DPR, 'g', -1, 64))
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer out.Close()
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() { cancel(); cmd.Wait() }()
	watchdog := time.AfterFunc(45*time.Second, cancel)
	defer watchdog.Stop()
	enc := json.NewEncoder(in)
	if err = enc.Encode(productionRequest{Root: root, Width: w, Height: h, UI: s}); err != nil {
		return err
	}
	// Wait for the handshake before sending inputs so the production
	// request decoder cannot buffer the first packet of the play stream.
	var ready [1]byte
	if _, err = io.ReadFull(out, ready[:]); err != nil || ready[0] != 1 {
		return errors.New("native playback worker could not start")
	}
	for {
		watchdog.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case input, ok := <-inputs:
			if !ok {
				return nil
			}
			watchdog.Reset(30 * time.Second)
			if err = enc.Encode(input); err != nil {
				return err
			}
		}
		var size uint32
		if err = binary.Read(out, binary.LittleEndian, &size); err != nil {
			return err
		}
		if size > 64<<20 {
			return errors.New("playback metrics exceeded 64 MiB")
		}
		var f UIPlayFrame
		if err = json.NewDecoder(io.LimitReader(out, int64(size))).Decode(&f); err != nil {
			return err
		}
		if f.Width != w || f.Height != h {
			return errors.New("playback viewport changed")
		}
		if f.Changed {
			f.Pixels = make([]byte, w*h*4)
			if _, err = io.ReadFull(out, f.Pixels); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case frames <- f:
		}
	}
}

func applyStudioInput(host *engine.Host, doc *document.Document, input StudioInput, dpr float32) {
	win := host.Window
	m := &win.Mouse
	m.MoveTo(input.X*dpr, input.Y*dpr, float32(win.Width()), float32(win.Height()))
	if input.Down {
		m.SetDown(hid.MouseButtonLeft)
	}
	if input.Up {
		m.SetUp(hid.MouseButtonLeft)
	}
	if input.ScrollX != 0 || input.ScrollY != 0 {
		m.SetScroll(input.ScrollX, input.ScrollY)
	}
	for _, key := range input.Keys {
		if key >= 0 && key < hid.KeyboardKeyMaximum {
			win.Keyboard.SetKeyDown(key)
		}
	}
	for _, key := range input.Releases {
		if key >= 0 && key < hid.KeyboardKeyMaximum {
			win.Keyboard.SetKeyUp(key)
		}
	}
	if input.Navigate != "" {
		doc.HandleKey(input.Navigate)
	}
}

func playWorker(host *engine.Host, man *ui.Manager, s *uiShot, out io.Writer, w, h int) error {
	var mu sync.Mutex
	var events []string
	handlers := map[string]func(*document.Element){}
	for _, name := range s.Actions {
		handlers[name] = func(e *document.Element) {
			mu.Lock()
			if len(events) < 64 || s.Verify && len(events) == 64 {
				events = append(events, name+"  /  "+e.Attribute("data-kui-path"))
			}
			mu.Unlock()
		}
	}
	doc := markup.DocumentFromHTMLStringStandard(man, s.HTML, "", "preview.kui", nil, handlers, nil)
	defer doc.Destroy()
	problems := traceUIStyles(doc)
	if _, _, err := startUI(host, doc, w, h, s.Seconds); err != nil {
		return err
	}
	if s.Verify {
		return verifyUIWorker(host, doc, s, out, w, h, problems, func() []string {
			mu.Lock()
			defer mu.Unlock()
			result := events
			events = nil
			return result
		})
	}
	doc.ResumeAnimations()
	if _, err := out.Write([]byte{1}); err != nil {
		return err
	}
	clock := s.Seconds
	commands := json.NewDecoder(os.Stdin)
	var previous [32]byte
	device := host.Window.GpuInstance.PrimaryDevice()
	for {
		var cmd StudioInput
		if err := commands.Decode(&cmd); err != nil {
			return err
		}
		if err := playUIInput(host, doc, cmd, w, h, &clock, nil); err != nil {
			return err
		}
		pixels, err := device.ScreenshotRGBA()
		if err != nil {
			return err
		}
		if len(pixels) != w*h*4 {
			return errors.New("incomplete playback frame")
		}
		sig := sha256.Sum256(pixels)
		f := UIPlayFrame{Changed: sig != previous, Width: w, Height: h, Seconds: clock, Paused: cmd.Pause}
		previous = sig
		mu.Lock()
		f.Actions, events = events, nil
		mu.Unlock()
		if cmd.Pause {
			f.Metrics = Args{}
		}
		trace := document.StyleInspector{}
		if cmd.Pause {
			trace = doc.NewStyleInspector()
		}
		for _, e := range doc.Elements {
			if e.UIPanel == nil {
				continue
			}
			path := e.Attribute("data-kui-path")
			if path == "" {
				continue
			}
			if e.UI == doc.FocusedUI() {
				f.Focus = path
			}
			if cmd.Pause {
				f.Metrics[path] = trace.Measure(e, w, h)
			}
		}
		buf, err := json.Marshal(f)
		if err != nil {
			return err
		}
		if err = binary.Write(out, binary.LittleEndian, uint32(len(buf))); err != nil {
			return err
		}
		if _, err = out.Write(buf); err != nil {
			return err
		}
		if f.Changed {
			if _, err = out.Write(pixels); err != nil {
				return err
			}
		}
	}
}

// Both the Studio play stream and private scenario replay drive one native
// update and presentation per recorded frame. Never use wall time for motion.
func playUIInput(host *engine.Host, doc *document.Document, cmd StudioInput, w, h int, clock *float64, profile *StudioProfile) error {
	dt := max(0, min(.25, cmd.Delta))
	if cmd.Pause {
		dt = 0
	}
	*clock += dt
	host.RunNextFrame(func() { applyStudioInput(host, doc, cmd, host.UIScale()) })
	presented := false
	host.RunAfterRender(func(*rendering.GPUDevice, engine.RenderFrame) { presented = true })
	var timer chrono.HighResolutionTimer
	if profile != nil {
		timer.Start()
	}
	host.Update(dt)
	var updateMS float64
	if profile != nil {
		updateMS = timer.Stop() * 1000
	}
	host.Render()
	if profile != nil {
		total := timer.Stop() * 1000
		profile.Frames++
		profile.UpdateMs += updateMS
		profile.FrameMs += total
		profile.PeakMs = max(profile.PeakMs, total)
	}
	extent := host.Window.GpuInstance.PrimaryDevice().LogicalDevice.SwapChain.Extent
	if !presented || host.Window.Width() != w || host.Window.Height() != h || int(extent.X()) != w || int(extent.Y()) != h {
		return fmt.Errorf("native playback failed to present %dx%d", w, h)
	}
	return nil
}
