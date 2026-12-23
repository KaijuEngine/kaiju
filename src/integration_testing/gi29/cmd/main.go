// The Android activity sends one ASCII pose and consumes one ARGB Vulkan frame.
// Run with -capture to exercise the same path and save the diagnostic views.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	demo "kaijuengine.com/integration_testing/gi29"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
)

func main() {
	dir := flag.String("capture", "", "directory to save the diagnostic views")
	flag.Parse()
	if err := run(*dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(dir string) error {
	start := time.Now()
	w, err := demo.NewWorld()
	if err != nil {
		return err
	}
	const n, width, height = demo.N, demo.Width, demo.Height
	fmt.Fprintf(os.Stderr, "GI29 triangles=%d solver=%d raster=%d build=%s\n", len(w.Triangles), w.Solver.Bytes(), raster.DynamicBytes(len(w.Triangles), n, width, height), time.Since(start))
	return raster.RunDynamic(w.Triangles, n, width, height, func(draw func(raster.Camera, []gi.Triangle, []gi.Sample, int) ([]uint32, error)) error {
		frame := func(p demo.Pose) ([]uint32, time.Duration, error) {
			eye, target := p.Camera()
			t := time.Now()
			samples, _, err := w.Step(p)
			if err != nil {
				return nil, 0, err
			}
			solver := time.Since(t)
			pixels, err := draw(raster.Camera{Eye: eye, Target: target, FovY: demo.FovY}, w.Triangles, samples, p.Mode)
			return pixels, solver, err
		}
		if dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return err
			}
			for _, shot := range demo.Shots() {
				if _, _, err := frame(shot.Pose); err != nil {
					return err
				}
				pixels, _, err := frame(shot.Pose)
				if err != nil {
					return err
				}
				img := image.NewRGBA(image.Rect(0, 0, width, height))
				for i, c := range pixels {
					j := i * 4
					img.Pix[j], img.Pix[j+1], img.Pix[j+2], img.Pix[j+3] = byte(c>>16), byte(c>>8), byte(c), 255
				}
				f, err := os.Create(filepath.Join(dir, shot.Name+".png"))
				if err != nil {
					return err
				}
				err = png.Encode(f, img)
				closeErr := f.Close()
				if err != nil {
					return err
				}
				if closeErr != nil {
					return closeErr
				}
			}
			return nil
		}
		input := bufio.NewReader(os.Stdin)
		timing := os.Getenv("GI29_TIMING") == "1"
		for i := 0; ; i++ {
			var p demo.Pose
			if _, err := fmt.Fscanln(input, &p.Mode, &p.Yaw, &p.Pitch, &p.Phase, &p.Flags, &p.Bounces); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
			t := time.Now()
			pixels, solve, err := frame(p)
			if err != nil {
				return err
			}
			gpu := time.Since(t) - solve
			// Android ARM64 is little endian. Complete the synchronous write before
			// the next submission can replace the frame.
			if _, err = os.Stdout.Write(unsafe.Slice((*byte)(unsafe.Pointer(&pixels[0])), 4*len(pixels))); err != nil {
				return err
			}
			if i == 0 {
				fmt.Fprintf(os.Stderr, "GI29 first_response=%s\n", time.Since(start))
			}
			if timing && i < len(demo.Blocks)*(demo.Warm+demo.Frames) {
				fmt.Fprintf(os.Stderr, "GI29 frame=%d flags=%d solve_us=%d vulkan_us=%d pipe_us=%d links=%d bytes=%d\n", i, p.Flags, solve.Microseconds(), gpu.Microseconds(), (time.Since(t) - solve - gpu).Microseconds(), w.Solver.Repaired(), w.Solver.Bytes())
			}
		}
	})
}
