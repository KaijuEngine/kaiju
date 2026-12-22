package integration_testing

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/automation/scripting"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/motion"
	"kaijuengine.com/engine/motion/motiondoc"
)

func init() { tests["motion-animation"] = integrationTestMotionAnimation }

// Load the same composition tables used by the MCP session tests. Only the
// source drawing is needed here: the test drives playback from Go.
func motionSource(name string) motiondoc.Document {
	data, err := os.ReadFile(filepath.Join("docs", "examples", "automation", "motion-"+name+".lua"))
	if err != nil {
		panic(err)
	}
	const bindings = `kaiju={motion={draw=function(d) drawing=d end, seek=function() end}}`
	src, _, err := scripting.Run(context.Background(), string(data)+"\nreturn drawing", bindings, nil)
	if err != nil {
		panic(err)
	}
	return motiondoc.Document(src.(map[string]any))
}

func motionExample(name string) *motion.Canvas {
	c, err := motionSource(name).Build()
	if err != nil {
		panic(err)
	}
	return c
}

// Compare CPU direct seeks against Vulkan playback. Revisit an earlier frame
// after the last pose to catch stale geometry, accumulated offsets and RNG state.
func integrationTestMotionAnimation(h *engine.Host) {
	time.AfterFunc(90*time.Second, func() { panic("motion animation timeout") })
	shots := []string{"title", "chart", "harmonics"}
	if video := os.Getenv("KAIJU_MOTION_VIDEO"); video != "" {
		// The recorder needs a fixed swapchain for the entire clip.
		h.RunAfterFrames(5, func() { recordMotionExamples(h, shots, video) })
		return
	}
	var start func()
	start = func() {
		if len(shots) == 0 {
			os.Exit(0)
		}
		w, height := h.Window.Width(), h.Window.Height()
		name := shots[0]
		shots = shots[1:]
		c := motionExample(name)
		c.SetAssets(h.AssetDatabase())
		p := c.Player()
		p.Play()
		var first []byte
		var next func(int)
		next = func(i int) {
			at := []float64{.625, 1.5, 2.5, .625}[i]
			if i == 3 {
				p.Seek(at)
			} else {
				for step := int((at - p.Time()) * 16); step > 0; step-- {
					p.Advance(1.0 / 16)
				}
			}
			if err := c.DrawAt(h, p.Time()); err != nil {
				panic(err)
			}
			h.RunAfterFrames(4, func() {
				gpu, err := captureScreenshotImage(h)
				if err != nil {
					panic(err)
				}
				if gpu.Bounds().Dx() != w || gpu.Bounds().Dy() != height {
					next(i)
					return
				}
				cpu, err := c.PreviewAt(context.Background(), w, height, at)
				if err != nil {
					panic(err)
				}
				file := fmt.Sprintf("motion-%s-%d.png", name, i)
				if err := writeScreenshotImage(gpu, filepath.Join(os.Getenv("KAIJU_MOTION_OUTPUT"), file)); err != nil {
					panic(err)
				}
				bad := 0
				for j := 0; j < len(cpu.Pix); j += 4 {
					for k := range 3 {
						d := int(cpu.Pix[j+k]) - int(gpu.Pix[j+k])
						if d > 12 || d < -12 {
							bad++
							break
						}
					}
				}
				fmt.Printf("%s at %.3fs: %d pixels differ by more than 12\n", file, at, bad)
				if bad > w*height/500 {
					panic("motion playback differs from direct seek")
				}
				if i == 0 {
					first = bytes.Clone(gpu.Pix)
				} else if bytes.Equal(first, gpu.Pix) != (i == 3) {
					panic("unexpected animation frame equality")
				}
				if i == 3 {
					c.Close()
					h.RunAfterFrames(3, start)
				} else {
					next(i + 1)
				}
			})
		}
		next(0)
	}
	h.RunAfterFrames(5, start)
}

// Render every intermediate pose with the existing integration recorder.
func recordMotionExamples(h *engine.Host, shots []string, video string) {
	const fps = 30
	rec, err := startVideoRecording(h, videoRecordingOptions{OutputPath: video, FPS: fps, FrameStride: 1})
	if err != nil {
		panic(err)
	}
	var c *motion.Canvas
	frame := 0
	h.AddAnimationUpdate(func(float64) {
		if c == nil || frame == int(c.Duration()*fps) {
			if c != nil {
				c.Close()
			}
			if len(shots) == 0 {
				if err := h.WaitForRenderThread(); err != nil {
					panic(err)
				}
				if err := rec.Stop(); err != nil {
					panic(err)
				}
				os.Exit(0)
			}
			c = motionExample(shots[0])
			shots = shots[1:]
			frame = 0
		}
		if err := c.DrawAt(h, float64(frame)/fps); err != nil {
			panic(err)
		}
		frame++
	})
}
