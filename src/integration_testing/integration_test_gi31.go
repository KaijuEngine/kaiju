//go:build debug && editor && !F64

package integration_testing

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/integration_testing/gi31"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
)

func init() { tests["gi31"] = func(host *engine.Host) { startTraceDemo(host, "31", gi31.Run) } }

// Log individual intervals with bounded memory. The preceding update owns
// the time until this callback, including scheduling and native presentation.
func sustain31(host *engine.Host, dir string, update func(gi31.Pose) frame30) {
	seconds, err := strconv.Atoi(os.Getenv("GI31_SECONDS"))
	meshMust(err)
	if seconds <= 0 || seconds > 3600 {
		panic("invalid duration")
	}
	meshMust(os.MkdirAll(dir, 0755))
	f, err := os.Create(filepath.Join(dir, "sustain.csv"))
	meshMust(err)
	out := bufio.NewWriter(f)
	fmt.Fprintln(out, "index,elapsed_us,frame_us,draw_us,upload_us,heap_bytes,allocs")
	host.OnClose.Add(func() { meshMust(out.Flush()); meshMust(f.Close()) })
	host.SetFrameRateLimit(0)
	var clock chrono.HighResolutionTimer
	var prev, checkpoint time.Duration
	var stats runtime.MemStats
	var last frame30
	index := -32
	host.Updater.AddUpdate(func(float64) {
		if index < 0 {
			k := matrix.Float(index + 32)
			update(gi31.Pose{Scene: 2, Distance: k * .05, Phase: k * .04, Reset: index == -32})
			index++
			return
		}
		if index == 0 {
			runtime.ReadMemStats(&stats)
			clock.Start()
			fmt.Println("GI31 sustain start", time.Now().UTC())
		}
		now := clock.Elapsed()
		if index > 0 {
			fmt.Fprintf(out, "%d,%d,%d,%d,%d,%d,%d\n", index, now.Microseconds(), (now - prev).Microseconds(), last.draw.Microseconds(), last.upload.Microseconds(), stats.HeapAlloc, stats.Mallocs)
			if now-checkpoint >= 10*time.Second {
				runtime.ReadMemStats(&stats)
				checkpoint = now
				meshMust(out.Flush())
			}
			if now >= time.Duration(seconds)*time.Second {
				meshMust(out.Flush())
				fmt.Println("GI31 sustain complete", index, now, time.Now().UTC())
				host.Close()
				return
			}
		}
		prev = now
		t := now.Seconds()
		d := math.Mod(1.6+t, 1114)
		last = update(gi31.Pose{Scene: 2, Distance: matrix.Float(min(d, 1114-d)), Phase: matrix.Float(math.Mod(1.28+.8*t, 2*math.Pi))})
		index++
	})
}
