package lighting

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"kaijuengine.com/matrix"
)

// BakeHDR imports a linear Radiance RGBE latitude-longitude panorama. Stream
// into a bounded angular grid so even a 16K environment needs only one row
// of RGBE scratch. Integrating the entire grid retains small bright sources
// that random importance sampling can miss.
func BakeHDR(src io.Reader) (string, error) {
	return bakeHDR(src, false)
}

// BakeWorldHDR also keeps a small latitude-longitude backdrop. Sampling the
// GGX lobes directly would blur the horizon differently at each longitude.
func BakeWorldHDR(src io.Reader) (string, error) {
	return bakeHDR(src, true)
}

func bakeHDR(src io.Reader, backdrop bool) (string, error) {
	in := bufio.NewReader(src)
	line := func() (string, error) {
		b, err := in.ReadSlice('\n')
		return strings.TrimSpace(string(b)), err
	}
	s, err := line()
	if err != nil || (s != "#?RADIANCE" && s != "#?RGBE") {
		return "", errors.New("expected a Radiance HDR panorama")
	}
	format := false
	for n := 0; ; n++ {
		s, err = line()
		if err != nil || n >= 256 {
			return "", errors.New("invalid Radiance header")
		}
		if s == "" {
			break
		}
		if strings.HasPrefix(s, "FORMAT=") {
			format = s == "FORMAT=32-bit_rle_rgbe"
		}
	}
	s, err = line()
	var height, width int
	var trailing string
	n, _ := fmt.Sscanf(s, "-Y %d +X %d %s", &height, &width, &trailing)
	if !format || err != nil || n != 2 || height < 1 || width < 1 || height > 8192 || width > 16384 {
		return "", errors.New("expected 32-bit_rle_rgbe, -Y height +X width, up to 16384x8192")
	}
	const cols, rows = 128, 64
	type cell struct {
		sum   matrix.Vec3
		count int
	}
	grid := make([]cell, cols*rows)
	w, h := min(cols, width), min(rows, height)
	row := make([]byte, 4*width)
	for y := range height {
		if err := readRGBE(in, row); err != nil {
			return "", fmt.Errorf("Radiance row %d: %w", y, err)
		}
		for x := range width {
			p := row[x*4:]
			c := &grid[y*h/height*w+x*w/width]
			c.count++
			if p[3] > 0 {
				scale := matrix.Float(math.Ldexp(1, int(p[3])-136))
				for i := range c.sum {
					c.sum[i] += min(65408, matrix.Float(p[i])*scale)
				}
			}
		}
	}

	type sample struct {
		direction, radiance matrix.Vec3
		area                matrix.Float
	}
	samples := make([]sample, rows*cols)
	for y := range rows {
		theta := math.Pi * (matrix.Float(y) + .5) / rows
		sin := matrix.Sin(theta)
		for x := range cols {
			phi := 2 * math.Pi * ((matrix.Float(x)+.5)/cols - .5)
			c := grid[y*h/rows*w+x*w/cols]
			samples[y*cols+x] = sample{
				direction: matrix.Vec3{sin * matrix.Sin(phi), matrix.Cos(theta), -sin * matrix.Cos(phi)},
				radiance:  c.sum.Shrink(matrix.Float(c.count)), area: sin,
			}
		}
	}
	var raw [ReflectionWords * 4]byte
	idx := 0
	for level, size := range [...]int{10, 8, 5} {
		roughness := [...]matrix.Float{.24, .6, 1}[level]
		a2 := roughness * roughness * roughness * roughness
		coord := func(i int) matrix.Float { return 2*matrix.Float(i)/matrix.Float(size-1) - 1 }
		for y := range size {
			for x := range size {
				axis := octahedralDirection(coord(x), coord(y))
				var sum matrix.Vec3
				var total matrix.Float
				for _, s := range samples {
					cos := axis.Dot(s.direction)
					if cos <= 0 {
						continue
					}
					// GGX prefilter for V=N. N.H²=(1+N.L)/2. The common
					// numerator cancels. At roughness one this is Lambert.
					d := 1 + .5*(1+cos)*(a2-1)
					weight := s.area * cos / (d * d)
					sum.AddAssign(s.radiance.Scale(weight))
					total += weight
				}
				binary.LittleEndian.PutUint32(raw[idx*4:], packRGB9E5(sum.Shrink(total)))
				idx++
			}
		}
	}
	encoded := base64.StdEncoding.EncodeToString(raw[:])
	if backdrop {
		var sky [BackdropWords * 4]byte
		const dx, dy = cols / backdropSide, rows / backdropSide
		for y := range backdropSide {
			for x := range backdropSide {
				var sum matrix.Vec3
				for j := range dy {
					for i := range dx {
						sum.AddAssign(samples[(y*dy+j)*cols+x*dx+i].radiance)
					}
				}
				binary.LittleEndian.PutUint32(sky[4*(y*backdropSide+x):], packRGB9E5(sum.Shrink(dx*dy)))
			}
		}
		// The original map is a multiple of three bytes, so its base64
		// prefix remains byte-for-byte identical including on older imports.
		encoded += base64.StdEncoding.EncodeToString(sky[:])
	}
	return encoded, nil
}

// Radiance stores short rows as interleaved RGBE, and compressed rows
// as four separate channels of literal and repeated runs.
func readRGBE(in *bufio.Reader, row []byte) error {
	w := len(row) / 4
	head, err := in.Peek(4)
	if err != nil {
		return err
	}
	if w < 8 || head[0] != 2 || head[1] != 2 || head[2]&128 != 0 {
		_, err = io.ReadFull(in, row)
		return err
	}
	if int(binary.BigEndian.Uint16(head[2:])) != w {
		return errors.New("invalid scanline width")
	}
	in.Discard(4)
	for channel := range 4 {
		for x := 0; x < w; {
			code, err := in.ReadByte()
			if err != nil {
				return err
			}
			count := int(code)
			if code > 128 {
				count -= 128
			}
			if count == 0 || count > w-x {
				return errors.New("invalid scanline run")
			}
			var value byte
			for i := range count {
				if i == 0 || code <= 128 {
					value, err = in.ReadByte()
					if err != nil {
						return err
					}
				}
				row[x*4+channel] = value
				x++
			}
		}
	}
	return nil
}

func octahedralDirection(x, z matrix.Float) matrix.Vec3 {
	y := 1 - matrix.Abs(x) - matrix.Abs(z)
	fold := func(v matrix.Float) matrix.Float {
		if v < 0 {
			return v - y
		}
		return v + y
	}
	if y < 0 {
		x, z = fold(x), fold(z)
	}
	return matrix.Vec3{x, y, z}.Normal()
}

func packRGB9E5(c matrix.Vec3) uint32 {
	_, exponent := math.Frexp(float64(max(c[0], c[1], c[2])))
	e := min(31, max(0, exponent+15))
	scale := matrix.Float(math.Ldexp(1, 24-e))
	if e < 31 && max(c[0], c[1], c[2])*scale >= 511.5 {
		e++
		scale *= .5
	}
	bits := uint32(e) << 27
	for i, v := range c {
		bits |= min(uint32(v*scale+.5), 511) << (9 * i)
	}
	return bits
}
