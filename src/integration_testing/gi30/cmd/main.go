// Run the Vulkan renderer as an Activity child or export diagnostic PNGs.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"kaijuengine.com/integration_testing/gi30"
	"os"
	"path/filepath"
	"time"
	"unsafe"
)

func main() {
	out := flag.String("capture", "", "export PNGs")
	width := flag.Int("width", 320, "width")
	flag.Parse()
	w, h := *width, *width*5/8
	path := os.Getenv("GI30_GALLERY")
	if path == "" {
		path = "docs/examples/velvet/Content/models/Nocturne.glb"
	}
	timing := os.Getenv("GI30_TIMING") == "1"
	start := time.Now()
	err := gi30.Run(w, h, path, func(draw gi30.Draw) error {
		if *out != "" {
			if err := os.MkdirAll(*out, 0755); err != nil {
				return err
			}
			for _, s := range []struct {
				name string
				p    gi30.Pose
			}{
				{"gallery", gi30.Pose{}}, {"room", gi30.Pose{Scene: 1}}, {"shadow", gi30.Pose{Scene: 1, Mode: 1}}, {"inside", gi30.Pose{Scene: 2}}, {"door", gi30.Pose{Scene: 2, Distance: .5}}, {"street", gi30.Pose{Scene: 2, Distance: 2.35}}, {"turn", gi30.Pose{Scene: 2, Distance: 33}}, {"return", gi30.Pose{Scene: 2}},
			} {
				var img = image.NewRGBA(image.Rect(0, 0, w, h))
				t := time.Now()
				for i := 1; i <= 64; i++ {
					data, err := draw(s.p)
					if err != nil {
						return err
					}
					if i != 1 && i != 64 {
						continue
					}
					fmt.Fprintf(os.Stderr, "%s %d %s\n", s.name, i, time.Since(t))
					for k, x := range data {
						img.Pix[4*k], img.Pix[4*k+1], img.Pix[4*k+2], img.Pix[4*k+3] = byte(x>>16), byte(x>>8), byte(x), 255
					}
					f, err := os.Create(filepath.Join(*out, fmt.Sprintf("%s%d.png", s.name, i)))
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
			}
			return nil
		}
		in := bufio.NewReader(os.Stdin)
		for frame := 0; ; frame++ {
			var p gi30.Pose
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
			if frame == 0 {
				fmt.Fprintln(os.Stderr, "GI30 first", time.Since(start))
			}
			if timing {
				fmt.Fprintf(os.Stderr, "GI30 frame=%d scene=%d draw_us=%d pipe_us=%d\n", frame, p.Scene, elapsed.Microseconds(), (time.Since(before) - elapsed).Microseconds())
			}
		}
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
