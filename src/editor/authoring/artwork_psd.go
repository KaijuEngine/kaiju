package authoring

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"strings"
	"unicode/utf16"

	"kaijuengine.com/matrix"
)

// PSD v1 is big-endian. Keep each length-delimited section in its own slice
// so a malformed record cannot consume the next layer's data.
type psdReader struct {
	data []byte
	err  error
}

func (r *psdReader) take(n int) []byte {
	if n < 0 || n > len(r.data) || r.err != nil {
		r.err = io.ErrUnexpectedEOF
		r.data = nil
		return nil
	}
	v := r.data[:n]
	r.data = r.data[n:]
	return v
}
func (r *psdReader) u8() byte {
	if v := r.take(1); v != nil {
		return v[0]
	}
	return 0
}
func (r *psdReader) u16() uint16 {
	if v := r.take(2); v != nil {
		return binary.BigEndian.Uint16(v)
	}
	return 0
}
func (r *psdReader) u32() uint32 {
	if v := r.take(4); v != nil {
		return binary.BigEndian.Uint32(v)
	}
	return 0
}
func (r *psdReader) block() psdReader { v := r.take(int(r.u32())); return psdReader{v, r.err} }

type psdChannel struct {
	id   int16
	size int
}
type psdLayer struct {
	id, group     uint32
	name, blend   string
	top, left     int32
	width, height int
	alpha         byte
	hidden        bool
	channels      []psdChannel
	warnings      []string
}

func readPSDLayer(r *psdReader) (psdLayer, error) {
	var l psdLayer
	l.top, l.left = int32(r.u32()), int32(r.u32())
	bottom, right := int32(r.u32()), int32(r.u32())
	if bottom < l.top || right < l.left || int64(bottom)-int64(l.top) > 30000 || int64(right)-int64(l.left) > 30000 {
		return l, errors.New("invalid PSD layer bounds")
	}
	l.width, l.height = int(right-l.left), int(bottom-l.top)
	count := r.u16()
	if count > 56 {
		return l, errors.New("too many PSD channels")
	}
	for range count {
		l.channels = append(l.channels, psdChannel{int16(r.u16()), int(r.u32())})
	}
	if string(r.take(4)) != "8BIM" {
		return l, errors.New("invalid PSD layer signature")
	}
	l.blend = string(r.take(4))
	l.alpha = r.u8()
	if r.u8() != 0 {
		l.warnings = append(l.warnings, "clipping mask ignored")
	}
	flags := r.u8()
	l.hidden = flags&2 != 0
	r.take(1)
	extra := r.block()
	if mask := extra.block(); len(mask.data) > 0 {
		l.warnings = append(l.warnings, "layer mask ignored")
	}
	extra.block() // blending ranges
	n := int(extra.u8())
	l.name = strings.ToValidUTF8(string(extra.take(n)), "�")
	extra.take((4 - (n+1)%4) % 4)
	for len(extra.data) >= 12 {
		if string(extra.take(4)) != "8BIM" {
			return l, errors.New("invalid PSD additional layer information")
		}
		key := string(extra.take(4))
		info := extra.block()
		if len(info.data)%2 != 0 {
			extra.take(1)
		}
		switch key {
		case "lyid":
			l.id = info.u32()
		case "luni":
			count := int(info.u32())
			if count < 0 || count > 32768 || count > len(info.data)/2 {
				return l, errors.New("invalid PSD Unicode name")
			}
			chars := make([]uint16, count)
			for i := range chars {
				chars[i] = info.u16()
			}
			l.name = strings.TrimRight(string(utf16.Decode(chars)), "\x00")
		case "lsct", "lsdk":
			l.group = info.u32()
		case "lrFX", "lfx2", "lfxs", "lmfx":
			l.warnings = append(l.warnings, "layer effects ignored")
		case "vmsk", "vsms":
			l.warnings = append(l.warnings, "vector mask ignored")
		case "TySh", "tySh", "SoLd", "SoLE", "PlLd":
			l.warnings = append(l.warnings, "using rasterized pixels only")
		case "iOpa":
			if info.u8() != 255 {
				l.warnings = append(l.warnings, "fill opacity ignored")
			}
		}
		if info.err != nil {
			return l, info.err
		}
	}
	if extra.err != nil {
		return l, extra.err
	}
	return l, r.err
}

func unpackPSDRow(dst, encoded []byte) error {
	for len(encoded) > 0 {
		n := int(int8(encoded[0]))
		encoded = encoded[1:]
		switch {
		case n >= 0:
			n++
			if n > len(encoded) || n > len(dst) {
				return errors.New("invalid PSD literal run")
			}
			copy(dst, encoded[:n])
			dst = dst[n:]
			encoded = encoded[n:]
		case n != -128:
			n = 1 - n
			if len(encoded) == 0 || n > len(dst) {
				return errors.New("invalid PSD repeat run")
			}
			for i := range n {
				dst[i] = encoded[0]
			}
			dst = dst[n:]
			encoded = encoded[1:]
		}
	}
	if len(dst) != 0 {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func decodePSDChannel(data []byte, w, h int) ([]byte, error) {
	in := psdReader{data: data}
	mode := in.u16()
	switch mode {
	case 0:
		v := in.take(w * h)
		return v, in.err
	case 1:
		lengths := psdReader{data: in.take(2 * h)}
		if in.err != nil {
			return nil, in.err
		}
		dst := make([]byte, w*h)
		for i := range h {
			src := in.take(int(lengths.u16()))
			if in.err != nil {
				return nil, in.err
			}
			if err := unpackPSDRow(dst[i*w:(i+1)*w], src); err != nil {
				return nil, err
			}
		}
		return dst, nil
	case 2, 3:
		z, err := zlib.NewReader(bytes.NewReader(in.data))
		if err != nil {
			return nil, err
		}
		defer z.Close()
		dst, err := io.ReadAll(io.LimitReader(z, int64(w*h)+1))
		if err != nil {
			return nil, err
		}
		if len(dst) != w*h {
			return nil, errors.New("invalid PSD ZIP channel length")
		}
		if mode == 3 {
			for i := range dst {
				if i%w != 0 {
					dst[i] += dst[i-1]
				}
			}
		}
		return dst, nil
	default:
		return nil, fmt.Errorf("unsupported PSD compression %d", mode)
	}
}

func (p *artworkImport) psd(raw []byte) error {
	r := psdReader{data: raw}
	if string(r.take(4)) != "8BPS" || r.u16() != 1 {
		return errors.New("expected a Photoshop PSD v1 document")
	}
	r.take(6)
	channels := r.u16()
	h, w := r.u32(), r.u32()
	if channels < 3 || channels > 56 || w == 0 || h == 0 || w > 30000 || h > 30000 || uint64(w)*uint64(h) > 24<<20 {
		return errors.New("invalid PSD header or canvas exceeds 24 megapixels")
	}
	if r.u16() != 8 || r.u16() != 3 {
		return errors.New("export an 8-bit RGB layered PSD")
	}
	r.block() // color mode
	r.block() // image resources
	section := r.block()
	info := section.block()
	count := int(int16(info.u16()))
	if count < 0 {
		count = -count
	}
	if count == 0 || count > 2048 {
		return errors.New("expected 1 to 2048 PSD layer records")
	}
	layers := make([]psdLayer, count)
	pixels := 0
	for i := range layers {
		l, err := readPSDLayer(&info)
		if err != nil {
			return fmt.Errorf("PSD layer %d: %w", i+1, err)
		}
		layers[i] = l
		pixels += l.width * l.height
		if pixels > 32<<20 {
			return errors.New("PSD layers exceed 32 megapixels")
		}
	}
	// Groups close above the child layers in the bottom-to-top file order.
	// Propagate group visibility even though the editor has a flat layer stack.
	hidden := false
	var groups []bool
	for i := len(layers) - 1; i >= 0; i-- {
		l := &layers[i]
		switch l.group {
		case 1, 2:
			groups = append(groups, hidden)
			hidden = hidden || l.hidden
			p.Warnings = append(p.Warnings, fmt.Sprintf("Group %q flattened. Group blending and effects ignored.", l.name))
		case 3:
			if n := len(groups); n > 0 {
				hidden = groups[n-1]
				groups = groups[:n-1]
			}
		default:
			l.hidden = l.hidden || hidden
		}
	}
	canvas, _, err := p.generated(image.NewNRGBA(image.Rect(0, 0, int(w), int(h))))
	if err != nil {
		return err
	}
	p.canvas(canvas, matrix.Vec2i{int32(w), int32(h)})
	seen := map[string]bool{}
	for i, l := range layers {
		if strings.TrimSpace(l.name) == "" {
			l.name = fmt.Sprintf("Layer %d", i+1)
		}
		for _, msg := range l.warnings {
			p.Warnings = append(p.Warnings, l.name+" — "+msg)
		}
		skip := l.group != 0 || l.width == 0 || l.height == 0
		if !skip && l.blend != "norm" {
			p.Warnings = append(p.Warnings, fmt.Sprintf("%s — unsupported blend mode %q imported as normal", l.name, l.blend))
		}
		if skip && l.group == 0 {
			p.Warnings = append(p.Warnings, l.name+" — empty or adjustment layer skipped")
		}
		var img *image.NRGBA
		if !skip {
			img = image.NewNRGBA(image.Rect(0, 0, l.width, l.height))
			for j := 3; j < len(img.Pix); j += 4 {
				img.Pix[j] = 255
			}
		}
		var found [4]bool
		for _, ch := range l.channels {
			raw := info.take(ch.size)
			if info.err != nil {
				return info.err
			}
			if skip || ch.id < -1 || ch.id > 2 {
				continue
			}
			k := int(ch.id)
			if k < 0 {
				k = 3
			}
			if found[k] {
				return fmt.Errorf("duplicate channel in layer %s", l.name)
			}
			plane, err := decodePSDChannel(raw, l.width, l.height)
			if err != nil {
				return fmt.Errorf("layer %q channel %d: %w", l.name, ch.id, err)
			}
			for j, v := range plane {
				img.Pix[j*4+k] = v
			}
			found[k] = true
		}
		if skip {
			continue
		}
		if !found[0] || !found[1] || !found[2] {
			return fmt.Errorf("layer %q has no complete RGB pixels", l.name)
		}
		key := "name:" + l.name
		if l.id != 0 {
			key = fmt.Sprintf("id:%d", l.id)
		}
		if seen[key] {
			return fmt.Errorf("ambiguous PSD layer %q, save with unique layer IDs or names", l.name)
		}
		seen[key] = true
		tex, digest, err := p.generated(img)
		if err != nil {
			return err
		}
		p.layer(key, l.name, tex, digest, matrix.Vec2i{int32(l.width), int32(l.height)}, matrix.Vec2{float32(l.left), float32(l.top)}, !l.hidden, float32(l.alpha)/255)
	}
	if len(p.next.Layers) == 0 {
		return errors.New("PSD contains no raster layers")
	}
	return nil
}
