package virtual_texture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Asset describes one runtime virtual texture. Stage volumes own the world
// projection, so a single Content asset can be reused in multiple stages.
type Asset struct {
	Version         int    `json:"version"`
	TileSize        int    `json:"tileSize"`
	Border          int    `json:"border"`
	VirtualSide     int    `json:"virtualSide"`
	PhysicalSide    int    `json:"physicalSide"`
	Layout          string `json:"layout"`
	UploadsPerFrame int    `json:"uploadsPerFrame"`
	WriterMode      string `json:"writerMode,omitempty"`
	Adaptive        bool   `json:"adaptive,omitempty"`
	Compression     bool   `json:"compression,omitempty"`
}

const (
	LayoutColorHeight = "color-height"
	LayoutSurface     = "surface"
	LayoutExtended    = "extended"
	WriterAuto        = "auto"
	WriterGPU         = "gpu"
	WriterCPU         = "cpu"
)

func DefaultAsset() Asset {
	return Asset{
		Version: 1, TileSize: 64, Border: 1, VirtualSide: 32, PhysicalSide: 8,
		Layout: LayoutColorHeight, UploadsPerFrame: 8, WriterMode: WriterAuto,
	}
}

// EffectiveWriterMode gives existing version 1 assets automatic selection.
func (a Asset) EffectiveWriterMode() string {
	if a.WriterMode == "" {
		return WriterAuto
	}
	return a.WriterMode
}

// AlignBorder rounds the filter gutter up for 4×4 block compression. Apply
// during authoring only. Disk and runtime validation reject unaligned data.
func (a *Asset) AlignBorder() {
	if a.Compression && a.Border > 0 && a.Border < 8 && a.Border%2 != 0 {
		a.Border++
	}
}

func (a Asset) Validate() error {
	switch {
	case a.Version != 1:
		return fmt.Errorf("unsupported RVT version %d", a.Version)
	case a.EffectiveWriterMode() != WriterAuto && a.WriterMode != WriterGPU && a.WriterMode != WriterCPU:
		return errors.New("RVT writer mode must be auto, gpu or cpu")
	case a.Layout != LayoutColorHeight && a.Layout != LayoutSurface && a.Layout != LayoutExtended:
		return errors.New("RVT layout must be color-height, surface or extended")
	case a.TileSize < 8 || a.TileSize > 256 || a.TileSize&(a.TileSize-1) != 0:
		return errors.New("RVT tile size must be a power of two from 8 to 256")
	case a.Border < 1 || a.Border > 8:
		return errors.New("RVT border must be 1 to 8 texels")
	case a.Compression && a.Border%2 != 0:
		return errors.New("compressed RVT requires an even border for 4×4 blocks")
	case a.VirtualSide < 8 || a.VirtualSide > 512 || a.VirtualSide&(a.VirtualSide-1) != 0:
		return errors.New("RVT virtual side must be a power of two from 8 to 512 tiles")
	case !a.Adaptive && a.VirtualSide > 256:
		return errors.New("enable adaptive tables for more than 256 virtual tiles per side")
	case a.PhysicalSide < 2 || a.PhysicalSide > 32:
		return errors.New("RVT physical side must be 2 to 32 tiles")
	case (a.TileSize+2*a.Border)*a.PhysicalSide > 4096:
		return errors.New("RVT physical atlas exceeds 4096 texels per side")
	case a.UploadsPerFrame < 1 || a.UploadsPerFrame > 1024:
		return errors.New("RVT uploads per frame must be 1 to 1024")
	}
	return nil
}

func EncodeAsset(a Asset) ([]byte, error) {
	if err := a.Validate(); err != nil {
		return nil, err
	}
	return json.MarshalIndent(a, "", "  ")
}

func DecodeAsset(data []byte) (Asset, error) {
	var a Asset
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&a); err != nil {
		return Asset{}, err
	}
	if d.Decode(new(any)) != io.EOF {
		return Asset{}, errors.New("unexpected data after RVT asset")
	}
	a.WriterMode = a.EffectiveWriterMode()
	if err := a.Validate(); err != nil {
		return Asset{}, err
	}
	return a, nil
}

func ReadRVT(id string, db interface{ Read(string) ([]byte, error) }) (Asset, error) {
	data, err := db.Read(id)
	if err != nil {
		return Asset{}, err
	}
	return DecodeAsset(data)
}
