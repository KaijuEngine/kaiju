package content_database

import (
	"io"
	"os"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets/svg"
)

// SVG is a self-contained source document. Its ID always resolves to the
// original file, including in a packaged game.
type SVG struct{}

func init()                    { addCategory(SVG{}) }
func (SVG) TypeName() string   { return "SVG" }
func (SVG) ExtNames() []string { return []string{".svg"} }

// ReadSVG reads a bounded, validated snapshot relative to the project root.
func ReadSVG(root *pfs.FileSystem, path string) (*svg.Document, error) {
	data, err := readSVGSource(root.Open, path)
	if err != nil {
		return nil, err
	}
	return svg.Parse(data)
}

func readSVGSource(open func(string) (*os.File, error), path string) ([]byte, error) {
	f, err := open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, svg.MaxSourceBytes+1))
}

func inspectSVG(data []byte, err error) (*svg.Metadata, error) {
	if err != nil {
		return nil, err
	}
	meta, err := svg.Inspect(data)
	if err != nil {
		return nil, err
	}
	return &meta, nil
}

func (SVG) Import(src string, _ *pfs.FileSystem) (ProcessedImport, error) {
	raw, err := readSVGSource(os.Open, src)
	if _, err := inspectSVG(raw, err); err != nil {
		return ProcessedImport{}, err
	}
	return ProcessedImport{Variants: []ImportVariant{{Name: fileNameNoExt(src), Data: raw}}}, nil
}

// SVGMetadata describes the current valid source without retaining the XML.
func (cc CachedContent) SVGMetadata() (svg.Metadata, bool) {
	if cc.svgMetadata == nil {
		return svg.Metadata{}, false
	}
	return *cc.svgMetadata, true
}

func (cc *CachedContent) inspectSVG(root *pfs.FileSystem) {
	cc.svgMetadata, cc.conversionErr = inspectSVG(readSVGSource(root.Open, cc.Path))
}
