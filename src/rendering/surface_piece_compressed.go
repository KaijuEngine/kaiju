//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"unsafe"

	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/firsthit"
)

// Keep the fixed row table in RAM and spool the variable payload in order.
// The normal player can rebuild without an exported file. No lamp, pose,
// light or material data is read or written by this builder.
func (p *piecePreparation) compressedRows(parts []charts.Placement, l charts.Layout, a *charts.PieceAtlas, basis []firsthit.Query, n int, upload func(int, func([]uint32) error) error) (result error) {
	const limit = 60_000_000 / 4
	if n < 1 || n > pieceTexelLimit {
		return errors.New("invalid compressed row count")
	}
	if p.reader != nil {
		var words uint32
		if err := binary.Read(p.reader, binary.LittleEndian, &words); err != nil {
			return err
		}
		if words > uint32(limit-2*n) {
			return errors.New("compressed transfer capacity exceeded")
		}
		if err := upload(int(words), p.readPacketRows); err != nil {
			return err
		}
		return p.finishPacketRead()
	}
	if a == nil || len(a.Queries) != n {
		return errors.New("missing packet queries")
	}
	f, err := os.CreateTemp("", "kaiju-visibility-*.tmp")
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, f.Close(), os.Remove(f.Name())) }()
	table := make([]uint32, n)
	out := bufio.NewWriterSize(f, 64<<10)
	var words int
	var buf [136]uint32
	err = charts.WritePacketBatches(parts, l, a, basis, 128, func(first int, batch []uint32) error {
		for len(batch) > 0 {
			code, count, err := charts.EncodePacketRow(batch[:128], buf[:])
			if err != nil {
				return err
			}
			if words+count > limit-2*n {
				return errors.New("compressed transfer capacity exceeded")
			}
			table[first] = code | uint32(words)
			if _, err = out.Write(unsafe.Slice((*byte)(unsafe.Pointer(&buf[0])), count*4)); err != nil {
				return err
			}
			words += count
			first++
			batch = batch[128:]
		}
		if p.writer != nil {
			fmt.Fprintf(os.Stderr, "KAIJU_PACKET_BUILD rows=%d total=%d payloadBytes=%d\n", first, n, words*4)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err = out.Flush(); err != nil {
		return err
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if p.writer != nil {
		if err = binary.Write(p.writer, binary.LittleEndian, uint32(words)); err != nil {
			return err
		}
		if _, err = p.writer.Write(unsafe.Slice((*byte)(unsafe.Pointer(&table[0])), n*4)); err != nil {
			return err
		}
		if _, err = io.CopyN(p.writer, f, int64(4*words)); err != nil {
			return err
		}
		if err = p.writer.Flush(); err != nil {
			return err
		}
		if err = p.file.Close(); err != nil {
			return err
		}
		p.file = nil
		fmt.Fprintf(os.Stderr, "KAIJU_GI_PREPARED wrote sha256=%x bytes=%d\n", p.digest.Sum(nil), p.size)
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			return err
		}
	}
	if upload == nil {
		return nil
	} // Offline preparation.
	return upload(words, func(dst []uint32) error {
		if table != nil {
			if len(dst) != n {
				return errors.New("invalid descriptor block")
			}
			copy(dst, table)
			table = nil
			return nil
		}
		if len(dst) == 0 {
			return nil
		}
		_, err := io.ReadFull(f, unsafe.Slice((*byte)(unsafe.Pointer(&dst[0])), len(dst)*4))
		return err
	})
}
