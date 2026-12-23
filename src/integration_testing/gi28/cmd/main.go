// Vulkan renderer front end for the Android demo. The activity supplies one
// camera and lamp request per frame and displays the resulting opaque pixels.
// The same executable can replay a fixed sequence on a desktop or via adb.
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

	demo "kaijuengine.com/integration_testing/gi28"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
)

type request struct {
	mode              int
	yaw, pitch, phase matrix.Float
	bounces           int
}

func main() {
	dir := flag.String("capture", "", "write a deterministic set of images here and exit")
	flag.Parse()
	if err := run(*dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(dir string) error {
	start := time.Now()
	tris := demo.Room()
	const n, w, h = demo.Subdivisions, demo.Width, demo.Height
	solver, err := gi.New(tris, n, demo.Directions)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "GI28 triangles=%d solver=%d raster=%d build=%v\n", len(tris), solver.Bytes(), raster.Bytes(len(tris), n, w, h), time.Since(start))
	return raster.Run(tris, n, w, h, func(draw func(raster.Camera, []gi.Sample, int) ([]uint32, error)) error {
		frame := func(r request) ([]uint32, time.Duration, error) {
			eye, target := demo.Camera(r.yaw, r.pitch)
			if r.mode == 1 {
				r.bounces = 0
			}
			t := time.Now()
			sites := solver.Update(demo.Lamp(r.phase), r.bounces)
			if r.mode != 1 {
				sites = solver.Filtered()
			}
			solve := time.Since(t)
			pixels, err := draw(raster.Camera{Eye: eye, Target: target, FovY: demo.FovY}, sites, r.mode)
			return pixels, solve, err
		}
		if dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return err
			}
			for _, p := range []struct {
				name string
				r    request
			}{
				{"direct", request{mode: 1}}, {"indirect", request{mode: 2, bounces: 3}}, {"combined", request{bounces: 3}}, {"cut", request{yaw: 34, bounces: 3}}, {"move", request{phase: 2.2, bounces: 3}}, {"first", request{bounces: 1}},
			} {
				if _, _, err := frame(p.r); err != nil {
					return err
				}
				pixels, _, err := frame(p.r)
				if err != nil {
					return err
				}
				img := image.NewRGBA(image.Rect(0, 0, w, h))
				for i, p := range pixels {
					off := i * 4
					img.Pix[off] = byte(p >> 16)
					img.Pix[off+1] = byte(p >> 8)
					img.Pix[off+2] = byte(p)
					img.Pix[off+3] = 255
				}
				f, err := os.Create(filepath.Join(dir, p.name+".png"))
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
		timing := os.Getenv("GI28_TIMING") == "1"
		for i := 0; ; i++ {
			var r request
			if _, err := fmt.Fscanln(input, &r.mode, &r.yaw, &r.pitch, &r.phase, &r.bounces); err != nil {
				if err == io.EOF {
					return nil
				}
				return err
			}
			t := time.Now()
			pixels, solve, err := frame(r)
			if err != nil {
				return err
			}
			gpu := time.Since(t) - solve
			// Windows and Android targets are little endian. Finish the copy before
			// the next submission can overwrite the mapped buffer.
			if _, err := os.Stdout.Write(unsafe.Slice((*byte)(unsafe.Pointer(&pixels[0])), 4*len(pixels))); err != nil {
				return err
			}
			if i == 0 {
				fmt.Fprintf(os.Stderr, "GI28 first_response=%v\n", time.Since(start))
			}
			if timing && i < 760 {
				fmt.Fprintf(os.Stderr, "GI28 frame=%d mode=%d bounces=%d solve_us=%d vulkan_us=%d pipe_us=%d\n", i, r.mode, r.bounces, solve.Microseconds(), gpu.Microseconds(), (time.Since(t) - solve - gpu).Microseconds())
			}
		}
	})
}
