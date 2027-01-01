package ui_workspace

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"strconv"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/platform/hid"
)

type playback struct {
	cancel                    context.CancelFunc
	inputs                    chan automation.StudioInput
	results                   chan automation.UIPlayFrame
	waiting, pausing, pressed bool
	held                      [hid.KeyboardKeyMaximum]bool
	queue                     []automation.StudioInput
	elapsed                   float64
	last                      string
	action                    string
	pixels                    []byte
	view                      automation.StudioView
	recording                 []automation.StudioInput
}

func (w *UIWorkspace) stopPlayback() {
	if w.play.cancel != nil {
		w.play.cancel()
		w.play = playback{}
		w.playing = false
		w.modes()
	}
}
func (w *UIWorkspace) togglePlay() {
	if w.playing {
		w.play.pausing = true
		return
	}
	if w.shell.code {
		w.codeView(false)
		return
	}
	if w.busy() || w.shell.audition || w.texture == "" {
		w.status(w.Host.Messages.Label("editor.studio.renderTheDesignBeforePlaying", "Render the design before playing."))
		return
	}
	w.UiMan.Group.ClearFocus()
	if w.play.cancel == nil {
		compiled, err := w.syncSource()
		if err != nil {
			w.previewError(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		root := w.project().Files.Root.Name()
		seconds, _ := strconv.ParseFloat(w.input("seconds"), 64)
		dpr, _ := strconv.ParseFloat(w.input("dpr"), 64)
		view := automation.StudioView{Width: w.viewport[0], Height: w.viewport[1], Seconds: seconds, DPR: dpr, Backdrop: w.shell.backdrop}
		ctx, cancel := context.WithCancel(context.Background())
		input := make(chan automation.StudioInput, 1)
		output := make(chan automation.UIPlayFrame, 1)
		w.clearReport()
		w.sc.replay, w.sc.lastAction = nil, ""
		w.play = playback{cancel: cancel, inputs: input, results: output, view: view}
		go func() {
			err := view.Play(ctx, root, compiled.HTML, compiled.Actions, input, output)
			if err != nil && ctx.Err() == nil {
				select {
				case output <- automation.UIPlayFrame{Err: err}:
				case <-ctx.Done():
				}
			}
		}()
	} else {
		win := w.Host.Window
		w.play.resume(&win.Mouse, &win.Keyboard)
	}
	w.playing = true
	w.refreshCanvas()
	w.modes()
	w.status(w.Host.Messages.Label("editor.studio.playClickThePreviewOrUse", "Play    Click the preview or use Tab and Enter. F5 pauses."))
}

// A paused worker keeps native input state. Forward releases that happened
// while designing before any new input. Release outside the view to cancel
// a suspended press without activating the control under the pointer.
func (p *playback) resume(m *hid.Mouse, k *hid.Keyboard) {
	release := automation.StudioInput{X: -1, Y: -1}
	if p.pressed && !m.Held(hid.MouseButtonLeft) {
		release.Up = true
		p.pressed = false
	}
	for key, held := range p.held {
		if held && (!k.KeyHeld(key) || k.KeyDown(key)) {
			release.Releases = append(release.Releases, key)
			p.held[key] = false
		}
	}
	if release.Up || len(release.Releases) > 0 {
		p.queue = append(p.queue, release)
	}
}

func (p *playback) sample(m *hid.Mouse, k *hid.Keyboard, x, y float32, inside, typing bool) automation.StudioInput {
	input := automation.StudioInput{X: -1, Y: -1}
	if inside || p.pressed {
		input.X, input.Y = x, y
	}
	// Existing queued edges drain before the pause. New edges must not
	// affect the remembered state until playback resumes.
	if p.pausing {
		return input
	}
	if inside || p.pressed {
		input.Down = m.Pressed(hid.MouseButtonLeft)
		input.ScrollX, input.ScrollY = m.ScrollX, m.ScrollY
		if input.Down {
			p.pressed = true
		}
		if p.pressed && m.Released(hid.MouseButtonLeft) {
			input.Up = true
			p.pressed = false
		}
	}
	for key := 0; key < hid.KeyboardKeyMaximum; key++ {
		if key == hid.KeyboardKeyF5 {
			continue
		}
		if k.KeyDown(key) && !typing {
			input.Keys = append(input.Keys, key)
			p.held[key] = true
		}
		if p.held[key] && k.KeyUp(key) {
			input.Releases = append(input.Releases, key)
			p.held[key] = false
		}
	}
	return input
}

func (w *UIWorkspace) playbackInput() automation.StudioInput {
	win := w.Host.Window
	x, y, inside := w.canvasPoint()
	input := w.play.sample(&win.Mouse, &win.Keyboard, x, y, inside, w.typing())
	if w.play.pausing {
		return input
	}
	if g, ok := win.Navigation.Take(&w.play, inside); ok {
		input.ScrollX -= float32(g.Pan[0]) / 20
		input.ScrollY += float32(g.Pan[1]) / 20
	}
	g := &win.Gamepad
	if g.Available(0) {
		switch {
		case g.IsButtonDown(0, hid.GamepadButtonActionBottom):
			input.Navigate = "Enter"
		case g.IsButtonDown(0, hid.GamepadButtonActionRight):
			input.Navigate = "Escape"
		case g.IsButtonDown(0, hid.GamepadButtonLeft) || g.IsButtonDown(0, hid.GamepadButtonUp):
			input.Navigate = "Shift+Tab"
		case g.IsButtonDown(0, hid.GamepadButtonRight) || g.IsButtonDown(0, hid.GamepadButtonDown):
			input.Navigate = "Tab"
		}
	}
	return input
}

func (w *UIWorkspace) updatePlayback(dt float64) {
	p := &w.play
	select {
	case f := <-p.results:
		p.waiting = false
		if f.Err != nil {
			w.stopPlayback()
			w.shell.stale = true
			w.previewError(w.Host.Messages.Label("editor.studio.reportPlayStopped", "Play stopped.") + " " + studioDiagnostic(w.Host.Messages, f.Err.Error()))
			return
		}
		if f.Changed {
			p.pixels = f.Pixels
			if err := w.present(f.Pixels, f.Width, f.Height); err != nil {
				w.stopPlayback()
				w.previewError(studioDiagnostic(w.Host.Messages, err.Error()))
				return
			}
		}
		if len(f.Actions) > 0 {
			p.action = f.Actions[len(f.Actions)-1]
			p.last = w.Host.Messages.Label("editor.studio.reportAction", "Action") + "    " + p.action
		}
		if f.Paused {
			if len(p.pixels) == 4*f.Width*f.Height {
				var buf bytes.Buffer
				enc := png.Encoder{CompressionLevel: png.BestSpeed}
				if err := enc.Encode(&buf, &image.RGBA{Pix: p.pixels, Stride: 4 * f.Width, Rect: image.Rect(0, 0, f.Width, f.Height)}); err == nil {
					w.canvas.png = buf.Bytes()
				}
			}
			w.metrics = f.Metrics
			w.frameCanvas()
			w.playing = false
			p.pausing = false
			w.scenarioTarget()
			w.modes()
			w.refreshDesign()
			w.setInput("seconds", strconv.FormatFloat(f.Seconds, 'f', 3, 64))
			w.status(fmt.Sprintf("%s    %.2fs     %s", w.Host.Messages.Label("editor.studio.reportPaused", "Paused"), f.Seconds, p.last))
			return
		}
		if p.last != "" {
			w.status(p.last)
		} else if f.Focus != "" {
			w.status(w.Host.Messages.Label("editor.studio.reportPlay", "Play") + "    " + w.Host.Messages.Label("editor.studio.reportFocus", "Focus") + "    " + f.Focus)
		}
	default:
	}
	p.elapsed += dt
	input := w.playbackInput()
	edge := input.Down || input.Up || input.ScrollX != 0 || input.ScrollY != 0 || len(input.Keys)+len(input.Releases) > 0 || input.Navigate != ""
	if edge && !p.pausing {
		if len(p.queue) >= 128 {
			w.stopPlayback()
			w.status(w.Host.Messages.Label("editor.studio.playStoppedInputQueueIsFull", "Play stopped. Input queue is full."))
			return
		}
		p.queue = append(p.queue, input)
	}
	if p.waiting || p.elapsed < 1.0/60 && len(p.queue) == 0 && !p.pausing {
		return
	}
	if len(p.queue) > 0 {
		input, p.queue = p.queue[0], p.queue[1:]
	} else if p.pausing {
		input.Pause = true
	}
	input.Delta = min(.25, max(0, p.elapsed))
	p.elapsed = 0
	p.record(input)
	if len(p.recording) == automation.StudioRecordingLimit {
		w.status(w.Host.Messages.Label("editor.studio.recordingLimitReachedRenderToStart", "Recording limit reached. Render to start a new recording."))
	}
	p.inputs <- input
	p.waiting = true
}

// Preserve the initial clock and every frame actually sent to the worker,
// including idle animation frames and pause/resume boundaries. One excess
// entry signals overflow so Pin never saves a silently truncated replay.
func (p *playback) record(input automation.StudioInput) {
	if len(p.recording) <= automation.StudioRecordingLimit {
		p.recording = append(p.recording, input)
	}
}
