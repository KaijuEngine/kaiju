// Copyright (c) 2015-present Brent Farris. MIT License.
package gameplay

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/logging"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering"
)

// The mobile long-run build sets this with -X. Desktop uses a file path.
var Sustain string

// Installed only after validating a visible Gallery long-run request.
var sampleVisibleLong func(*sustainedTrial, *engine.Host)

// Fixed-size raw records avoid formatting during the measured route. GPU
// sequence is the latest completed sample and may repeat or skip. Only
// elapsed host intervals are paired. Do not infer scanout from these rows.
type sustainedTrial struct {
	file     *os.File
	out      *bufio.Writer
	clock    chrono.HighResolutionTimer
	duration time.Duration
	tick     int
	mobile   *mobileTrial
}

func startTrial(host *engine.Host, path string) *sustainedTrial {
	duration := 30 * time.Minute
	if s := os.Getenv("AFTERLIGHT_DURATION"); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			panic("invalid trial duration")
		}
		duration = d
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		panic(err)
	}
	host.Window.GpuInstance.PrimaryDevice().SetGPUTimingEnabled(true)
	return &sustainedTrial{file: f, out: bufio.NewWriterSize(f, 256*1024), duration: duration}
}

func (t *sustainedTrial) sample(host *engine.Host) {
	t.tick++
	if sampleVisibleLong != nil {
		if t.tick >= 361 {
			sampleVisibleLong(t, host)
		}
		return
	}
	if t.mobile != nil {
		if t.tick >= 361 {
			t.sampleMobile(host)
		}
		return
	}
	if t.tick < 361 || t.file == nil {
		return
	}
	if t.tick == 361 {
		fmt.Fprintf(os.Stderr, "start mode=%s route=%s size=%dx%d %s\n", Mode, Route, host.Window.Width(), host.Window.Height(), trialState(host))
		t.clock.Start()
	}
	at := t.clock.Elapsed()
	g := host.Window.GpuInstance.PrimaryDevice().GPUTiming()
	var row [40]byte
	for i, value := range [...]uint64{uint64(host.Frame()), uint64(at), g.Sequence, uint64(g.Duration), uint64(g.Dropped)} {
		binary.LittleEndian.PutUint64(row[i*8:], value)
	}
	if _, err := t.out.Write(row[:]); err != nil {
		panic(err)
	}
	if (t.tick-361)%360 != 0 {
		return
	}
	if (t.tick-361)%36000 == 0 || at >= t.duration {
		fmt.Fprintf(os.Stderr, "tick=%d ns=%d size=%dx%d %s\n", t.tick, at, host.Window.Width(), host.Window.Height(), trialState(host))
	}
	if at < t.duration {
		return
	}
	if err := t.out.Flush(); err != nil {
		panic(err)
	}
	if err := t.file.Close(); err != nil {
		panic(err)
	}
	t.file = nil
	host.Close()
}

// A batch holds one eighth of a lap. At 2400 base64 bytes the payload
// fits inside one Android log entry. Keep a final boundary sample so
// every interval in the last lap is available to the analyzer.
type mobileTrial struct {
	buf           [45 * 40]byte
	used, rows    int
	width, height int
	done          bool
}

func startMobileTrial(host *engine.Host) *sustainedTrial {
	host.Window.GpuInstance.PrimaryDevice().SetGPUTimingEnabled(true)
	return &sustainedTrial{mobile: &mobileTrial{}, duration: 30 * time.Minute}
}

func (m *mobileTrial) flush() {
	if m.used == 0 {
		return
	}
	data := m.buf[:m.used]
	logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_LONG rows %d %08x %s",
		m.rows, crc32.ChecksumIEEE(data), base64.StdEncoding.EncodeToString(data)))
	m.rows += m.used / 40
	m.used = 0
}

func (t *sustainedTrial) sampleMobile(host *engine.Host) {
	m := t.mobile
	if m.done {
		return
	}
	index := t.tick - 361
	w, h := host.Window.Width(), host.Window.Height()
	if index == 0 {
		m.width, m.height = w, h
		view, _ := host.RenderViews.Default()
		var rw, rh int
		host.RunOnRenderThread(func(g *rendering.GPUDevice) {
			rw, rh = g.SceneRasterSize(view)
		})
		logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_LONG start mode=%s route=%s size=%dx%d raster=%dx%d %s",
			Mode, Route, w, h, rw, rh, trialState(host)))
		t.clock.Start()
	}
	if w != m.width || h != m.height {
		logging.ExtPlatformLogInfo("AFTERLIGHT_LONG invalid resized")
		m.done = true
		host.Close()
		return
	}
	at := t.clock.Elapsed()
	g := host.Window.GpuInstance.PrimaryDevice().GPUTiming()
	row := m.buf[m.used : m.used+40]
	for i, value := range [...]uint64{uint64(host.Frame()), uint64(at), g.Sequence, uint64(g.Duration), uint64(g.Dropped)} {
		binary.LittleEndian.PutUint64(row[i*8:], value)
	}
	m.used += len(row)
	if m.used == len(m.buf) {
		m.flush()
	}
	if index%360 != 0 || index == 0 {
		return
	}
	state := trialState(host)
	if at < t.duration {
		return
	}
	m.flush()
	logging.ExtPlatformLogInfo(fmt.Sprintf("AFTERLIGHT_LONG done rows=%d ns=%d %s", m.rows, at, state))
	m.done = true
	host.Close()
}
