// Run the Vulkan renderer as an Activity child or stream packed pixels on stdout.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"
	"unsafe"

	"kaijuengine.com/integration_testing/gi31"
)

func main() {
	width := flag.Int("width", 320, "width")
	flag.Parse()
	w, h := *width, *width*5/8
	path := os.Getenv("GI31_GALLERY")
	if path == "" {
		path = "docs/examples/velvet/Content/models/Nocturne.glb"
	}
	timing := os.Getenv("GI31_TIMING") == "1"
	start := time.Now()
	err := gi31.Run(w, h, path, func(draw gi31.Draw) error {
		sustain := os.Getenv("GI31_SUSTAIN") == "1"
		last := time.Now()
		var draws, pipe time.Duration
		var count int
		in := bufio.NewReader(os.Stdin)
		for frame := 0; ; frame++ {
			var p gi31.Pose
			var reset int
			if _, err := fmt.Fscanln(in, &p.Scene, &p.Mode, &p.Distance, &p.Phase, &p.Yaw, &reset); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
			p.Reset = reset != 0
			before := time.Now()
			pixels, err := draw(p)
			if err != nil {
				return err
			}
			elapsed := time.Since(before)
			if _, err = os.Stdout.Write(unsafe.Slice((*byte)(unsafe.Pointer(&pixels[0])), len(pixels)*4)); err != nil {
				return err
			}
			if sustain {
				draws += elapsed
				pipe += time.Since(before) - elapsed
				count++
				if time.Since(last) >= 10*time.Second {
					var stats runtime.MemStats
					runtime.ReadMemStats(&stats)
					fmt.Fprintf(os.Stderr, "GI31 child count=%d draw_us=%d pipe_us=%d heap_bytes=%d allocs=%d\n", count, draws.Microseconds(), pipe.Microseconds(), stats.HeapAlloc, stats.Mallocs)
					count = 0
					draws = 0
					pipe = 0
					last = time.Now()
				}
			}
			if frame == 0 {
				fmt.Fprintln(os.Stderr, "GI31 first", time.Since(start))
			}
			if timing {
				fmt.Fprintf(os.Stderr, "GI31 frame=%d scene=%d draw_us=%d pipe_us=%d\n", frame, p.Scene, elapsed.Microseconds(), (time.Since(before) - elapsed).Microseconds())
			}
		}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
