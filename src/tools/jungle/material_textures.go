package jungle

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
	"golang.org/x/image/tiff"
	"kaijuengine.com/matrix"
)

// These Photoshop TIFFs mark the fourth sample as unspecified. Decode it as
// straight alpha in a private copy to preserve the RGB samples. Only use that
// alpha when Blender explicitly links it to opacity.
func CutoutTIFF(path string) (*image.NRGBA, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 8 || string(data[:4]) != "II*\x00" {
		return nil, fmt.Errorf("expected little-endian TIFF: %s", path)
	}
	le := binary.LittleEndian
	at := int(le.Uint32(data[4:]))
	if at < 8 || at > len(data)-2 {
		return nil, fmt.Errorf("invalid TIFF directory")
	}
	count := int(le.Uint16(data[at:]))
	at += 2
	if count > (len(data)-at)/12 {
		return nil, fmt.Errorf("truncated TIFF directory")
	}
	for range count {
		entry := data[at : at+12]
		if le.Uint16(entry) == 338 && le.Uint16(entry[2:]) == 3 && le.Uint32(entry[4:]) == 1 && le.Uint16(entry[8:]) == 0 {
			le.PutUint16(entry[8:], 2)
		}
		at += 12
	}
	img, err := tiff.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	rgba, ok := img.(*image.NRGBA)
	if !ok {
		return nil, fmt.Errorf("expected RGBA8 cutout: %s", path)
	}
	return rgba, nil
}

type SurfaceTexture struct {
	key              string
	path, secondary  string
	slot, limit      int
	masked           bool
	strength         matrix.Float
	transmission     string
	transmissionSRGB bool
	weight           byte
}

func (t SurfaceTexture) Key() string { return t.key }

// Textures resolves the base color, tangent normals and packed ORM slots.
// For thin leaves, ORM alpha carries linear transmission weight.
// Include the complete recipe in the key: one albedo may serve several masks.
func (s Surface) Textures(root, output string, limit int) ([3]SurfaceTexture, error) {
	slots := [3]SurfaceTexture{
		{path: s.BaseColor, secondary: s.Opacity, masked: s.Masked},
		{path: s.Normal, strength: s.NormalStrength},
		{path: s.Roughness, secondary: s.Metallic, weight: 255},
	}
	if s.Masked {
		slots[2].transmission = s.Transmission
		slots[2].transmissionSRGB = s.TransmissionSRGB
		slots[2].weight = byte(s.TransmissionWeight*255 + .5)
	}
	if limit < 1 || limit > 16384 {
		return slots, fmt.Errorf("invalid texture size %d", limit)
	}
	for i := range slots {
		t := &slots[i]
		t.slot, t.limit = i, limit
		h := sha256.New()
		fmt.Fprintf(h, "jungle-v1 %d %d %t %g", i, limit, t.masked, t.strength)
		if i == 1 && t.path != "" {
			fmt.Fprint(h, "|flip-normal-y")
		}
		paths := []*string{&t.path, &t.secondary}
		if i == 2 && s.Masked {
			fmt.Fprintf(h, "|transmission %t %d", t.transmissionSRGB, t.weight)
			paths = append(paths, &t.transmission)
		}
		for _, p := range paths {
			if *p == "" {
				fmt.Fprint(h, "|none")
				continue
			}
			if !filepath.IsLocal(*p) {
				return slots, fmt.Errorf("nonlocal image %s", *p)
			}
			if strings.HasSuffix(*p, ".exr") {
				sidecar := filepath.Join("linear", strings.TrimSuffix(*p, ".exr")+".png")
				*p = filepath.Join(output, sidecar)
				if _, err := os.Stat(*p); errors.Is(err, os.ErrNotExist) {
					*p = filepath.Join(root, sidecar)
				}
			} else {
				*p = filepath.Join(root, *p)
			}
			info, err := os.Stat(*p)
			if err != nil {
				return slots, err
			}
			fmt.Fprintf(h, "|%s %d %d", *p, info.Size(), info.ModTime().UnixNano())
		}
		t.key = fmt.Sprintf("jungle-%x", h.Sum(nil))
	}
	return slots, nil
}

// Load stores tightly packed RGBA8 beside the benchmark outputs. Read one
// bounded upload per slot on repeat launches instead of re-decoding gigabytes.
func (t SurfaceTexture) Load(output string) (*image.NRGBA, error) {
	path := filepath.Join(output, "textures", t.key+".rgba")
	var header [8]byte
	f, err := os.Open(path)
	if err == nil {
		defer f.Close()
		if _, err = io.ReadFull(f, header[:]); err == nil {
			w, h := int(binary.LittleEndian.Uint32(header[:])), int(binary.LittleEndian.Uint32(header[4:]))
			if w > 0 && h > 0 && w <= t.limit && h <= t.limit {
				img := image.NewNRGBA(image.Rect(0, 0, w, h))
				if _, err = io.ReadFull(f, img.Pix); err == nil {
					return img, nil
				}
			}
		}
		return nil, fmt.Errorf("invalid texture cache %s", path)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	img, err := t.decode()
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	out, err := os.CreateTemp(filepath.Dir(path), "*.tmp")
	if err != nil {
		return nil, err
	}
	defer os.Remove(out.Name())
	binary.LittleEndian.PutUint32(header[:], uint32(img.Rect.Dx()))
	binary.LittleEndian.PutUint32(header[4:], uint32(img.Rect.Dy()))
	if _, err = out.Write(header[:]); err == nil {
		_, err = out.Write(img.Pix)
	}
	closeErr := out.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return img, os.Rename(out.Name(), path)
}

func readSource(path string, cutout bool) (image.Image, error) {
	if cutout && strings.HasSuffix(path, ".tif") {
		return CutoutTIFF(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	return src, err
}

func boundedTextureRect(src image.Rectangle, limit int) image.Rectangle {
	w, h := src.Dx(), src.Dy()
	if side := max(w, h); side > limit {
		w, h = max(1, w*limit/side), max(1, h*limit/side)
	}
	return image.Rect(0, 0, w, h)
}

func readMap(path string, limit int, cutout bool) (*image.NRGBA, error) {
	src, err := readSource(path, cutout)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	rect := boundedTextureRect(src.Bounds(), limit)
	if raw, ok := src.(*image.NRGBA); ok && rect == raw.Rect {
		return raw, nil
	}
	out := image.NewNRGBA(rect)
	draw.ApproxBiLinear.Scale(out, out.Rect, src, src.Bounds(), draw.Src, nil)
	return out, nil
}

// A color socket driving a scalar uses linear luminance. Decode before
// downsampling and ignore the image's fourth sample, even on packed TIFFs.
func (t SurfaceTexture) transmissionMap(rect image.Rectangle) (*image.Gray, error) {
	src, err := readSource(t.transmission, true)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", t.transmission, err)
	}
	rgba, ok := src.(*image.NRGBA)
	if !ok {
		rgba = image.NewNRGBA(src.Bounds())
		draw.Draw(rgba, rgba.Rect, src, src.Bounds().Min, draw.Src)
	}
	var linear [256]matrix.Float
	for i := range linear {
		x := matrix.Float(i) / 255
		if t.transmissionSRGB {
			if x <= .04045 {
				x /= 12.92
			} else {
				x = matrix.Pow((x+.055)/1.055, 2.4)
			}
		}
		linear[i] = x
	}
	luma := image.NewGray(rgba.Rect)
	for i := range luma.Pix {
		p := rgba.Pix[4*i:]
		y := .2126*linear[p[0]] + .7152*linear[p[1]] + .0722*linear[p[2]]
		luma.Pix[i] = byte(y*255 + .5)
	}
	if rect.Empty() {
		rect = boundedTextureRect(luma.Rect, t.limit)
	}
	if luma.Rect == rect {
		return luma, nil
	}
	out := image.NewGray(rect)
	draw.BiLinear.Scale(out, rect, luma, luma.Rect, draw.Src, nil)
	return out, nil
}

func (t SurfaceTexture) decode() (*image.NRGBA, error) {
	var dst, extra *image.NRGBA
	var err error
	if t.path != "" {
		dst, err = readMap(t.path, t.limit, t.masked)
		if err != nil {
			return nil, err
		}
	}
	if t.secondary != "" {
		extra, err = readMap(t.secondary, t.limit, false)
		if err != nil {
			return nil, err
		}
		if dst != nil && extra.Rect != dst.Rect {
			same := image.NewNRGBA(dst.Rect)
			draw.ApproxBiLinear.Scale(same, dst.Rect, extra, extra.Rect, draw.Src, nil)
			extra = same
		}
	}
	var rect image.Rectangle
	if dst != nil {
		rect = dst.Rect
	} else if extra != nil {
		rect = extra.Rect
	}
	var transmission *image.Gray
	if t.transmission != "" {
		transmission, err = t.transmissionMap(rect)
		if err != nil {
			return nil, err
		}
		rect = transmission.Rect
	}
	if dst == nil {
		if rect.Empty() {
			rect = image.Rect(0, 0, 1, 1)
		}
		dst = image.NewNRGBA(rect)
		draw.Draw(dst, rect, image.White, image.Point{}, draw.Src)
		if t.slot == 1 {
			dst.SetNRGBA(0, 0, color.NRGBA{128, 128, 255, 255})
		}
	}
	p := dst.Pix
	switch t.slot {
	case 0:
		// Opaque shader rejects transparent texels. Ignore incidental alpha
		// unless the active Blender surface explicitly consumes that channel.
		for i := 0; i < len(p); i += 4 {
			if extra != nil {
				p[i+3] = extra.Pix[i]
			} else if !t.masked {
				p[i+3] = 255
			}
		}
	case 1:
		// Geometry flips Blender V to address top-down images. The shader's
		// derivative bitangent follows increasing V, so flip tangent Y too.
		if t.path != "" {
			for i := 1; i < len(p); i += 4 {
				p[i] = 255 - p[i]
			}
		}
		if t.strength != 1 {
			for i := 0; i < len(p); i += 4 {
				n := matrix.Vec3{matrix.Float(p[i])/127.5 - 1, matrix.Float(p[i+1])/127.5 - 1, matrix.Float(p[i+2])/127.5 - 1}
				n = n.Scale(t.strength)
				n[2] += 1 - t.strength
				if n.LengthSquared() <= 1e-8 {
					n = matrix.Vec3{0, 0, 1}
				} else {
					n = n.Normal()
				}
				for j, v := range n {
					p[i+j] = byte((v+1)*127.5 + 0.5)
				}
			}
		}
	case 2:
		// Constant factors live on the instance. White is the neutral multiplier.
		for i := 0; i < len(p); i += 4 {
			metal := byte(255)
			if extra != nil {
				metal = extra.Pix[i]
			}
			weight := t.weight
			if transmission != nil {
				weight = transmission.Pix[i/4]
			}
			p[i], p[i+1], p[i+2], p[i+3] = 255, p[i], metal, weight
		}
	}
	return dst, nil
}
