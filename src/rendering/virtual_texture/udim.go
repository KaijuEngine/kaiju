package virtual_texture

import (
	"fmt"
	"image"
)

// EncodeUDIM groups tiles by their standard 1001 + U + 10*V identifiers.
// Grid cells have a uniform virtual extent, but retain their original image
// resolution in memory. Unpopulated pages with empty gutters store no payload.
func EncodeUDIM(images map[int]*image.NRGBA, mode Encoding) ([]byte, error) {
	cols, rows, cw, ch := 0, 0, 0, 0
	sources := make(map[int]*image.NRGBA, len(images))
	for id, src := range images {
		if id < 1001 || id > 9999 || src == nil {
			return nil, fmt.Errorf("invalid UDIM tile %d", id)
		}
		w, h := src.Rect.Dx(), src.Rect.Dy()
		if w <= 0 || h <= 0 || w > maxDimension || h > maxDimension || src.Stride < w*4 || len(src.Pix) < w*4 || (len(src.Pix)-w*4)/src.Stride < h-1 {
			return nil, fmt.Errorf("invalid UDIM source %d", id)
		}
		cols = max(cols, (id-1001)%10+1)
		rows = max(rows, (id-1001)/10+1)
		cw, ch = max(cw, w), max(ch, h)
		sources[id] = src
	}
	p, err := layout(cols*cw, rows*ch, mode)
	if err != nil {
		return nil, err
	}
	var tail *image.NRGBA
	return p.encode(func(mip int, tile []byte, x, y int) bool {
		l := p.levels[mip]
		if x == 0 && y == 0 {
			if tail != nil {
				tail = downsample(tail, mode)
			} else {
				for id, src := range sources {
					w, h := min(src.Rect.Dx(), max(1, l.width/cols)), min(src.Rect.Dy(), max(1, l.height/rows))
					if w != src.Rect.Dx() || h != src.Rect.Dy() {
						sources[id] = resample(src, mode, w, h)
					}
				}
				// Once the grid fits a small working set, combine cells so
				// the final levels integrate all available tiles and holes.
				if int64(l.width)*int64(l.height) <= 1024*1024 && (mip > 0 || cw == 1 || ch == 1) {
					tail = image.NewNRGBA(image.Rect(0, 0, l.width, l.height))
					udimPixels(tail.Pix, sources, l, cols, rows, 0, 0, l.width, l.height)
				}
			}
		}
		if tail != nil {
			fillTile(tile, tail, x, y)
			return true
		}
		clear(tile)
		return udimPixels(tile, sources, l, cols, rows, x-Border, y-Border, Stride, Stride)
	})
}

// Convert at pixel centers. Adjacent tile gutters can span different source
// resolutions. V increases upward, while each source's rows remain top down.
func udimPixels(dst []byte, sources map[int]*image.NRGBA, l level, cols, rows, x0, y0, width, height int) bool {
	present := false
	for row := range height {
		y := ((row+y0)%l.height + l.height) % l.height
		gy := (2*y + 1) * rows
		key := 1001 + 10*(rows-1-gy/(2*l.height))
		for col := 0; col < width; {
			x := ((col+x0)%l.width + l.width) % l.width
			u := (2*x + 1) * cols / (2 * l.width)
			end := min(width, col+((u+1)*l.width+(cols-1)/2)/cols-x)
			end = max(col+1, end)
			src := sources[key+u]
			if src != nil {
				present = true
				sy := int(int64(gy%(2*l.height)) * int64(src.Rect.Dy()) / int64(2*l.height))
				for i := col; i < end; i++ {
					gx := (2*(x+i-col)+1)*cols - 2*l.width*u
					sx := int(int64(gx) * int64(src.Rect.Dx()) / int64(2*l.width))
					s := sy*src.Stride + sx*4
					d := (row*width + i) * 4
					copy(dst[d:d+4], src.Pix[s:s+4])
				}
			}
			col = end
		}
	}
	return present
}
