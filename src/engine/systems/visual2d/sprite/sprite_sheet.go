/******************************************************************************/
/* sprite_sheet.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package sprite

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/klib"
	"kaijuengine.com/klib/streaming"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

type SpriteSheetFrame struct {
	Hold      int32
	Rectangle matrix.Vec4
}

type SpriteSheetClip struct {
	Name   string
	Frames []SpriteSheetFrame
}

type SpriteSheet struct {
	Clips map[string]SpriteSheetClip
}

func (s *SpriteSheet) IsValid() bool { return len(s.Clips) > 0 }
func (s *SpriteSheet) FirstClip() SpriteSheetClip {
	if s.IsValid() {
		return s.Clips[slices.Sorted(maps.Keys(s.Clips))[0]]
	}
	return SpriteSheetClip{}
}

func NewSheetFromClips(clips []SpriteSheetClip) SpriteSheet {
	defer tracing.NewRegion("sprite.NewSheetFromClips").End()
	sheet := SpriteSheet{Clips: make(map[string]SpriteSheetClip, len(clips))}
	for i := range clips {
		sheet.AddClip(clips[i])
	}
	return sheet
}

func NewSheetFromJson(jsonStr string) (SpriteSheet, error) {
	defer tracing.NewRegion("sprite.ReadSpriteSheetData").End()
	sheet := SpriteSheet{
		Clips: make(map[string]SpriteSheetClip),
	}
	clipList := []SpriteSheetClip{}
	err := klib.JsonDecode(json.NewDecoder(strings.NewReader(jsonStr)), &clipList)
	if err != nil {
		return sheet, err
	}
	return NewSheetFromClips(clipList), nil
}

func NewSheetFromBin(bin []byte) (SpriteSheet, error) {
	defer tracing.NewRegion("sprite.NewSheetFromBin").End()
	stream := bytes.NewReader(bin)
	var clipCount int32
	if err := streaming.StreamRead(stream, &clipCount); err != nil || clipCount < 0 || int(clipCount) > stream.Len()/8 {
		return SpriteSheet{}, errors.New("invalid sprite clip count")
	}
	sheet := SpriteSheet{Clips: make(map[string]SpriteSheetClip)}
	for range clipCount {
		clip := SpriteSheetClip{}
		var nameSize, frameCount int32
		if err := streaming.StreamRead(stream, &nameSize); err != nil || nameSize < 0 || int(nameSize) > stream.Len() {
			return SpriteSheet{}, errors.New("invalid sprite clip name size")
		}
		name := make([]byte, nameSize)
		if _, err := stream.Read(name); err != nil {
			return SpriteSheet{}, err
		}
		clip.Name = string(name)
		if err := streaming.StreamRead(stream, &frameCount); err != nil || frameCount < 0 || int(frameCount) > stream.Len()/binary.Size(SpriteSheetFrame{}) {
			return SpriteSheet{}, errors.New("invalid sprite frame count")
		}
		clip.Frames = make([]SpriteSheetFrame, frameCount)
		if err := binary.Read(stream, binary.LittleEndian, clip.Frames); err != nil {
			return SpriteSheet{}, err
		}
		sheet.Clips[clip.Name] = clip
	}
	return sheet, nil
}

func (s *SpriteSheet) AddClip(clip SpriteSheetClip) {
	if s.Clips == nil {
		s.Clips = make(map[string]SpriteSheetClip)
	}
	s.Clips[clip.Name] = clip
}

func (s *SpriteSheet) ToJson() (string, error) {
	defer tracing.NewRegion("SpriteSheet.ToJson").End()
	clips := s.clipsSlice()
	out, err := json.Marshal(clips)
	return string(out), err
}

func (s *SpriteSheet) ToBin() ([]byte, error) {
	defer tracing.NewRegion("SpriteSheet.ToBin").End()
	clips := s.clipsSlice()
	stream := bytes.NewBuffer(nil)
	err := streaming.StreamWrite(stream, int32(len(clips)))
	for i := 0; i < len(clips) && err == nil; i++ {
		err = streaming.StreamWrite(stream,
			clips[i].Name,
			int32(len(clips[i].Frames)),
		)
		for j := 0; j < len(clips[i].Frames) && err == nil; j++ {
			f := &clips[i].Frames[j]
			err = streaming.StreamWrite(stream,
				f.Hold,
				f.Rectangle.X(),
				f.Rectangle.Y(),
				f.Rectangle.Z(),
				f.Rectangle.W(),
			)
		}
	}
	return stream.Bytes(), err
}

func (f SpriteSheetFrame) UVs(texSize matrix.Vec2) matrix.Vec4 {
	defer tracing.NewRegion("SpriteSheetFrame.UVs").End()
	w := texSize.Width()
	h := texSize.Height()
	bh := matrix.Float(f.Rectangle.Height()) / h
	return matrix.NewVec4(matrix.Float(f.Rectangle.X())/w, 1.0-matrix.Float(f.Rectangle.Y())/h-bh,
		matrix.Float(f.Rectangle.Width())/w, bh)
}

func (s *SpriteSheet) clipsSlice() []SpriteSheetClip {
	defer tracing.NewRegion("SpriteSheet.clipsSlice").End()
	clips := make([]SpriteSheetClip, 0, len(s.Clips))
	for _, key := range slices.Sorted(maps.Keys(s.Clips)) {
		clips = append(clips, s.Clips[key])
	}
	return clips
}
