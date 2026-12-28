package virtual_texture

import (
	"image"

	"kaijuengine.com/matrix"
)

func srgbDecode(v matrix.Float) matrix.Float {
	if v <= 0.04045 {
		return v / 12.92
	}
	return matrix.Pow((v+0.055)/1.055, 2.4)
}

var srgbValues, srgbThresholds = func() ([256]matrix.Float, [256]matrix.Float) {
	var values, thresholds [256]matrix.Float
	for i := range values {
		values[i] = srgbDecode(matrix.Float(i) / 255)
		thresholds[i] = srgbDecode((matrix.Float(i) + 0.5) / 255)
	}
	return values, thresholds
}()

// Invert the sRGB transfer function using precomputed quantization boundaries.
func srgbEncode(v matrix.Float) byte {
	low, high := 0, 255
	for low < high {
		mid := (low + high) / 2
		if v < srgbThresholds[mid] {
			high = mid
		} else {
			low = mid + 1
		}
	}
	return byte(low)
}

func quantize(v matrix.Float) byte { return byte(min(255, max(0, v+0.5))) }

// Area weighting gives the last row and column of odd-sized sources their
// full contribution. Each interval is measured in integer subpixel units.
func downsample(src *image.NRGBA, mode Encoding) *image.NRGBA {
	return resample(src, mode, max(1, src.Rect.Dx()/2), max(1, src.Rect.Dy()/2))
}

func resample(src *image.NRGBA, mode Encoding, width, height int) *image.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	scale := 1 / (matrix.Float(w) * matrix.Float(h))
	for y := range height {
		top, bottom := y*h, (y+1)*h
		for x := range width {
			left, right := x*w, (x+1)*w
			var sum [4]matrix.Float
			for sy := top / height; sy <= (bottom-1)/height; sy++ {
				dy := min(bottom, (sy+1)*height) - max(top, sy*height)
				for sx := left / width; sx <= (right-1)/width; sx++ {
					dx := min(right, (sx+1)*width) - max(left, sx*width)
					weight := matrix.Float(dx * dy)
					i := sy*src.Stride + sx*4
					pix := src.Pix[i : i+4]
					for c := range 3 {
						value := matrix.Float(pix[c])
						if mode == SRGB {
							value = srgbValues[pix[c]]
						}
						sum[c] += value * weight
					}
					sum[3] += matrix.Float(pix[3]) * weight
				}
			}
			for i := range sum {
				sum[i] *= scale
			}
			if mode == Normal {
				n := matrix.Vec3{sum[0] - 127.5, sum[1] - 127.5, sum[2] - 127.5}
				length := n.Length()
				if length < 0.0001 {
					n = matrix.Vec3{0, 0, 1}
				} else {
					n = n.Scale(1 / length)
				}
				for i := range 3 {
					sum[i] = (n[i] + 1) * 127.5
				}
			}
			i := y*dst.Stride + x*4
			for c := range 3 {
				if mode == SRGB {
					dst.Pix[i+c] = srgbEncode(sum[c])
				} else {
					dst.Pix[i+c] = quantize(sum[c])
				}
			}
			dst.Pix[i+3] = quantize(sum[3])
		}
	}
	return dst
}
