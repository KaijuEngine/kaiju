package materialstudio

import (
	"encoding/base64"
	"encoding/binary"
	"errors"

	"kaijuengine.com/matrix"
)

// UVAtlas is a preview-only lookup. Each captured stroke keeps its own
// immutable footprint so editing a brush never depends on a mesh being open.
type UVAtlas struct {
	owner [maskSize * maskSize]uint32
	clips map[uint32]string
}

const chartBytes = maskSize * maskSize / 8

func (a *UVAtlas) ChartAt(p matrix.Vec2) (string, bool) {
	if !(p[0] >= 0 && p[0] <= 1 && p[1] >= 0 && p[1] <= 1) {
		return "", false
	}
	if a == nil { // procedural full-tile mesh
		return "", true
	}
	x, y := min(maskSize-1, int(p[0]*maskSize)), min(maskSize-1, int(p[1]*maskSize))
	id := a.owner[y*maskSize+x]
	if id == 0 {
		return "", false
	}
	if clip, ok := a.clips[id]; ok {
		return clip, true
	}
	// Store short spans on contiguous charts, with a dense bitmap fallback
	// for fragmented charts. Zero and one identify these encodings.
	spans := []byte{0}
	for i := 0; i < len(a.owner); {
		if a.owner[i] != id {
			i++
			continue
		}
		j := i + 1
		for j < len(a.owner) && a.owner[j] == id {
			j++
		}
		if i == 0 && j == len(a.owner) {
			a.clips[id] = ""
			return "", true
		}
		spans = binary.LittleEndian.AppendUint16(spans, uint16(i))
		spans = binary.LittleEndian.AppendUint16(spans, uint16(j-1))
		i = j
		if len(spans) > chartBytes {
			spans = make([]byte, chartBytes+1)
			spans[0] = 1
			for k, v := range a.owner {
				if v == id {
					spans[1+k/8] |= 1 << (k % 8)
				}
			}
			break
		}
	}
	packed := base64.StdEncoding.EncodeToString(spans)
	a.clips[id] = packed
	return packed, true
}

func decodeChart(clip string) ([]byte, error) {
	if clip == "" {
		return nil, nil
	}
	invalid := errors.New("invalid UV chart footprint")
	if len(clip) > base64.StdEncoding.EncodedLen(chartBytes+1) {
		return nil, invalid
	}
	b, err := base64.StdEncoding.DecodeString(clip)
	if err != nil || len(b) < 5 {
		return nil, invalid
	}
	if b[0] == 1 && len(b) == chartBytes+1 {
		return b[1:], nil
	}
	if b[0] != 0 || (len(b)-1)%4 != 0 {
		return nil, invalid
	}
	words := make([]byte, chartBytes)
	last := -1
	for i := 1; i < len(b); i += 4 {
		lo, hi := int(binary.LittleEndian.Uint16(b[i:])), int(binary.LittleEndian.Uint16(b[i+2:]))
		if lo <= last || hi < lo {
			return nil, invalid
		}
		for k := lo; k <= hi; k++ {
			words[k/8] |= 1 << (k % 8)
		}
		last = hi
	}
	return words, nil
}
