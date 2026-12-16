package automation

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
)

// CompareStudioPNGs returns an opaque physical-size heat map, a normalized
// RGBA RMS over all channels and an exact count of changed pixels. Decode to
// straight alpha so a changed alpha channel doesn't alter RGB's weight.
func CompareStudioPNGs(reference, actual []byte) (diff []byte, rms float64, changed int, err error) {
	return ComparePNGRegion(reference, actual, image.Rectangle{})
}

// ComparePNGRegion uses a physical pixel rectangle, or the entire image for
// the zero rectangle. The heat map retains the full frame for orientation.
func ComparePNGRegion(reference, actual []byte, region image.Rectangle) (diff []byte, rms float64, changed int, err error) {
	read := func(src []byte) (*image.NRGBA, error) {
		cfg, err := png.DecodeConfig(bytes.NewReader(src))
		if err != nil {
			return nil, err
		}
		if cfg.Width > 4096 || cfg.Height > 4096 {
			return nil, errors.New("UI comparison image exceeds 4096 pixels per dimension")
		}
		img, err := png.Decode(bytes.NewReader(src))
		if err != nil {
			return nil, err
		}
		if raw, ok := img.(*image.NRGBA); ok {
			return raw, nil
		}
		normalized := image.NewNRGBA(img.Bounds())
		draw.Draw(normalized, img.Bounds(), img, image.Point{}, draw.Src)
		return normalized, nil
	}
	a, err := read(reference)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("baseline: %w", err)
	}
	b, err := read(actual)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("capture: %w", err)
	}
	if a.Rect != b.Rect {
		return nil, 0, 0, fmt.Errorf("baseline is %dx%d, capture is %dx%d", a.Rect.Dx(), a.Rect.Dy(), b.Rect.Dx(), b.Rect.Dy())
	}
	if region == (image.Rectangle{}) {
		region = a.Rect
	} else if region.Empty() || !region.In(a.Rect) {
		return nil, 0, 0, errors.New("comparison region outside image")
	}
	var sum int64
	for y := range a.Rect.Dy() {
		for x := range a.Rect.Dx() {
			i := a.PixOffset(x, y)
			maxDelta := 0
			if image.Pt(x, y).In(region) {
				for ch := 0; ch < 4; ch++ {
					d := int(a.Pix[i+ch]) - int(b.Pix[i+ch])
					sum += int64(d * d)
					maxDelta = max(maxDelta, d, -d)
				}
			}
			// Dim the current image for orientation and mark even 1/255
			// differences. Reuse the decoded reference to bound peak memory.
			if maxDelta == 0 {
				a.Pix[i], a.Pix[i+1], a.Pix[i+2] = b.Pix[i]/4, b.Pix[i+1]/4, b.Pix[i+2]/4
			} else {
				changed++
				a.Pix[i], a.Pix[i+1], a.Pix[i+2] = 255, byte(255-maxDelta), 0
			}
			a.Pix[i+3] = 255
		}
	}
	rms = math.Sqrt(float64(sum)/float64(4*region.Dx()*region.Dy())) / 255
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err = enc.Encode(&buf, a); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), rms, changed, nil
}
