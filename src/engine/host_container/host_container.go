/******************************************************************************/
/* host_container.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package host_container

import (
	"log/slog"
	"runtime"
	"runtime/trace"
	"strconv"
	"sync"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/crashreport"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/platform/profiler/tracing"
)

type Container struct {
	Host         *engine.Host
	runMutex     sync.Mutex
	runID        engine.UpdateId
	runFunctions []func()
	// PrepLock receives one value after the first frame. It closes without
	// a value if startup fails.
	PrepLock chan struct{}
}

// RunFunction queues f for a gameplay update. Register a single callback
// only while there is work to do. An idle registration could turn a lone
// gameplay update into a parallel batch every frame.
func (c *Container) RunFunction(f func()) {
	c.runMutex.Lock()
	defer c.runMutex.Unlock()
	c.runFunctions = append(c.runFunctions, f)
	if !c.runID.IsValid() {
		c.runID = c.Host.Updater.AddUpdate(c.runQueued)
	}
}

func (c *Container) runQueued(float64) {
	defer tracing.NewRegion("engine.Host.runFunctions").End()
	c.runMutex.Lock()
	c.Host.Updater.RemoveUpdate(&c.runID)
	batch := c.runFunctions
	c.runFunctions = nil
	c.runMutex.Unlock()
	// Callbacks can enqueue more work for the following update.
	for _, f := range batch {
		f()
	}
}

func (c *Container) Run(width, height, x, y int, platformState any) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(c.PrepLock)
	if err := c.Host.Initialize(width, height, x, y, platformState); err != nil {
		slog.Error("Failed to initialize the host", "error", err)
		c.Host.Close()
		return err
	}
	useRenderThread := engine.LaunchParams.RenderThread && runtime.GOOS == "windows"
	if useRenderThread {
		if err := c.Host.StartRenderThread(); err != nil {
			slog.Error("Failed to initialize the render thread", "error", err)
			c.Host.Close()
			return err
		}
	} else {
		if engine.LaunchParams.RenderThread {
			slog.Warn("render thread is not supported on this platform, using same-thread rendering")
		}
		if err := c.Host.InitializeRenderer(); err != nil {
			slog.Error("Failed to initialize the renderer", "error", err)
			c.Host.Close()
			return err
		}
	}
	if err := c.Host.InitializeAudio(); err != nil {
		slog.Error("Failed to initialize audio", "error", err)
		//return err
	}
	var frames platformFrames
	frames.init(c.Host)
	defer frames.close()
	clock := chrono.HighResolutionTimer{}
	clock.Start()
	// Do one clean update and render before opening the prep lock
	c.Host.Update(0)
	if useRenderThread {
		if err := c.Host.RenderThreadProcessPending(); err != nil {
			slog.Error("Failed to prepare first render-thread frame", "error", err)
			c.Host.Close()
			return err
		}
		frame := c.Host.CaptureRenderFrame()
		if err := c.Host.SubmitRenderFrameAndWait(frame); err != nil {
			slog.Error("Failed to render first frame", "error", err)
			c.Host.Close()
			return err
		}
	} else {
		c.Host.Render()
	}
	c.PrepLock <- struct{}{}
	for !c.Host.Closing {
		name := "Frame"
		if trace.IsEnabled() {
			name = "Frame: " + strconv.FormatUint(c.Host.Frame(), 10)
		}
		r := tracing.NewRegion(name)
		c.Host.WaitForFrameRate()
		deltaTime := frames.next(&clock)
		clock.Start()
		c.Host.Update(deltaTime)
		if !c.Host.Closing {
			if useRenderThread {
				if err := c.Host.RenderThreadNextFrame(); err != nil {
					slog.Error("Failed to submit render-thread frame", "error", err)
					crashreport.Failure("Render thread failed")
					c.Host.Close()
				}
			} else {
				c.Host.Render()
			}
		}
		r.End()
	}
	c.Host.Teardown()
	return nil
}

func New(name string, logStream *logging.LogStream, adb assets.Database) *Container {
	defer tracing.NewRegion("host_container.New").End()
	host := engine.NewHost(name, logStream, adb)
	return &Container{
		Host:     host,
		PrepLock: make(chan struct{}, 1),
	}
}

func (c *Container) Close() {
	defer tracing.NewRegion("Container.Close").End()
	c.Host.Close()
}
