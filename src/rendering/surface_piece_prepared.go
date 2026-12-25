//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
)

// One explicitly selected research artifact, never a global cache. The file
// describes unlit geometry. It has no camera, light or material fields.
// Bump this key if contact rules, link generation, sample order or the
// serialized representation changes.
const piecePreparationVersion = "kaiju/exposed-32/1"
const maxPiecePreparation = 40_000_000

// Linker-selected research recipe. Keep the control and its prepared
// geometry files independently runnable.
var planarPieceOption string
var conformingRingOption string

func pieceGeometryKey(parts []charts.Placement) [32]byte {
	h := sha256.New()
	io.WriteString(h, piecePreparationVersion)
	for _, p := range parts {
		binary.Write(h, binary.LittleEndian, [2]uint64{uint64(len(p.Positions)), uint64(len(p.Indices))})
		for i := 0; i < len(p.Positions); i += 4096 {
			binary.Write(h, binary.LittleEndian, p.Positions[i:min(i+4096, len(p.Positions))])
		}
		for i := 0; i < len(p.Indices); i += 16384 {
			binary.Write(h, binary.LittleEndian, p.Indices[i:min(i+16384, len(p.Indices))])
		}
	}
	var key [32]byte
	h.Sum(key[:0])
	return key
}

type piecePreparation struct {
	flux       bool
	bands      bool
	intervals  bool
	packet     bool
	compressed bool
	file       *os.File
	writer     *bufio.Writer
	reader     *bufio.Reader
	digest     hash.Hash
	expected   string
	size       int64
}

func (p *piecePreparation) close() {
	if p.file != nil {
		p.file.Close()
		p.file = nil
	}
}

func (p *piecePreparation) Write(data []byte) (int, error) {
	if p.size+int64(len(data)) > p.capacity() {
		return 0, errors.New("piece preparation capacity exceeded")
	}
	n, err := p.file.Write(data)
	p.size += int64(n)
	p.digest.Write(data[:n])
	return n, err
}

func (p *piecePreparation) open(parts []charts.Placement, save, load, expected string) error {
	// Capture the exact placement order for the offline geometry builder.
	// Never replace a file or allow a relative path inside game content.
	if path := os.Getenv("KAIJU_GI_EXPORT_PLACEMENTS"); path != "" {
		if !filepath.IsAbs(path) {
			return errors.New("invalid placement export path")
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		err = json.NewEncoder(f).Encode(parts)
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return errors.Join(err, closeErr)
		}
	}
	if save == "" && load == "" && expected == "" {
		return nil
	}
	if (save != "" && (load != "" || expected != "" || !filepath.IsAbs(save))) || (save == "" && (!filepath.IsAbs(load) || len(expected) != 64)) {
		return errors.New("invalid piece preparation options")
	}
	key := pieceGeometryKey(parts)
	if p.bands {
		key = sha256.Sum256(append(key[:], "band-flux/1"...))
		if planarPieceOption == "1" || planarPieceOption == "2" || planarPieceOption == "3" {
			key = sha256.Sum256(append(key[:], ("planar/" + planarPieceOption)...))
		}
	} else if p.flux {
		key = sha256.Sum256(append(key[:], "swept-flux/1"...))
	} else if p.intervals {
		key = sha256.Sum256(append(key[:], "intervals/1"...))
	} else if p.compressed {
		key = sha256.Sum256(append(key[:], "compressed/1"...))
	} else if p.packet {
		key = sha256.Sum256(append(key[:], "packet/1"...))
	}
	p.digest = sha256.New()
	if save != "" {
		f, err := os.OpenFile(save, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		p.file = f
		p.writer = bufio.NewWriterSize(p, 64*1024)
		_, err = p.writer.Write(key[:])
		return err
	}
	f, err := os.Open(load)
	if err != nil {
		return err
	}
	p.file = f
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() < 32 || st.Size() > p.capacity() {
		return errors.New("invalid piece preparation size")
	}
	p.size, p.expected = st.Size(), expected
	if _, err = io.CopyN(p.digest, f, p.size); err != nil || fmt.Sprintf("%x", p.digest.Sum(nil)) != expected {
		return errors.New("piece preparation digest mismatch")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	p.digest.Reset()
	p.reader = bufio.NewReaderSize(io.TeeReader(io.LimitReader(f, p.size), p.digest), 64*1024)
	var got [32]byte
	if _, err = io.ReadFull(p.reader, got[:]); err != nil {
		return err
	}
	if got != key {
		// A moved or removed object requires fresh geometry, even during playback.
		p.close()
		*p = piecePreparation{packet: p.packet, compressed: p.compressed, intervals: p.intervals, flux: p.flux, bands: p.bands}
		fmt.Fprintln(os.Stderr, "KAIJU_GI_PREPARED geometry changed, using runtime builder")
	}
	return nil
}

func (p *piecePreparation) atlas(parts []charts.Placement, count int, exposed bool) (charts.PieceAtlas, charts.Layout, error) {
	if p.reader != nil {
		read := charts.ReadPrepared
		if p.bands {
			read = charts.ReadBandPrepared
		}
		a, err := read(p.reader, count)
		if err == nil && p.bands && planarPieceOption == "3" {
			if conformingRingOption == "1" {
				a.MatchRing()
			}
			err = a.PrepareFans(parts, charts.Layout{}, p.reader, nil)
		}
		return a, charts.Layout{}, err
	}
	l, err := charts.BuildCompact(parts, 512, 256, 4)
	if err != nil {
		return charts.PieceAtlas{}, l, err
	}
	build := charts.BuildPieceAtlas
	if p.bands {
		build = charts.BuildBandPieceAtlas
		if planarPieceOption == "1" || planarPieceOption == "2" || planarPieceOption == "3" {
			build = charts.BuildPlanarPieceAtlas
			if planarPieceOption == "2" || planarPieceOption == "3" {
				build = charts.BuildSeparatedPieceAtlas
				if (runtimeHitOption == "8" || runtimeHitOption == "9") && planarPieceOption == "3" {
					build = charts.BuildProjectedPieceAtlas
				} else if (runtimeHitOption == "3" || runtimeHitOption == "4" || runtimeHitOption == "5" || runtimeHitOption == "6" || runtimeHitOption == "7") && planarPieceOption == "3" {
					build = charts.BuildPrivatePieceAtlas
				}
			}
		}
	} else if p.flux {
		build = charts.BuildSweptPieceAtlas
	} else if exposed {
		build = charts.BuildExposedPieceAtlas
	}
	a, err := build(parts, l)
	if err == nil && p.writer != nil {
		if p.bands {
			err = a.WriteBandPrepared(p.writer)
		} else {
			err = a.WritePrepared(p.writer)
		}
	}
	if err == nil && p.bands && planarPieceOption == "3" {
		var out io.Writer
		if p.writer != nil {
			out = p.writer
		}
		if conformingRingOption == "1" {
			a.MatchRing()
		}
		if runtimeHitOption == "9" && out == nil {
			err = a.PreparePolarFans(parts, l, firsthit.FlexibleRows)
		} else if flexibleRuntimeHits() && out == nil {
			err = a.PreparePrivateFans(parts, l, firsthit.FlexibleRows)
		} else {
			err = a.PrepareFans(parts, l, nil, out)
		}
	}
	return a, l, err
}

func (p *piecePreparation) basis(parts []charts.Placement, l charts.Layout) ([]firsthit.Query, error) {
	if p.reader != nil {
		var n uint32
		if err := binary.Read(p.reader, binary.LittleEndian, &n); err != nil || n == 0 || n > 65535 {
			return nil, errors.New("invalid piece basis size")
		}
		q := make([]firsthit.Query, n)
		return q, binary.Read(p.reader, binary.LittleEndian, q)
	}
	limit := 65535
	if p.intervals {
		limit = 16384
	}
	q, err := charts.BuildPieceDonors(parts, l, limit)
	if err == nil && p.writer != nil {
		if err = binary.Write(p.writer, binary.LittleEndian, uint32(len(q))); err == nil {
			err = binary.Write(p.writer, binary.LittleEndian, q)
		}
	}
	return q, err
}

func (p *piecePreparation) transfer(faces []incident.Triangle, m []firsthit.MaterialFace, q, basis []firsthit.Query) (*firsthit.Transfer, error) {
	if p.reader != nil {
		x, err := firsthit.ReadPieceTransfer(p.reader, faces, m, q, basis)
		if err != nil {
			return nil, err
		}
		if _, err = p.reader.ReadByte(); err != io.EOF || fmt.Sprintf("%x", p.digest.Sum(nil)) != p.expected {
			return nil, errors.New("piece preparation changed or trailing bytes")
		}
		fmt.Fprintf(os.Stderr, "KAIJU_GI_PREPARED loaded sha256=%s bytes=%d\n", p.expected, p.size)
		return x, nil
	}
	x, err := firsthit.NewPieceTransfer(faces, m, q, basis)
	if err == nil && p.writer != nil {
		if err = x.WritePieceLinks(p.writer); err != nil {
			return nil, err
		}
		if err = p.writer.Flush(); err != nil {
			return nil, err
		}
		if err = p.file.Close(); err != nil {
			return nil, err
		}
		p.file = nil
		fmt.Fprintf(os.Stderr, "KAIJU_GI_PREPARED wrote sha256=%x bytes=%d\n", p.digest.Sum(nil), p.size)
	}
	return x, err
}

func (p *piecePreparation) capacity() int64 {
	if p.packet || p.compressed {
		return 86_000_000
	}
	return maxPiecePreparation
}

func (p *piecePreparation) readPacketRows(dst []uint32) error {
	if len(dst) == 0 {
		return nil
	}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&dst[0])), 4*len(dst))
	_, err := io.ReadFull(p.reader, raw)
	return err
}

func (p *piecePreparation) finishPacketRead() error {
	if _, err := p.reader.ReadByte(); err != io.EOF || fmt.Sprintf("%x", p.digest.Sum(nil)) != p.expected {
		return errors.New("packet preparation changed or trailing bytes")
	}
	fmt.Fprintf(os.Stderr, "KAIJU_GI_PREPARED loaded sha256=%s bytes=%d\n", p.expected, p.size)
	return nil
}

func (p *piecePreparation) packetRows(parts []charts.Placement, l charts.Layout, a *charts.PieceAtlas, basis []firsthit.Query, stride int, dst []uint32) error {
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&dst[0])), 4*len(dst))
	var progress func(int)
	if p.writer != nil {
		progress = func(i int) { fmt.Fprintf(os.Stderr, "KAIJU_PACKET_BUILD rows=%d total=%d\n", i, len(a.Queries)) }
	}
	if err := charts.FillPacketRows(parts, l, a, basis, stride, dst, progress); err != nil {
		return err
	}
	return p.finishRows(raw)
}

// Preserve the flat unlit file format. Read and write pages directly,
// avoiding a second full-size concatenation during preparation and load.
func (p *piecePreparation) intervalPages(parts []charts.Placement, l charts.Layout, a *charts.PieceAtlas, basis []firsthit.Query, n int) ([]uint32, [][]uint32, error) {
	const batch = charts.IntervalPageRows
	if p.reader != nil {
		offsets := make([]uint32, n+1)
		if err := p.readPacketRows(offsets); err != nil {
			return nil, nil, err
		}
		if offsets[0] != 0 || offsets[n] > charts.MaxIntervalWords {
			return nil, nil, errors.New("invalid paged interval count")
		}
		for i := range n {
			if offsets[i] > offsets[i+1] || offsets[i+1]-offsets[i] > 512 {
				return nil, nil, errors.New("invalid paged interval row")
			}
		}
		pages := make([][]uint32, (n+batch-1)/batch)
		for j := range pages {
			words := offsets[min(n, (j+1)*batch)] - offsets[j*batch]
			if words == 0 {
				continue
			}
			pages[j] = make([]uint32, words)
			if err := p.readPacketRows(pages[j]); err != nil {
				return nil, nil, err
			}
		}
		return offsets, pages, p.finishPacketRead()
	}
	offsets, pages, err := charts.BuildIntervalPages(parts, l, a, basis, nil)
	if err == nil && p.writer != nil {
		if err = binary.Write(p.writer, binary.LittleEndian, offsets); err != nil {
			return nil, nil, err
		}
		for _, page := range pages {
			raw := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(page))), 4*len(page))
			if _, err = p.writer.Write(raw); err != nil {
				return nil, nil, err
			}
		}
		err = p.finishRows(nil)
	}
	return offsets, pages, err
}

func (p *piecePreparation) intervalRows(parts []charts.Placement, l charts.Layout, a *charts.PieceAtlas, basis []firsthit.Query, n int, device bool) ([]uint32, []uint32, error) {
	if p.reader != nil {
		offsets := make([]uint32, n+1)
		if err := p.readPacketRows(offsets); err != nil {
			return nil, nil, err
		}
		limit := uint32(charts.MaxIntervalWords)
		if p.flux {
			limit = charts.MaxFluxWords
		}
		if offsets[n] > limit {
			return nil, nil, errors.New("invalid interval count")
		}
		rows := make([]uint32, offsets[n])
		if len(rows) > 0 {
			if err := p.readPacketRows(rows); err != nil {
				return nil, nil, err
			}
		}
		return offsets, rows, p.finishPacketRead()
	}
	build := charts.BuildIntervalRows
	if p.flux {
		build = charts.BuildFluxRows
	} else if device {
		build = charts.BuildDeviceIntervalRows
	}
	offsets, rows, err := build(parts, l, a, basis, func(i int) {
		if p.writer != nil && i%1024 == 0 {
			fmt.Fprintf(os.Stderr, "KAIJU_INTERVAL_BUILD rows=%d total=%d\n", i, n)
		}
	})
	if err == nil && p.writer != nil {
		if err = binary.Write(p.writer, binary.LittleEndian, offsets); err == nil {
			err = p.finishRows(unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(rows))), 4*len(rows)))
		}
	}
	return offsets, rows, err
}

func (p *piecePreparation) finishRows(raw []byte) error {
	if p.writer != nil {
		if _, err := p.writer.Write(raw); err != nil {
			return err
		}
		if err := p.writer.Flush(); err != nil {
			return err
		}
		if err := p.file.Close(); err != nil {
			return err
		}
		p.file = nil
		fmt.Fprintf(os.Stderr, "KAIJU_GI_PREPARED wrote sha256=%x bytes=%d\n", p.digest.Sum(nil), p.size)
	}
	return nil
}

func reportPiecePreparation(start time.Time) {
	fmt.Fprintf(os.Stderr, "KAIJU_GI_PREPARED elapsed_us=%d\n", time.Since(start).Microseconds())
}
