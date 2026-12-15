// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os/exec"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/rendering/textures"
)

func (d *Document) StudioTexture(key string) ([]byte, error) {
	if strings.HasPrefix(key, textures.BakedPNG) {
		return ms.EmbeddedPNG(key)
	}
	if d == nil || d.Cache == nil || d.Files == nil {
		return nil, errors.New("missing texture database")
	}
	cc, err := d.Cache.Read(ms.TextureID(key))
	if err != nil || cc.Config.Type != "Texture" || cc.Missing {
		return nil, fmt.Errorf("missing texture %s", key)
	}
	return d.Files.ReadFile(cc.ContentPath())
}

func BakeImage(ctx context.Context, p m.Program, width, height int) (*image.NRGBA, error) {
	if width < 1 || height < 1 || width > 2048 || height > 2048 || width*height > 65535*64 || p.Domain != m.DomainCompute || len(p.Reflection.Fields)+len(p.Reflection.Resources) != 0 {
		return nil, errors.New("invalid bake dimensions or unbound inputs")
	}
	code, err := p.Emit(m.GLSL{})
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "glslc", "-fshader-stage=compute", "-O", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(code[0].Code)
	var log bytes.Buffer
	cmd.Stderr = &log
	spv, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("compile bake: %w %s", err, log.String())
	}
	words := make([]uint32, 4*width*height)
	if err := offscreen.Run(spv, words, uint32((width*height+63)/64), 1); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i, bits := range words {
		value := math.Float32frombits(bits)
		if !(value >= 0 && value <= 1) {
			return nil, fmt.Errorf("texel %d channel %d (%g) outside linear RGBA8, normalize before baking", i/4, i%4, value)
		}
		out.Pix[i] = byte(value*255 + .5)
	}
	return out, nil
}

func (d *Document) textureTransform(s ms.State, r ms.BakeRecipe, deps map[string]string) (*image.NRGBA, error) {
	load := func(id string) (textures.TextureData, error) {
		p := ms.Parameter(&s.Doc, id)
		if p == nil || p.Type != m.Texture2D {
			return textures.TextureData{}, fmt.Errorf("%s must be a raw data texture", id)
		}
		raw, err := d.StudioTexture(p.Asset)
		if err != nil {
			return textures.TextureData{}, err
		}
		if !strings.HasPrefix(p.Asset, textures.BakedPNG) {
			deps[ms.TextureID(p.Asset)] = ms.Digest(raw)
		}
		return textures.ReadDataPNG(raw)
	}
	out := image.NewNRGBA(image.Rect(0, 0, r.Width, r.Height))
	if r.Kind == "resize" {
		src, err := load(r.Node)
		if err != nil {
			return nil, err
		}
		if r.Width > src.Width || r.Height > src.Height || r.Width == src.Width && r.Height == src.Height {
			return nil, errors.New("choose a lower resolution")
		}
		for y := 0; y < r.Height; y++ {
			for x := 0; x < r.Width; x++ {
				var sum [4]int
				count := 0
				for j := y * src.Height / r.Height; j < (y+1)*src.Height/r.Height; j++ {
					for i := x * src.Width / r.Width; i < (x+1)*src.Width/r.Width; i++ {
						for k := range sum {
							sum[k] += int(src.Mem[4*(j*src.Width+i)+k])
						}
						count++
					}
				}
				for k, v := range sum {
					out.Pix[4*(y*r.Width+x)+k] = byte((v + count/2) / count)
				}
			}
		}
		return out, nil
	}
	for i := 3; i < len(out.Pix); i += 4 {
		out.Pix[i] = 255
	}
	uv := ""
	for k, id := range r.Channels {
		n := ms.FindNode(&s.Doc, "", id)
		if n == nil || len(n.Args) != 1 || !slices.Contains([]string{"x", "y", "z", "w"}, n.Op) || slices.Contains(r.Channels[:k], id) {
			return nil, errors.New("pack distinct scalar x/y/z/w graph nodes")
		}
		sample := ms.FindNode(&s.Doc, "", n.Args[0])
		if sample == nil || sample.Op != "sample" || len(sample.Args) != 3 || k > 0 && sample.Args[2] != uv {
			return nil, errors.New("packed channels must use identical UVs and implicit sampling")
		}
		uv = sample.Args[2]
		input, sampler := ms.FindNode(&s.Doc, "", sample.Args[0]), ms.FindNode(&s.Doc, "", sample.Args[1])
		if input == nil || sampler == nil || input.Op != "param" || sampler.Op != "param" {
			return nil, errors.New("pack requires texture and sampler parameters")
		}
		filter := d.effectiveFilter(ms.Parameter(&s.Doc, input.Ref).Asset, ms.Parameter(&s.Doc, sampler.Ref).Asset)
		if filter != r.Filter {
			return nil, errors.New("packed channels require a shared filter")
		}
		src, err := load(input.Ref)
		if err != nil {
			return nil, err
		}
		if src.Width != r.Width || src.Height != r.Height {
			return nil, errors.New("all source channels must match the output resolution")
		}
		c := strings.Index("xyzw", n.Op)
		for i := 0; i < len(out.Pix); i += 4 {
			out.Pix[i+k] = src.Mem[i+c]
		}
	}
	return out, nil
}

func (d *Document) BakeStudio(ctx context.Context, s ms.State, r ms.BakeRecipe, locks []ms.Lock) (ms.State, error) {
	if err := r.Normalize(); err != nil {
		return ms.State{}, err
	}
	if err := ms.ValidateSource(s); err != nil {
		return ms.State{}, err
	}
	deps := map[string]string{}
	return s.Candidate(r, deps, func(next *ms.State) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if r.Kind == "optional" {
			for _, id := range r.Layers {
				layers := ms.Layers(next.Doc)
				i := slices.IndexFunc(layers, func(l ms.Layer) bool { return l.ID == id })
				if i < 0 || !layers[i].Enabled {
					return fmt.Errorf("select an enabled optional layer %q", id)
				}
				layers[i].Enabled = false
				if err := ms.SetLayer(&next.Doc, layers[i]); err != nil {
					return err
				}
			}
			return nil
		}
		var img *image.NRGBA
		var typ m.Type
		var err error
		if r.Kind == "pack" || r.Kind == "resize" {
			img, err = d.textureTransform(s, r, deps)
		} else {
			var p m.Program
			p, typ, err = ms.BakeCompute(s, r)
			if err == nil {
				img, err = BakeImage(ctx, p, r.Width, r.Height)
			}
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		var encoded bytes.Buffer
		if err = png.Encode(&encoded, img); err != nil {
			return err
		}
		return ms.InsertBake(next, r, ms.EmbeddedTexture(encoded.Bytes()), typ)
	}, locks)
}
