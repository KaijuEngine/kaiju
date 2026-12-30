// Copyright (c) 2015-present Brent Farris. MIT License.

package lighting

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"

	"kaijuengine.com/matrix"
)

// KGI1 consists of a 16 byte header, a directory and independently
// addressable regions. All offsets are bytes from the start of the file.
// The spatial key (origin, reciprocal spacing, size) is independent of data
// offsets, so a region can move in the archive without changing identity.
const probeVersion = "KGI1"
const probeEntryBytes = 40
const probeMetadataBytes = probeEntryBytes - 4*probeGridWords

// ProbeArchiveBytes includes the payload length and CRC for each region.
func ProbeArchiveBytes(regions, samples int) int {
	return ProbeBytes(regions, samples) + probeMetadataBytes*regions
}

type ProbeRegion struct {
	Key           [7]uint32
	Offset, Bytes int
	Checksum      uint32
}

func (r ProbeRegion) Grid() ProbeGrid {
	return ProbeGrid{
		Origin:  matrix.Vec3{probeFloat(r.Key[0]), probeFloat(r.Key[1]), probeFloat(r.Key[2])},
		Spacing: 1 / probeFloat(r.Key[3]),
		Size:    [3]int{int(r.Key[4]), int(r.Key[5]), int(r.Key[6])},
	}
}

// ProbeDirectory accepts only the prefix containing the header and index,
// or the full file. Validate sizes before a caller reads individual ranges.
func ProbeDirectory(raw []byte) ([]ProbeRegion, error) {
	le := binary.LittleEndian
	if len(raw) < 16 || string(raw[:4]) != probeVersion {
		return nil, errors.New("invalid GI probe header or version")
	}
	n := int(le.Uint32(raw[4:]))
	if n <= 0 || n > MaxProbeRegions {
		return nil, errors.New("invalid GI directory size")
	}
	off := 16 + n*probeEntryBytes
	if len(raw) < off || crc32.ChecksumIEEE(raw[16:off]) != le.Uint32(raw[12:]) {
		return nil, errors.New("damaged GI probe directory")
	}
	regions := make([]ProbeRegion, n)
	for i := range regions {
		b := raw[16+i*probeEntryBytes:]
		r := &regions[i]
		for j := range r.Key {
			r.Key[j] = le.Uint32(b[j*4:])
		}
		r.Offset = int(le.Uint32(b[28:]))
		r.Bytes = int(le.Uint32(b[32:]))
		r.Checksum = le.Uint32(b[36:])
		count, err := r.Grid().Count()
		if err != nil || r.Offset != off || r.Bytes != count*4*probeWords || !(probeFloat(r.Key[3]) > 0) {
			return nil, fmt.Errorf("invalid GI region %d bounds or size", i)
		}
		off += r.Bytes
		if off-probeMetadataBytes*n > MaxProbeBytes {
			return nil, errors.New("GI field exceeds maximum size")
		}
	}
	if uint32(off) != le.Uint32(raw[8:]) {
		return nil, errors.New("invalid GI archive size")
	}
	return regions, nil
}

// Decode reads one region payload without staging any adjacent region.
// dst must have exactly Bytes/4 words. Validate before making dst visible.
func (r ProbeRegion) Decode(dst []uint32, payload []byte) error {
	if len(payload) != r.Bytes || len(dst)*4 != r.Bytes || r.Bytes%(4*probeWords) != 0 || crc32.ChecksumIEEE(payload) != r.Checksum {
		return errors.New("incomplete or damaged GI probe data")
	}
	for i := range dst {
		w := binary.LittleEndian.Uint32(payload[4*i:])
		if i%probeWords < 6 && (w&0x7c00 == 0x7c00 || w&0x7c000000 == 0x7c000000) {
			return errors.New("non-finite GI coefficient")
		}
		if i%probeWords == 7 && w>>16 != 0 && w>>16 != 0xff00 {
			return errors.New("invalid GI visibility flags")
		}
		dst[i] = w
	}
	return nil
}

func DecodeProbeField(raw []byte) (*ProbeField, error) {
	regions, err := ProbeDirectory(raw)
	if err != nil {
		return nil, err
	}
	if len(raw) != int(binary.LittleEndian.Uint32(raw[8:])) {
		return nil, errors.New("incomplete GI probe file")
	}
	n := len(regions)
	words := make([]uint32, (len(raw)-probeMetadataBytes*n)/4)
	words[0] = uint32(n)
	off := probeHeaderWords + n*probeGridWords
	for i, r := range regions {
		h := words[probeHeaderWords+i*probeGridWords:]
		copy(h, r.Key[:])
		h[7] = uint32(off)
		if err := r.Decode(words[off:off+r.Bytes/4], raw[r.Offset:r.Offset+r.Bytes]); err != nil {
			return nil, fmt.Errorf("GI region %d: %w", i, err)
		}
		off += r.Bytes / 4
	}
	return &ProbeField{Words: words}, nil
}

func (f *ProbeField) MarshalBinary() ([]byte, error) {
	if f == nil || len(f.Words) < probeHeaderWords || len(f.Words) > MaxProbeBytes/4 {
		return nil, errors.New("invalid GI field")
	}
	w := f.Words
	n := int(w[0])
	if n < 1 || n > MaxProbeRegions || len(w) < probeHeaderWords+n*probeGridWords {
		return nil, errors.New("invalid GI field header")
	}
	le := binary.LittleEndian
	raw := make([]byte, len(w)*4+probeMetadataBytes*n)
	copy(raw, probeVersion)
	le.PutUint32(raw[4:], uint32(n))
	le.PutUint32(raw[8:], uint32(len(raw)))
	off := 16 + n*probeEntryBytes
	for i := range n {
		h := w[probeHeaderWords+i*probeGridWords:]
		b := raw[16+probeEntryBytes*i:]
		r := ProbeRegion{}
		copy(r.Key[:], h)
		count, err := r.Grid().Count()
		if err != nil {
			return nil, err
		}
		size := count * 4 * probeWords
		if uint32((off-probeMetadataBytes*n)/4) != h[7] || size > len(raw)-off {
			return nil, errors.New("invalid GI grid offset")
		}
		for k, v := range r.Key {
			le.PutUint32(b[4*k:], v)
		}
		le.PutUint32(b[28:], uint32(off))
		le.PutUint32(b[32:], uint32(size))
		for j, v := range w[h[7] : int(h[7])+size/4] {
			le.PutUint32(raw[off+j*4:], v)
		}
		le.PutUint32(b[36:], crc32.ChecksumIEEE(raw[off:off+size]))
		off += size
	}
	if off != len(raw) {
		return nil, errors.New("invalid GI field size")
	}
	le.PutUint32(raw[12:], crc32.ChecksumIEEE(raw[16:16+n*probeEntryBytes]))
	return raw, nil
}
