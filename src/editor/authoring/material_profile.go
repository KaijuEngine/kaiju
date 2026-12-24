// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"encoding/base64"
	"fmt"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	m "kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type StageCost struct {
	Instructions int            `json:"instructions"`
	Samples      int            `json:"textureSamples"`
	Operations   map[string]int `json:"operations"`
}
type WireCost struct {
	Stage   m.Stage  `json:"stage"`
	Op      string   `json:"operation"`
	Origins []string `json:"origins"`
}
type ImageCost struct {
	Parameter string `json:"parameter"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Mips      int    `json:"mips"`
	Bytes     int64  `json:"bytes"`
	Format    string `json:"format"`
	Storage   string `json:"storage,omitempty"`
}
type MaterialCost struct {
	Profile      string                 `json:"profile"`
	Stages       map[m.Stage]*StageCost `json:"stages"`
	Wires        []WireCost             `json:"wires"`
	Instructions int                    `json:"instructions"`
	Samples      int                    `json:"textureSamples"`
	Instance     int                    `json:"instanceBytes"`
	Slots        int                    `json:"samplers"`
	Textures     []ImageCost            `json:"textures"`
	Bytes        int64                  `json:"textureBytes"`
	Traffic      int                    `json:"textureBytesPerEvaluation"`
	Programs     map[string]int         `json:"cookedBytes,omitempty"`
	Budget       ms.Budget              `json:"budget"`
	Warnings     []string               `json:"warnings"`
	Suggestions  []string               `json:"suggestions"`
}

// The inspector can refresh on every gesture. Decode headers only, even for
// large project images or a temporary in-memory bake.
func (d *Document) textureHeader(key string) (int, int, string, error) {
	if textures.IsEmbeddedBaked(key) {
		_, encoded, _ := strings.Cut(key, ":")
		return textures.BakedHeader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(encoded)))
	}
	if d == nil || d.Files == nil || d.Cache == nil {
		return 0, 0, "", fmt.Errorf("no texture database")
	}
	var path string
	switch key {
	case assets.TextureSquare, assets.TextureBlankSquare, assets.TexturePBRDefaultNormal, assets.TexturePBRDefaultMetallicRough:
		path = pfs.StockFolder + "/" + key
	default:
		cc, err := d.Cache.Read(ms.TextureID(key))
		if err != nil || cc.Missing || !cc.IsTexture() {
			return 0, 0, "", fmt.Errorf("missing texture %s", key)
		}
		path = cc.ContentPath()
		if cc.Config.Type == "SVG" {
			doc, err := db.ReadSVG(d.Files, path)
			if err != nil {
				return 0, 0, "", err
			}
			w, h, err := doc.RasterSize(0, 0)
			return w, h, "rgba8", err
		}
	}
	f, err := d.Files.Open(path)
	if err != nil {
		return 0, 0, "", err
	}
	defer f.Close()
	w, h, format, err := textures.BakedHeader(f)
	// Ordinary PNGs go through the editor's color loader. Packed grayscale
	// data has a separate cache identity and a replicated red channel.
	if format == "r8" && !strings.HasPrefix(key, textures.BakedData) && !strings.HasSuffix(strings.ToLower(path), ".ktx") {
		format = "rgba8"
	}
	return w, h, format, err
}

func (d *Document) effectiveFilter(id, requested string) string {
	if d != nil && d.Cache != nil && !textures.IsEmbeddedBaked(id) && !strings.HasPrefix(id, textures.BakedData) {
		if cc, err := d.Cache.Read(id); err == nil && cc.Filter() != "" {
			requested = cc.Filter()
		}
	}
	if strings.EqualFold(requested, "nearest") {
		return "nearest"
	}
	return "linear"
}

func (d *Document) MaterialProfile(s ms.State, p m.Program, profile string, cooked *rendering.MaterialProgram) (MaterialCost, error) {
	c := MaterialCost{Profile: profile, Stages: map[m.Stage]*StageCost{}}
	b, err := s.Budget(profile)
	if err != nil {
		return c, err
	}
	c.Budget = b
	l, err := p.RendererLayout()
	if err != nil {
		return c, err
	}
	fields := []rendering.ShaderProperty{}
	for _, a := range l.Attributes {
		fields = append(fields, rendering.ShaderProperty{ID: a.Name, Type: a.Type, Location: a.Location})
	}
	record, err := rendering.MaterialRecord(fields)
	if err != nil {
		return c, err
	}
	c.Instance = int(record.Stride)
	c.Slots = len(l.Samplers)
	if cooked != nil {
		c.Programs = map[string]int{}
		for name, pass := range map[string]*rendering.MaterialModule{"surface": &cooked.Surface, "uniformSurface": cooked.UniformSurface, "shadow": cooked.Shadow, "picking": cooked.Picking, "motion": cooked.Motion} {
			if pass != nil {
				c.Programs[name] = len(pass.Vertex) + len(pass.Fragment)
			}
		}
	}
	type binding struct{ asset, filter string }
	pixelBytes := map[binding]int{}
	for _, slot := range l.Samplers {
		id := slot.Texture.Asset
		key := binding{id, d.effectiveFilter(id, slot.Sampler.Asset)}
		if pixelBytes[key] != 0 {
			continue
		}
		t := ImageCost{Parameter: slot.Texture.Name, Format: "Unknown"}
		pixelBytes[key] = 4
		width, height, format, err := d.textureHeader(id)
		if err == nil {
			t.Width, t.Height = width, height
			t.Storage = format
			t.Format = strings.ToUpper(format)
			if strings.HasSuffix(format, "8") {
				t.Format += " UNORM"
			}
			pixelBytes[key] = textures.BakedPixelBytes(format)
			for w, h := t.Width, t.Height; ; w, h = max(1, w/2), max(1, h/2) {
				t.Mips++
				t.Bytes += int64(w) * int64(h) * int64(pixelBytes[key])
				if w == 1 && h == 1 {
					break
				}
			}
		} else {
			c.Warnings = append(c.Warnings, "Unknown texture dimensions: "+t.Parameter)
		}
		c.Bytes += t.Bytes
		c.Textures = append(c.Textures, t)
	}
	for _, mod := range p.Modules {
		stage := &StageCost{Operations: map[string]int{}}
		c.Stages[mod.Stage] = stage
		for _, ins := range mod.Instructions {
			c.Instructions++
			stage.Instructions++
			stage.Operations[ins.Op]++
			c.Wires = append(c.Wires, WireCost{mod.Stage, ins.Op, ins.Origins})
			switch ins.Op {
			case "sample", "sample_level", "scene_color", "scene_depth":
				c.Samples++
				stage.Samples++
				traffic := 4
				if ins.Op == "scene_color" {
					traffic = 8
				}
				if len(ins.Args) > 1 {
					sampler := mod.Instructions[ins.Args[1]]
					texture := ms.Parameter(&s.Doc, mod.Instructions[ins.Args[0]].Name)
					if param := ms.Parameter(&s.Doc, sampler.Name); texture != nil && param != nil {
						filter := d.effectiveFilter(texture.Asset, param.Asset)
						if n := pixelBytes[binding{texture.Asset, filter}]; n != 0 {
							traffic = n
						}
						if filter != "nearest" {
							traffic *= 4
						}
					}
				}
				c.Traffic += traffic
			}
		}
	}
	for _, item := range []struct {
		desc         string
		value, limit int64
	}{
		{"instructions", int64(c.Instructions), int64(b.Instructions)}, {"samples", int64(c.Samples), int64(b.Samples)}, {"instance bytes", int64(c.Instance), int64(b.InstanceBytes)}, {"texture bytes", c.Bytes, int64(b.TextureMiB) << 20},
	} {
		if item.value > item.limit {
			c.Warnings = append(c.Warnings, fmt.Sprintf("%s %d > %d", item.desc, item.value, item.limit))
		}
	}
	if c.Samples > 1 {
		c.Suggestions = append(c.Suggestions, "Pack raw mask channels with matching UVs and filters.")
	}
	if c.Bytes > int64(b.TextureMiB)<<20 {
		c.Suggestions = append(c.Suggestions, "Reduce the largest data texture and compare at game distance.")
	}
	if len(ms.Layers(s.Doc)) > 0 {
		c.Suggestions = append(c.Suggestions, "Compare without an optional layer. Check gameplay tracks before approval.")
	}
	for _, stage := range c.Stages {
		if stage.Operations["noise"]+stage.Operations["smoothstep"]+stage.Operations["pow"] > 0 {
			c.Suggestions = append(c.Suggestions, "Bake static UV patterns or a single-axis response into a lookup texture.")
			break
		}
	}
	return c, nil
}

// Validate generated texture keys through the same decoder as runtime.
func CheckEmbeddedTexture(key string) error {
	raw, err := textures.EmbeddedBaked(key)
	if err != nil {
		return err
	}
	_, err = textures.ReadBaked(raw)
	return err
}
