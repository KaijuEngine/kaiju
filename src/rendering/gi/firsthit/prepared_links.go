// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"encoding/binary"
	"errors"
	"io"

	"kaijuengine.com/rendering/gi/incident"
)

// Only unlit first-hit IDs and the loss counter are persistent. The caller
// must verify the exact geometry, receiver order, basis and format revision.
// Rebuild the BVH and sample current materials even on a prepared launch.
func ReadPieceTransfer(r io.Reader, faces []incident.Triangle, materials []MaterialFace, receivers, basis []Query) (*Transfer, error) {
	if r == nil {
		return nil, errors.New("firsthit: missing prepared links")
	}
	return makePieceTransfer(faces, materials, receivers, basis, r)
}

var badLinks = errors.New("firsthit: invalid prepared links")

func (t *Transfer) WritePieceLinks(w io.Writer) error {
	if w == nil || t == nil || !t.piece || t.samples != 32 || len(t.links) == 0 || len(t.links) != 32*len(t.values) {
		return badLinks
	}
	if err := binary.Write(w, binary.LittleEndian, [3]uint32{uint32(len(t.links)), uint32(t.Donors()), uint32(t.unsupported)}); err != nil {
		return err
	}
	for i := 0; i < len(t.links); i += 32768 {
		if err := binary.Write(w, binary.LittleEndian, t.links[i:min(i+32768, len(t.links))]); err != nil {
			return err
		}
	}
	return nil
}

func (t *Transfer) readPieceLinks(r io.Reader) error {
	var h [3]uint32
	if err := binary.Read(r, binary.LittleEndian, &h); err != nil {
		return err
	}
	if !t.piece || int(h[0]) != len(t.links) || int(h[1]) != len(t.donors) || h[2] > h[0] {
		return badLinks
	}
	var raw [65536]byte
	zero := 0
	for i := 0; i < len(t.links); i += len(raw) / 2 {
		batch := t.links[i:min(i+len(raw)/2, len(t.links))]
		if _, err := io.ReadFull(r, raw[:len(batch)*2]); err != nil {
			return err
		}
		for j := range batch {
			id := binary.LittleEndian.Uint16(raw[2*j:])
			if int(id) > len(t.donors) {
				return badLinks
			}
			if id == 0 {
				zero++
			}
			batch[j] = id
		}
	}
	t.unsupported = int(h[2])
	if t.unsupported > zero {
		return badLinks
	}
	return nil
}
