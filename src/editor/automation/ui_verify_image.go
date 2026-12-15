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
	var sum int64
	for i := 0; i < len(a.Pix); i += 4 {
		maxDelta := 0
		for ch := 0; ch < 4; ch++ {
			d := int(a.Pix[i+ch]) - int(b.Pix[i+ch])
			sum += int64(d * d)
			maxDelta = max(maxDelta, d, -d)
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
	rms = math.Sqrt(float64(sum)/float64(len(a.Pix))) / 255
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err = enc.Encode(&buf, a); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), rms, changed, nil
}
