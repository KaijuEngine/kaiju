package automation

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/engine/ui/kui"
)

func TestUIPlayInputs(t *testing.T) {
	for _, step := range []Args{{"op": "click"}, {"op": "click", "x": 100, "y": 0}, {"op": "wait", "seconds": 5}, {"op": "not-a-key"}} {
		seq := studioSequence{Width: 100, Height: 100}
		if err := materialDecode(Args{"steps": []Args{step}}, &seq); err != nil {
			t.Fatal(err)
		}
		if _, err := seq.inputs(); err == nil {
			t.Fatal("accepted", step)
		}
	}
}

func TestUIRenderPlaySession(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	_, project := contentProject(t)
	h := Session("headless", project, Permissions{}).Handler()
	example, err := os.ReadFile("../../../docs/examples/automation/ui_design.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, h, string(example))
	run(t, h, `local ui=kaiju.ui
	local d=ui.resume()
	assert(d.revision==ui.inspect().revision)
	assert(ui.source():find("max%-width"))`)
}

func TestUIRenderPlayback(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	root, _ := contentProject(t)
	result, err := kui.Compile(`<kui version="1"><action name="buy"/><style>
    body {margin:0; --gap:8px}
    .test {display:block; width:140px; height:64px; padding:var(--gap); background-color:#872521;}
    .test:hover {background-color:#00994a;}
    </style><body key="root"><button key="buy" class="test" onclick="buy">Buy</button></body></kui>`, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	input := make(chan StudioInput, 1)
	frames := make(chan UIPlayFrame, 1)
	done := make(chan error, 1)
	view := StudioView{Width: 320, Height: 180, DPR: 1.5}
	go func() { done <- view.Play(ctx, root, result.HTML, result.Actions, input, frames) }()
	var events []string
	step := func(cmd StudioInput) UIPlayFrame {
		t.Helper()
		cmd.Delta = 1.0 / 60
		input <- cmd
		select {
		case f := <-frames:
			events = append(events, f.Actions...)
			return f
		case err := <-done:
			t.Fatal(err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return UIPlayFrame{}
	}
	first := step(StudioInput{X: -1, Y: -1})
	if len(first.Pixels) != 480*270*4 {
		t.Fatal("empty play frame")
	}
	step(StudioInput{X: 120, Y: 30})
	step(StudioInput{X: 120, Y: 30, Down: true})
	step(StudioInput{X: 120, Y: 30, Up: true})
	step(StudioInput{X: 120, Y: 30})
	pause := step(StudioInput{X: 120, Y: 30, Pause: true})
	if !pause.Paused || pause.Focus != "root/buy" || !slices.Equal(events, []string{"buy  /  root/buy"}) {
		t.Fatalf("focus %q, callbacks %v", pause.Focus, events)
	}
	button := pause.Metrics["root/buy"].(Args)
	rules := button["declarations"].(Args)
	bg := rules["background-color"].(Args)
	if bg["selector"] != ".test:hover" || bg["value"] != "#00994a" {
		t.Fatal(bg)
	}
	if pad := rules["padding"].(Args); pad["resolved"] != "8px" || pad["value"] != "var(--gap)" {
		t.Fatal(pad)
	}
	if next := step(StudioInput{X: -1, Y: -1}); next.Seconds <= pause.Seconds || next.Focus != pause.Focus {
		t.Fatal("playback state lost")
	}
}
