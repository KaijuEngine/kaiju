package exercise

import (
	"encoding/binary"
	"errors"
	"io"
)

var ErrSize = errors.New("size")

func ReadFrame(r io.Reader, max int) ([]byte, error) {
	var h [2]byte
	if _, e := r.Read(h[:]); e != nil {
		return nil, e
	}
	n := int(binary.BigEndian.Uint16(h[:]))
	if n > max {
		return nil, ErrSize
	}
	p := make([]byte, n)
	_, e := r.Read(p)
	return p, e
}
