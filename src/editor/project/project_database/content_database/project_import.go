package content_database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/fbx"
	"kaijuengine.com/vfx"
)

// ProjectImport is a read-only snapshot of one source and any companions.
// Everything handed to a converter is read through the same rooted filesystem.
type ProjectImport struct {
	Source, Path, Kind, Revision string
	Dependencies                 []string
	Size                         int64
	root                         *pfs.FileSystem
	inputs                       map[string][]byte // destination -> validated bytes
	existing                     map[string]bool
	manifests                    map[string][]byte
	replacement                  *meshReplacement
}

const importBudget = 256 << 20

// SourceText returns exactly the snapshot submitted to the converter.
func (p *ProjectImport) SourceText() string { return string(p.inputs[p.Path]) }

func PlanProjectImport(root *pfs.FileSystem, source, destination string) (*ProjectImport, error) {
	return PlanProjectImportContext(context.Background(), root, source, destination)
}

func PlanProjectImportContext(ctx context.Context, root *pfs.FileSystem, source, destination string) (*ProjectImport, error) {
	return planProjectImport(ctx, root, source, destination, nil)
}

func planProjectImport(ctx context.Context, root *pfs.FileSystem, source, destination string, replacement *meshReplacement) (*ProjectImport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := ValidateSourcePath(root, source); err != nil {
		return nil, err
	}
	if destination == "" {
		destination = source
		if !inContent(source) {
			destination = path.Join(pfs.ContentFolder, path.Base(source))
		}
	}
	if !inContent(destination) || !strings.EqualFold(path.Ext(source), path.Ext(destination)) {
		return nil, errors.New("import path must be under Content and keep the source extension")
	}
	cat, ok := selectCategoryForFile(source)
	if !ok {
		return nil, CategoryNotFoundError{Path: source}
	}
	plan := &ProjectImport{
		Source: source, Path: destination, Kind: cat.TypeName(), root: root, replacement: replacement,
		inputs: map[string][]byte{}, existing: map[string]bool{},
		manifests: map[string][]byte{}, Dependencies: []string{},
	}
	if err := plan.add(source, destination); err != nil {
		return nil, err
	}
	if err := plan.companions(ctx); err != nil {
		return nil, err
	}
	h := sha256.New()
	for _, files := range []map[string][]byte{plan.inputs, plan.manifests} {
		for _, name := range slices.Sorted(maps.Keys(files)) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			fmt.Fprintf(h, "%q %t %x\n", name, plan.existing[name], sha256.Sum256(files[name]))
		}
	}
	plan.Revision = fmt.Sprintf("%x", h.Sum(nil))
	return plan, nil
}

func (p *ProjectImport) add(source, dest string) error {
	if _, ok := p.inputs[dest]; ok {
		return nil
	}
	if len(p.inputs) >= 256 {
		return errors.New("too many companion files")
	}
	if err := ValidateSourcePath(p.root, source); err != nil {
		return err
	}
	if err := ValidateSourcePath(p.root, dest); err != nil {
		return err
	}
	f, err := p.root.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil {
		return err
	} else if info.Size() > importBudget-p.Size {
		return errors.New("import exceeds 256 MiB")
	}
	raw, err := io.ReadAll(io.LimitReader(f, importBudget-p.Size+1))
	if err != nil {
		return err
	}
	p.Size += int64(len(raw))
	if p.Size > importBudget {
		return errors.New("import exceeds 256 MiB")
	}
	if err := validateImport(source, raw); err != nil {
		return fmt.Errorf("invalid %s: %w", source, err)
	}
	if p.replacement != nil && dest == p.Path {
		old, err := p.root.ReadFile(dest)
		if err != nil {
			return err
		}
		p.replacement.previous = sha256.Sum256(old)
		p.existing[dest] = true
	} else if source == dest {
		p.existing[dest] = true
	} else if info, err := p.root.Stat(dest); err == nil {
		if info.Size() != int64(len(raw)) {
			return fmt.Errorf("destination conflict: %s", dest)
		}
		old, err := p.root.ReadFile(dest)
		if err != nil {
			return err
		}
		if !bytes.Equal(old, raw) {
			return fmt.Errorf("destination conflict: %s", dest)
		}
		p.existing[dest] = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	dir := path.Dir(dest)
	if err := regularProjectFile(p.root, ManifestPath(dir)); err != nil {
		return err
	}
	m, err := ReadManifest(p.root, dir)
	if err != nil {
		return err
	}
	for name := range m.Files {
		if strings.EqualFold(name, path.Base(dest)) && (name != path.Base(dest) || !p.existing[dest]) {
			return fmt.Errorf("manifest already reserves %s", dest)
		}
	}
	for ; inContent(dir); dir = path.Dir(dir) {
		key := ManifestPath(dir)
		if _, ok := p.manifests[key]; ok {
			break
		}
		manifest, err := optionalBytes(p.root, key)
		if err != nil {
			return err
		}
		p.manifests[key] = manifest
	}
	p.inputs[dest] = raw
	if dest != p.Path {
		p.Dependencies = append(p.Dependencies, dest)
	}
	return nil
}

func validateImport(name string, data []byte) error {
	if len(data) == 0 {
		return errors.New("empty file")
	}
	switch ext := strings.ToLower(path.Ext(name)); ext {
	case ".ktx":
		_, err := textureData(ext, data)
		return err
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp":
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return err
		}
		if ext == ".jpg" {
			ext = ".jpeg"
		}
		if "."+format != ext || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 64<<20 {
			return errors.New("texture format mismatch or dimensions exceed 64 megapixels")
		}
	case ".svg":
		return validateStaticSVG(data)
	case ".kui":
		_, err := kui.Parse(string(data))
		return err
	case ".atlas":
		_, err := DecodeAtlas(data, "")
		return err
	case ".sprite":
		_, err := visual2d.DecodeSprite(data, "")
		return err
	case ".html", ".css", ".obj":
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return errors.New("invalid UTF-8 text")
		}
	case ".material":
		var m *rendering.MaterialData
		if err := json.Unmarshal(data, &m); err != nil || m == nil {
			return errors.New("expected a material object")
		}
		if m.Program != nil {
			if err := m.ValidateProgram(); err != nil {
				return err
			}
		}
		refs := []string{m.Shader, m.MotionShader, m.RenderPass, m.ShaderPipeline, m.PrepassMaterial}
		for _, v := range m.Textures {
			refs = append(refs, v.Texture)
		}
		for _, v := range m.ViewModeOverrides {
			refs = append(refs, v)
		}
		return validateReferences(refs)
	case ".vfx":
		report, err := vfx.Validate(data)
		if err != nil {
			return err
		}
		return validateReferences(append(report.Textures, report.Meshes...))
	case ".wav":
		if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
			return errors.New("invalid WAV header")
		}
	case ".ogg":
		if !bytes.HasPrefix(data, []byte("OggS")) {
			return errors.New("invalid OGG header")
		}
	case ".mp3":
		if !bytes.HasPrefix(data, []byte("ID3")) && (len(data) < 4 || data[0] != 0xff || data[1]&0xe0 != 0xe0) {
			return errors.New("invalid MP3 header")
		}
	case ".gltf", ".glb", ".bin", ".fbx":
		// Mesh structure is validated by the converter at commit.
	default:
		return errors.New("unsupported automation import format")
	}
	return nil
}

func validateReferences(refs []string) error {
	for _, ref := range refs {
		if ref == "" {
			continue
		}
		for _, part := range strings.Split(ref, "/") {
			if !validName(part) {
				return fmt.Errorf("expected a local asset reference: %q", ref)
			}
		}
	}
	return nil
}

// SVG is a pass-through source, so only accept static markup with local
// fragment references. No external documents, scripts or event handlers.
func validateStaticSVG(data []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	found := false
	for {
		t, err := dec.Token()
		if err == io.EOF && found {
			return nil
		}
		if err != nil {
			return err
		}
		switch v := t.(type) {
		case xml.StartElement:
			if depth == 0 {
				if found || v.Name.Local != "svg" {
					return errors.New("expected a single SVG root")
				}
				found = true
			}
			depth++
			switch strings.ToLower(v.Name.Local) {
			case "script", "style", "foreignobject", "animate", "set":
				return errors.New("expected a static SVG")
			}
			for _, a := range v.Attr {
				k := strings.ToLower(a.Name.Local)
				value := strings.TrimSpace(a.Value)
				if strings.HasPrefix(k, "on") || k == "src" || k == "href" && !strings.HasPrefix(value, "#") || strings.Contains(strings.ToLower(value), "url(") && !strings.HasPrefix(value, "url(#") {
					return fmt.Errorf("unsupported SVG attribute %s", k)
				}
			}
		case xml.EndElement:
			depth--
		case xml.Directive:
			return errors.New("unsupported SVG directive")
		case xml.ProcInst:
			if v.Target != "xml" {
				return errors.New("unsupported SVG processing instruction")
			}
		}
	}
}

// Parse the same document as the native converter before permitting it to
// resolve a buffer/image URI. Reject traversal after URL decoding, too.
func (p *ProjectImport) companions(ctx context.Context) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("invalid model %s: %v", p.Source, v)
		}
	}()
	var doc map[string]any
	switch strings.ToLower(path.Ext(p.Source)) {
	case ".fbx":
		return p.fbxCompanions(ctx)
	case ".glb":
		doc, _, err = meshFastGLBChunks(p.inputs[p.Path])
	case ".gltf":
		doc, err = meshFastDecodeJSON(p.inputs[p.Path])
	default:
		return nil
	}
	if err != nil {
		return err
	}
	for _, section := range []string{"buffers", "images"} {
		for _, entry := range meshFastArrayField(doc, section) {
			if err := ctx.Err(); err != nil {
				return err
			}
			object, _ := meshFastMap(entry)
			uri, _ := meshFastStringField(object, "uri")
			if uri == "" || strings.HasPrefix(uri, "data:") {
				continue
			}
			rel, err := url.PathUnescape(uri)
			if err != nil || !fs.ValidPath(rel) || strings.ContainsAny(rel, "\\:") {
				return fmt.Errorf("invalid companion URI %q", uri)
			}
			if section == "buffers" {
				if !strings.EqualFold(path.Ext(rel), ".bin") {
					return errors.New("expected a .bin companion")
				}
			} else if cat, ok := selectCategoryForFile(rel); !ok || cat.TypeName() != "Texture" {
				return fmt.Errorf("expected a texture companion: %s", rel)
			}
			src := path.Join(path.Dir(p.Source), rel)
			dst := path.Join(path.Dir(p.Path), rel)
			if err := p.add(src, dst); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *ProjectImport) fbxCompanions(ctx context.Context) error {
	doc, err := fbx.Parse(p.inputs[p.Path])
	if err != nil {
		return err
	}
	res, err := fbx.ToLoadResultWithPath(doc, path.Base(p.Path))
	if err != nil {
		return err
	}
	for _, mesh := range res.Meshes {
		for _, rel := range mesh.Textures {
			if err := ctx.Err(); err != nil {
				return err
			}
			if strings.HasPrefix(rel, "embedded_") {
				continue
			}
			cat, ok := selectCategoryForFile(rel)
			if !ok || cat.TypeName() != "Texture" || !fs.ValidPath(rel) || strings.ContainsAny(rel, "\\:") {
				return fmt.Errorf("invalid FBX texture path %q", rel)
			}
			if err := p.add(path.Join(path.Dir(p.Source), rel), path.Join(path.Dir(p.Path), rel)); err != nil {
				return err
			}
		}
	}
	slices.Sort(p.Dependencies)
	return nil
}
