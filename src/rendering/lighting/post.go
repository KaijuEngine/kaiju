package lighting

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"kaijuengine.com/matrix"
)

// Post applies to the linear scene before editor overlays or UI. The LUT
// is an immutable baked display-space cube, shared by profile snapshots.
type Post struct {
	BypassPasses bool          `json:"bypassPasses,omitempty"`
	Passes       CameraStack   `json:"passes,omitzero"`
	Enabled      bool          `json:"enabled"`
	AutoExposure bool          `json:"autoExposure"`
	ToneMap      string        `json:"toneMap"`
	Exposure     matrix.Float  `json:"exposure"`
	Bloom        matrix.Float  `json:"bloom"`
	Threshold    matrix.Float  `json:"threshold"`
	Saturation   matrix.Float  `json:"saturation"`
	Contrast     matrix.Float  `json:"contrast"`
	Vignette     matrix.Float  `json:"vignette"`
	Tint         matrix.Vec3   `json:"tint"`
	LUTStrength  matrix.Float  `json:"lutStrength"`
	LUT          string        `json:"lut,omitempty"`
	Volumes      [2]PostVolume `json:"volumes"`
}

// Camera-local overrides blend in array order. A zero radius disables a volume.
type PostVolume struct {
	Center     matrix.Vec3  `json:"center"`
	Radius     matrix.Float `json:"radius"`
	Exposure   matrix.Float `json:"exposure"`
	Saturation matrix.Float `json:"saturation"`
	Tint       matrix.Vec3  `json:"tint"`
}

func PostPreset(name string) Post {
	p := Post{Enabled: name != "off", ToneMap: "aces", Exposure: 1, Threshold: 1, Saturation: 1, Contrast: 1, Tint: matrix.Vec3One(), LUTStrength: 1}
	if name == "2d" {
		p.ToneMap = "none"
	}
	if name == "ultra" {
		p.Bloom = .12
		p.AutoExposure = true
	}
	for i := range p.Volumes {
		p.Volumes[i] = PostVolume{Tint: p.Tint, Exposure: 1, Saturation: 1}
	}
	return p
}

func (p Post) Validate() error {
	if p == (Post{}) {
		return nil
	}
	if err := p.Passes.Validate(); err != nil {
		return err
	}
	switch p.ToneMap {
	case "aces", "neutral", "reinhard", "none":
	default:
		return errors.New("toneMap must be aces, neutral, reinhard or none")
	}
	if !(p.Bloom >= 0 && p.Bloom <= 4 && p.Threshold >= 0 && p.Threshold <= 64 && p.Contrast >= 0 && p.Contrast <= 4 && p.LUTStrength >= 0 && p.LUTStrength <= 1 && p.Vignette >= 0 && p.Vignette <= 1) {
		return errors.New("invalid bloom, threshold, contrast, LUT strength or vignette")
	}
	valid := func(e, s matrix.Float, c matrix.Vec3) bool {
		for _, x := range c {
			if !(x >= 0 && x <= 4) {
				return false
			}
		}
		return e >= .01 && e <= 16 && s >= 0 && s <= 4
	}
	if !valid(p.Exposure, p.Saturation, p.Tint) {
		return errors.New("exposure must be .01..16, saturation and tint 0..4")
	}
	for i, v := range p.Volumes {
		if v == (PostVolume{}) {
			continue
		}
		if !(v.Radius >= 0 && v.Radius <= 100000) || v.Center.IsNaN() || v.Center.IsInf(0) || !valid(v.Exposure, v.Saturation, v.Tint) {
			return fmt.Errorf("invalid post volume %d", i+1)
		}
	}
	if p.LUT != "" {
		var raw [CubeBytes]byte
		return DecodeCube(p.LUT, &raw)
	}
	return nil
}

// Keep the combined global block below Vulkan's 16 KiB portable limit.
const CubeEdge = 6
const CubeBytes = CubeEdge * CubeEdge * CubeEdge * 4

func DecodeCube(encoded string, raw *[CubeBytes]byte) error {
	if len(encoded) == base64.StdEncoding.EncodedLen(CubeBytes) {
		n, err := base64.StdEncoding.Decode(raw[:], []byte(encoded))
		if err == nil && n == CubeBytes {
			return nil
		}
	}
	return errors.New("invalid grading LUT, import a .cube file")
}

// BakeCube accepts conventional red-fastest 3D .cube data. Resampling
// bounds both storage and shader cost independently of the source size.
func BakeCube(r io.Reader) (string, error) {
	src := &io.LimitedReader{R: r, N: 64 << 20}
	scan := bufio.NewScanner(src)
	var grid []matrix.Vec3
	var lo matrix.Vec3
	hi := matrix.Vec3One()
	n := 0
	for line := 1; scan.Scan(); line++ {
		str, _, _ := strings.Cut(scan.Text(), "#")
		f := strings.Fields(str)
		if len(f) == 0 || f[0] == "TITLE" {
			continue
		}
		if f[0] == "LUT_3D_SIZE" && len(f) == 2 && n == 0 {
			n, _ = strconv.Atoi(f[1])
			if n < 2 || n > 128 {
				return "", errors.New("expected LUT_3D_SIZE 2..128")
			}
			grid = make([]matrix.Vec3, 0, n*n*n)
			continue
		}
		var dst *matrix.Vec3
		switch f[0] {
		case "DOMAIN_MIN":
			dst = &lo
			f = f[1:]
		case "DOMAIN_MAX":
			dst = &hi
			f = f[1:]
		default:
			if len(grid) >= cap(grid) {
				return "", fmt.Errorf("unexpected LUT entry at line %d", line)
			}
			grid = append(grid, matrix.Vec3{})
			dst = &grid[len(grid)-1]
		}
		if len(f) != 3 {
			return "", fmt.Errorf("expected RGB triple at line %d", line)
		}
		for i, s := range f {
			x, err := strconv.ParseFloat(s, 32)
			if err != nil || !(x >= -65504 && x <= 65504) {
				return "", fmt.Errorf("invalid value at line %d", line)
			}
			dst[i] = matrix.Float(x)
		}
	}
	if err := scan.Err(); err != nil {
		return "", err
	}
	if src.N == 0 || n == 0 || len(grid) != cap(grid) {
		return "", errors.New("incomplete or oversized 3D LUT")
	}
	var data [CubeBytes]byte
	for idx := range CubeBytes / 4 {
		var frac matrix.Vec3
		base := 0
		coord := idx
		for c, stride := range [3]int{1, n, n * n} {
			if lo[c] >= hi[c] {
				return "", errors.New("invalid LUT domain")
			}
			x := matrix.Float(coord%CubeEdge) / (CubeEdge - 1)
			coord /= CubeEdge
			x = matrix.Clamp((x-lo[c])/(hi[c]-lo[c]), 0, 1) * matrix.Float(n-1)
			v := min(n-2, int(x))
			base += v * stride
			frac[c] = x - matrix.Float(v)
		}
		row := func(i int) matrix.Vec3 { return matrix.Vec3Lerp(grid[i], grid[i+1], frac[0]) }
		plane := func(i int) matrix.Vec3 { return matrix.Vec3Lerp(row(i), row(i+n), frac[1]) }
		rgb := matrix.Vec3Lerp(plane(base), plane(base+n*n), frac[2])
		var packed uint32
		for c, x := range rgb {
			packed |= uint32(matrix.Clamp(x, 0, 1)*1023+.5) << (10 * c)
		}
		binary.LittleEndian.PutUint32(data[4*idx:], packed)
	}
	return base64.StdEncoding.EncodeToString(data[:]), nil
}
