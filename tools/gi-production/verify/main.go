// Copyright (c) 2015-present Brent Farris. MIT License.

// Command verify checks saved Afterlight PNGs without loading the renderer.
// Run via verify.py to supply geometry from the authored gallery.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
)

const (
	width  = 1280
	height = 720
	border = 5
)

var (
	baseline           = flag.String("baseline", "", "original and disabled captures")
	final              = flag.String("final", "", "exact, shared and control captures")
	candidate          = flag.String("candidate", "", "optional lattice captures")
	temporalOnly       = flag.Bool("temporal-only", false, "only inspect EastPier motion")
	tour               = flag.Bool("tour", false, "check the full indirect blackout")
	focal              = height / (2 * math.Tan(math.Pi/6))
	sinPitch, cosPitch = math.Sincos(-8 * math.Pi / 180)
)

type vector [3]float64
type part struct {
	Name         string
	Center, Size vector
}

func require(ok bool, format string, args ...any) {
	if !ok {
		log.Fatalf(format, args...)
	}
}

func read(dir, run string, frame int) *image.NRGBA {
	path := filepath.Join(dir, run, fmt.Sprintf("%03d.png", frame))
	f, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		log.Fatal(path, err)
	}
	require(src.Bounds() == image.Rect(0, 0, width, height), "%s has unexpected bounds %v", path, src.Bounds())
	if out, ok := src.(*image.NRGBA); ok {
		return out
	}
	out := image.NewNRGBA(src.Bounds())
	draw.Draw(out, out.Rect, src, image.Point{}, draw.Src)
	return out
}

// The inspected camera poses all have zero yaw. Frame n is tick n-1.
func eye(frame int) vector {
	angle := float64(frame-1) * math.Pi / 180
	return vector{.8 * math.Sin(angle), 1.55, 3.5 - .8*(1-math.Cos(angle))}
}

func project(e, point vector) (float64, float64) {
	x, y, z := point[0]-e[0], point[1]-e[1], point[2]-e[2]
	depth := sinPitch*y - cosPitch*z
	return width/2 + focal*x/depth, height/2 - focal*(cosPitch*y+sinPitch*z)/depth
}

type box struct{ lo, hi vector }

// Ray-box intersection in camera depth units. Half-pixel sample positions
// avoid zero direction components at the two vertical and horizontal axes.
func closest(boxes []box, e vector, x, y int) int {
	u, v := (float64(x)+.5-width/2)/focal, (height/2-float64(y)-.5)/focal
	inv := vector{1 / u, 1 / (cosPitch*v + sinPitch), 1 / (sinPitch*v - cosPitch)}
	best, id := 40., -1
	for i, b := range boxes {
		near, far := .05, best
		for k := range 3 {
			l, r := (b.lo[k]-e[k])*inv[k], (b.hi[k]-e[k])*inv[k]
			near = max(near, min(l, r))
			far = min(far, max(l, r))
			if near > far {
				break
			}
		}
		if near <= far && near < best {
			best, id = near, i
		}
	}
	return id
}

// Retain pixels only where the whole 11 by 11 neighborhood belongs to the
// same object. Reuse the sealed mask for the unchanged Control in both arms.
func masks(parts []part, e vector) map[string][]int {
	boxes := make([]box, len(parts))
	for i, p := range parts {
		for k, v := range p.Center {
			boxes[i].lo[k] = v - p.Size[k]/2
			boxes[i].hi[k] = v + p.Size[k]/2
		}
	}
	ids := make([]int, width*height)
	for i := range ids {
		ids[i] = closest(boxes, e, i%width, i/width)
	}
	out := make(map[string][]int)
	for y := border; y < height-border; y++ {
	pixel:
		for x := border; x < width-border; x++ {
			p := y*width + x
			id := ids[p]
			if id < 0 {
				continue
			}
			for dy := -border; dy <= border; dy++ {
				for dx := -border; dx <= border; dx++ {
					if ids[p+dy*width+dx] != id {
						continue pixel
					}
				}
			}
			name := parts[id].Name
			out[name] = append(out[name], p)
		}
	}
	return out
}

func step(a, b []byte) int {
	d := 0
	for k := range 3 {
		d = max(d, int(a[k])-int(b[k]), int(b[k])-int(a[k]))
	}
	return d
}

type stats struct {
	mean                              vector
	changed, aboveOne, alpha, maximum int
}

func compare(label string, a, b *image.NRGBA, mask []int) stats {
	n := len(mask)
	if mask == nil {
		n = width * height
	}
	require(n > 0, "empty mask for %s", label)
	var s stats
	for i := range n {
		p := i
		if mask != nil {
			p = mask[i]
		}
		x, y := a.Pix[p*4:], b.Pix[p*4:]
		for k := range 3 {
			s.mean[k] += float64(y[k]) - float64(x[k])
		}
		d := step(x, y)
		if d > 0 {
			s.changed++
		}
		if d > 1 {
			s.aboveOne++
		}
		if x[3] != y[3] {
			s.alpha++
		}
		s.maximum = max(s.maximum, d)
	}
	for k := range 3 {
		s.mean[k] /= float64(n)
	}
	fmt.Printf("%s n=%d changed=%d alpha=%d above1=%.2f%% max=%d meanRGB=%6.2f\n", label, n, s.changed, s.alpha, 100*float64(s.aboveOne)/float64(n), s.maximum, s.mean)
	return s
}

func positive(s stats, n int) {
	require(s.mean[0] > 2 && 10*s.aboveOne > n, "missing positive red response")
}

func identical(s stats) {
	require(s.changed == 0 && s.alpha == 0, "unexpected RGB or alpha change")
}

func controls(parts []part) {
	idle := masks(parts, eye(1))
	vault := masks(parts, vector{5.7, 1.55, 2.6})
	returned := masks(parts, eye(310))
	for _, m := range []map[string][]int{idle, returned} {
		for _, id := range []string{"Plinth", "Monolith", "FootLeft", "FootRight"} {
			require(len(m[id]) > 0, "missing interior for %s", id)
		}
	}
	control := vault["Control"]
	require(len(control) > 0, "Control is absent")
	off := read(*baseline, "idle-off", 12)
	identical(compare("original to off", read(*baseline, "idle-original", 12), off, nil))
	zero := image.NewNRGBA(off.Bounds())
	for i := 3; i < len(zero.Pix); i += 4 {
		zero.Pix[i] = 255
	}
	vaultOff := read(*final, "checked-vault-off-off", 12)
	for _, mode := range []string{"indirect", "shared-indirect"} {
		sealed := read(*final, "vault-"+mode, 12)
		open := read(*final, "checked-vault-open-"+mode, 12)
		black := read(*final, "checked-idle-black-"+mode, 12)
		red := read(*final, "idle-"+mode, 12)
		closed := compare(mode+" sealed Control", zero, sealed, control)
		require(closed.maximum <= 1, "sealed receiver above black tolerance")
		positive(compare(mode+" opening Control", sealed, open, control), len(control))
		positive(compare(mode+" hidden donor Plinth", black, red, idle["Plinth"]), len(idle["Plinth"]))
		for _, id := range []string{"Monolith", "FootLeft", "FootRight"} {
			identical(compare(mode+" hidden donor "+id, black, red, idle[id]))
		}
		count := 0
		for i := 0; i < len(sealed.Pix); i += 4 {
			if step(sealed.Pix[i:], zero.Pix[i:]) <= 1 {
				continue
			}
			require(step(sealed.Pix[i:], vaultOff.Pix[i:]) == 0, "unexplained sealed residual at %d,%d", i/4%width, i/4/width)
			count++
		}
		fmt.Printf("%s sealed pixels above 1 also present when disabled=%d\n", mode, count)
	}
	checkFrame := func(frame int, a, b *image.NRGBA, m map[string][]int) {
		for _, id := range []string{"Plinth", "Monolith", "FootLeft", "FootRight"} {
			s := compare(fmt.Sprintf("off to shared frame %d %s", frame, id), a, b, m[id])
			if id == "Plinth" {
				positive(s, len(m[id]))
			} else {
				identical(s)
			}
		}
	}
	checkFrame(12, off, read(*final, "idle-shared", 12), idle)
	checkFrame(310, read(*baseline, "tour-off", 310), read(*final, "tour-shared", 310), returned)
}

func blackout() {
	for frame := 325; frame <= 360; frame++ {
		im := read(*final, "tour-shared-indirect", frame)
		for i := 0; i < len(im.Pix); i += 4 {
			if max(im.Pix[i], im.Pix[i+1], im.Pix[i+2]) > 1 {
				log.Fatalf("blackout residual at frame %d (%d,%d)", frame, i/4%width, i/4/width)
			}
		}
	}
	fmt.Println("Shared indirect blackout RGB <= 1 on frames 325–360")
}

func summarize(d []int) string {
	sort.Ints(d)
	return fmt.Sprintf("n=%d p95=%d max=%d", len(d), d[(95*len(d)-1)/100], d[len(d)-1])
}

// Inspect the projected diagonal of each positive-Z face. Skip silhouettes,
// occluders and the floor texture using the original fixed idle row ranges.
func seams(parts []part) {
	bands := map[string][2]int{"WestPier": {18, 255}, "EastPier": {30, 350}, "Plinth": {406, 525}}
	e := eye(1)
	for _, mode := range []string{"off", "live", "indirect", "shared", "shared-indirect"} {
		dir := *final
		if mode == "off" {
			dir = *baseline
		}
		im := read(dir, "idle-"+mode, 12)
		n := 0
		for _, p := range parts {
			band, ok := bands[p.Name]
			if !ok {
				continue
			}
			n++
			var edge, control []int
			for y := band[0]; y < band[1]; y++ {
				v := (height/2 - float64(y) - .5) / focal
				z := p.Center[2] + p.Size[2]/2
				depth := (e[2] - z) / (cosPitch - v*sinPitch)
				wy := e[1] + depth*(sinPitch+cosPitch*v)
				wx := p.Center[0] + p.Size[0]*(wy-p.Center[1])/p.Size[1]
				x := int(math.Round(width/2 + focal*wx/depth))
				local := func(x int) int {
					d := 0
					for dx := -1; dx <= 1; dx++ {
						i := 4 * (y*width + x + dx)
						d = max(d, step(im.Pix[i-4:], im.Pix[i:]))
					}
					return d
				}
				edge = append(edge, local(x))
				control = append(control, local(x-8))
			}
			fmt.Printf("%s %s diagonal %s offset %s\n", mode, p.Name, summarize(edge), summarize(control))
		}
		require(n == len(bands), "missing seam geometry")
	}
}

// Measure one known failure independently of the aggregate donor error.
// The upper EastPier remains in view at both frames, with no intervening mesh.
func temporal(dir, run string) {
	type sample struct {
		im  *image.NRGBA
		pos vector
	}
	frames := [2]sample{}
	for i := range frames {
		frame := 101 + i
		im, e := read(dir, run, frame), eye(frame)
		frames[i] = sample{im, e}
		u, v := project(e, vector{2.5, 2.7, -2.325})
		x, y := int(u), int(v)
		var mean vector
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				for k := range 3 {
					mean[k] += float64(im.Pix[4*((y+dy)*width+x+dx)+k]) / 9
				}
			}
		}
		fmt.Printf("%s %d EastPier (%d,%d) meanRGB=%6.2f\n", run, frame, x, y, mean)
	}
	var changes []int
	for j := range 200 {
	point:
		for i := range 250 {
			p := vector{1.35 + float64(i)*.01, 2 + float64(j)*.009, -2.325}
			var colors [2][]byte
			for k, f := range frames {
				x, y := project(f.pos, p)
				if x < 2 || x >= width-2 || y < 2 || y >= height-2 {
					continue point
				}
				colors[k] = f.im.Pix[4*(int(y)*width+int(x)):]
			}
			changes = append(changes, step(colors[0], colors[1]))
		}
	}
	fmt.Printf("%s EastPier absolute RGB step %s\n", run, summarize(changes))
}

var adaptiveVerifier func([]part)

func main() {
	adaptive := flag.Bool("adaptive", false, "compare saved adaptive vertex captures")
	flag.Parse()
	log.SetFlags(0)
	var parts []part
	if err := json.NewDecoder(os.Stdin).Decode(&parts); err != nil {
		log.Fatal(err)
	}
	if *adaptive {
		require(adaptiveVerifier != nil, "include adaptive.go to verify adaptive captures")
		adaptiveVerifier(parts)
		return
	}
	if *candidate != "" {
		compareReceivers(parts)
		return
	}
	if !*temporalOnly {
		controls(parts)
		seams(parts)
	}
	if *tour {
		blackout()
	}
	temporal(*baseline, "tour-off")
	for _, run := range []string{"replay-live", "replay-indirect", "tour-shared", "tour-shared-indirect"} {
		temporal(*final, run)
	}
}

func compareReceivers(parts []part) {
	original := read(*baseline, "idle-original", 12)
	for _, method := range []string{"spatial", "lattice"} {
		identical(compare("off "+method, original, read(*candidate, "idle-off-"+method, 12), nil))
	}
	for _, mode := range []string{"lookup", "shared", "shared-indirect"} {
		a := read(*candidate, "idle-"+mode+"-spatial", 12)
		b := read(*candidate, "idle-"+mode+"-lattice", 12)
		compare(mode, a, b, nil)
	}
	temporal(*candidate, "tour-shared")
	temporal(*candidate, "tour-shared-indirect")
	vault := read(*candidate, "vault-shared-indirect", 12)
	inside := masks(parts, vector{5.7, 1.55, 2.6})["Control"]
	for _, p := range inside {
		require(step(vault.Pix[4*p:], []byte{0, 0, 0}) <= 1, "sealed leak at %d", p)
	}
	require(len(inside) > 0, "empty sealed mask")
	fmt.Println("sealed interior", len(inside))
	var above, maximum, total, samples int
	for frame := 10; frame <= 372; frame++ {
		a, b := read(*final, "tour-shared", frame), read(*candidate, "tour-shared", frame)
		for p := range width * height {
			d := step(a.Pix[p*4:], b.Pix[p*4:])
			maximum = max(maximum, d)
			if d > 1 {
				above++
			}
			total += d
			samples++
		}
		if frame == 101 || frame == 325 || frame == 361 {
			compare(fmt.Sprintf("frame %d", frame), a, b, nil)
		}
	}
	fmt.Printf("all tour pixels %d mean max-channel difference %.6f above1 %d max %d\n", samples, float64(total)/float64(samples), above, maximum)
}
