// Bake four local light fields for the sculpted Lantern Pass cloud banks.
// Run from the repository root with go -C src run ../docs/examples/automation/island_clouds/main.go
package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sync"

	"kaijuengine.com/matrix"
)

type scalar = matrix.Float

const (
	side = 1024
	unit = side / 3.0
)

func sat(v scalar) scalar { return matrix.Clamp(v, 0, 1) }

func noise(x, y scalar) scalar {
	i, j := matrix.Floor(x), matrix.Floor(y)
	x, y = x-i, y-j
	hash := func(u, v scalar) scalar {
		q := uint32(int(u))*0x9067c99b + uint32(int(v))*0x9e3779b9
		q = (q ^ q>>16) * 0x7feb352d
		q = (q ^ q>>15) * 0x846ca68b
		return scalar((q^q>>16)&65535)/65535 - .5
	}
	x, y = x*x*(3-2*x), y*y*(3-2*y)
	return matrix.Lerp(matrix.Lerp(hash(i, j), hash(i+1, j), x), matrix.Lerp(hash(i, j+1), hash(i+1, j+1), x), y)
}

// Overlap ellipsoids at three scales and soften each contact. The front
// surface supplies gradient and shadow information, independent of the camera.
type field [side * side]scalar

type volume struct{ depth, margin field }

func (f *volume) puff(u, v, z, r scalar) {
	cx, cy := side*.5+unit*u, side*.5-unit*v
	pad := int(r*unit) + 2
	for y := max(0, int(cy)-pad); y < min(side, int(cy)+pad); y++ {
		dy := (scalar(y) - cy) / unit
		for x := max(0, int(cx)-pad); x < min(side, int(cx)+pad); x++ {
			dx := (scalar(x) - cx) / unit
			q := r*r - dx*dx - dy*dy
			if q <= 0 {
				continue
			}
			h := matrix.Sqrt(q)
			d := z*sat(5*h/r) + h
			i := y*side + x
			s := max(0, .26*r-matrix.Abs(f.depth[i]-d))
			f.depth[i] = max(f.depth[i], d) + s*s/(1.04*r)
			f.margin[i] = max(f.margin[i], r-matrix.Sqrt(dx*dx+dy*dy))
		}
	}
}

func (f *field) at(x, y int) scalar {
	return f[min(side-1, max(y, 0))*side+min(side-1, max(x, 0))]
}

func tint(lit, haze, coverage scalar) color.NRGBA {
	shade := matrix.Vec3{.087, .12, .199}
	peach := matrix.Vec3{.78, .32, .244}
	sun := matrix.Vec3{1, .6, .24}
	cream := matrix.Vec3{1, .867, .525}
	fog := matrix.Vec3{.51, .69, .83}
	var out [3]uint8
	for i := range out {
		v := matrix.Lerp(shade[i], peach[i], sat(lit*1.52)*sat(lit*1.5))
		v = matrix.Lerp(v, sun[i], sat((lit-.45)*2.8))
		v = matrix.Lerp(v, cream[i], sat((lit-.8)*5))
		out[i] = uint8(255*matrix.Lerp(v, fog[i], sat(haze)) + .5)
	}
	return color.NRGBA{out[0], out[1], out[2], uint8(255*coverage + .5)}
}

func bank(img *image.NRGBA, tile int, phase, mist scalar) {
	var cloud volume
	cloud.puff(0, 0, 0, .58)
	// Shared with the 29 billows defining the silhouette in mesh_terrain_islands.lua.
	for i := scalar(1); i <= 29; i++ {
		a := i*2.39996 + phase
		k := scalar(.39)
		if i <= 17 {
			k = .76 + .061*matrix.Cos(3*a+phase) + .08*matrix.Sin(5*a)
		}
		u, v := k*matrix.Cos(a), k*matrix.Sin(a)
		r := .30 + .065*matrix.Sin(7.35*i+phase) + .051*matrix.Cos(11.2*i)
		z := .53 - .46*k + .08*matrix.Sin(9*i)
		cloud.puff(u, v, z, r)
		for j := scalar(1); j <= 9; j++ {
			b := j*2.39996 - a
			d := r * (.36 + .29*matrix.Sin(i+j*4))
			h := r * (.67 - .17*matrix.Cos(i+j*3))
			cloud.puff(u+d*matrix.Cos(b), v+d*matrix.Sin(b), z+h, .39*r)
			cloud.puff(u+1.12*d*matrix.Cos(b), v+1.12*d*matrix.Sin(b), z+h+.26*r, .165*r)
		}
	}
	var curls, edge field
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			a, b := scalar(x)/32+phase, scalar(y)/32-phase
			dx := 13*noise(a, b) + 6*noise(a*3, b*3)
			dy := 14*noise(b, a) + 5*noise(b*3, a*3)
			curls[y*side+x] = cloud.depth.at(x+int(dx), y+int(dy)) + .017*noise(a*6, b*6)
			// Feather each local silhouette into the background. Keep large
			// opaque interiors and leave the small wisps translucent.
			t := sat(cloud.margin.at(x+int(dx), y+int(dy)) / .115)
			edge[y*side+x] = t * t * (3 - 2*t)
		}
	}
	// Broad diffuse gradients, then integrate occlusion towards the sun.
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			h := curls.at(x, y)
			u, v := (scalar(x)-side*.5)/unit, (side*.5-scalar(y))/unit
			diffuse := scalar(0)
			for _, k := range []int{5, 14, 25} {
				slope := (curls.at(x+k, y+k) - curls.at(x-k, y-k)) * unit / (2 * scalar(k))
				diffuse += slope / matrix.Sqrt(1+slope*slope)
			}
			shadow := scalar(0)
			for k := 12; k <= 192; k *= 2 {
				shadow += sat((curls.at(x-k, y-k)-h)*unit/scalar(k) - .12)
			}
			light := .455 + .36*v - .148*u + .076*diffuse - .041*shadow
			light += .088 * (1 - edge.at(x, y)) * sat(v+.7)
			light += .062*noise(u*14, v*14) + .025*noise(u*36, v*36) + .021*noise(u*145, v*145)
			img.SetNRGBA(x+tile%2*side, y+tile/2*side, tint(light, mist+.05*(1-v), edge.at(x, y)))
		}
	}
}

func main() {
	dir := flag.String("out", "../.cache/island-cloud", "output directory")
	flag.Parse()
	if err := os.MkdirAll(*dir, 0755); err != nil {
		log.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 2*side, 2*side))
	var workers sync.WaitGroup
	for i, pair := range [][2]scalar{{1.4, .012}, {4.8, .08}, {2.4, .26}, {5.3, .36}} {
		workers.Go(func() { bank(img, i, pair[0], pair[1]) })
	}
	workers.Wait()
	f, err := os.Create(filepath.Join(*dir, "LanternCloud.png"))
	if err != nil {
		log.Fatal(err)
	}
	if err = png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err = f.Close(); err != nil {
		log.Fatal(err)
	}
}
