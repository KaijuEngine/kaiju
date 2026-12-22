// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"os/exec"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	m "kaijuengine.com/materials"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/rendering/textures"
)

func (d *Document) StudioTexture(key string) ([]byte, error) {
	raw, _, err := d.studioTextureSource(key, nil)
	return raw, err
}

// Capture the sampler override together with the content hash. Reusing a
// project image with another filter changes the baked pixels, even when
// its PNG bytes have not changed.
func (d *Document) studioTextureSource(key string, deps map[string]string) ([]byte, string, error) {
	if textures.IsEmbeddedBaked(key) {
		raw, err := textures.EmbeddedBaked(key)
		return raw, "", err
	}
	if d == nil || d.Files == nil {
		return nil, "", errors.New("missing texture database")
	}
	id := ms.TextureID(key)
	var path, filter string
	var sampled bool
	switch id {
	case assets.TextureSquare, assets.TextureBlankSquare, assets.TexturePBRDefaultNormal, assets.TexturePBRDefaultMetallicRough:
		path = pfs.StockFolder + "/" + id
	default:
		if d.Cache == nil {
			return nil, "", errors.New("missing texture database")
		}
		cc, err := d.Cache.Read(id)
		if err != nil || !cc.IsTexture() || cc.Missing {
			return nil, "", fmt.Errorf("missing texture %s", key)
		}
		path = cc.ContentPath()
		if !strings.HasPrefix(key, textures.BakedData) {
			sampled, filter = true, cc.Filter()
		}
	}
	raw, err := d.Files.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	if deps != nil {
		var digest string
		if sampled {
			digest = "sampled:" + db.BakeTextureDigest(raw, filter)
		} else {
			digest = ms.Digest(raw)
		}
		if prev, ok := deps[id]; ok && prev != digest {
			return nil, "", fmt.Errorf("conflicting reads of bake input %s", id)
		}
		deps[id] = digest
	}
	return raw, filter, nil
}

// BakeImage is the standalone RGBA8 helper for resource-free programs.
func BakeImage(ctx context.Context, p m.Program, width, height int) (*image.NRGBA, error) {
	if width < 1 || height < 1 || width > 2048 || height > 2048 || len(p.Reflection.Fields)+len(p.Reflection.Resources) != 0 {
		return nil, errors.New("invalid bake dimensions or unbound inputs")
	}
	pixels, err := dispatchBake(ctx, p, m.BakeGLSL{Width: width, Height: height, AtlasWidth: width}, height, nil)
	if err != nil {
		return nil, err
	}
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i, value := range pixels {
		if !(value >= 0 && value <= 1) {
			return nil, fmt.Errorf("texel %d channel %d (%g) outside linear RGBA8, normalize before baking", i/4, i%4, value)
		}
		out.Pix[i] = byte(value*255 + .5)
	}
	return out, nil
}

func dispatchBake(ctx context.Context, p m.Program, target m.BakeGLSL, height int, inputs [][]float32) ([]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	code, err := p.Emit(target)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "glslc", "-fshader-stage=compute", "-O", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(code[0].Code)
	var log bytes.Buffer
	cmd.Stderr = &log
	spv, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("compile bake: %w %s", err, log.String())
	}
	count := target.AtlasWidth * height
	pixels := make([]float32, 4*count)
	if err := offscreen.RunFloatKernel(spv, pixels, inputs, uint32((count+m.BakeThreads-1)/m.BakeThreads), 1); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return pixels, nil
}

type bakeTexture struct {
	pixels        []float32
	width, height int
	format        string
	filter        string
}

func (src bakeTexture) sampling(requested string) string {
	if src.filter != "" {
		requested = src.filter
	}
	if strings.EqualFold(requested, "nearest") {
		return "nearest"
	}
	return "linear"
}

func (src bakeTexture) components() int {
	if src.format == "gray" {
		return 1
	}
	return 4
}

// The staging budget is measured in RGBA32F texels. Painted grayscale
// masks get one float per texel so a 4K mask fits even with mipmaps.
func (d *Document) bakeTexture(asset string, deps map[string]string, maxPixels int, sampled bool) (bakeTexture, error) {
	raw, filter, err := d.studioTextureSource(asset, deps)
	if err != nil {
		return bakeTexture{}, err
	}
	if textures.IsSVG(raw) {
		cfg, _, err := textures.DecodeConfig(raw)
		if err != nil {
			return bakeTexture{}, err
		}
		if cfg.Width*cfg.Height > maxPixels {
			return bakeTexture{}, errors.New("bake exceeds input texel budget, downsize the source textures")
		}
		img, err := textures.ReadSVG(raw, 0, 0)
		if err != nil {
			return bakeTexture{}, err
		}
		return rgbaBakeInput(img, filter), nil
	}
	w, h, format, err := textures.BakedInfo(raw)
	if err != nil {
		return bakeTexture{}, fmt.Errorf("bake inputs require PNG or a Studio KTX image: %w", err)
	}
	baked := textures.IsEmbeddedBaked(asset) || strings.HasPrefix(asset, textures.BakedData)
	if sampled && baked && format == "r8" && !textures.IsKTX(raw) && w*h <= maxPixels*4 {
		img, err := textures.ReadBaked(raw)
		if err != nil || img.Format != textures.TextureColorFormatLuminance || len(img.Mem) != w*h {
			return bakeTexture{}, errors.New("invalid grayscale mask")
		}
		values := make([]float32, len(img.Mem))
		for i, component := range img.Mem {
			values[i] = float32(component) / 255
		}
		return bakeTexture{values, w, h, "gray", filter}, nil
	}
	if w*h > maxPixels {
		return bakeTexture{}, errors.New("bake exceeds input texel budget, downsize the source textures")
	}
	// Single-channel PNGs have a grayscale swizzle. A raw R8 texture
	// doesn't, so resizing one must preserve its replicated G and B.
	if !textures.IsKTX(raw) {
		format = "rgba8"
		// Match the renderer's premultiplied PNG upload only when evaluating
		// a graph. Independent channels in pack/resize and baked data must
		// survive even when the alpha channel is zero.
		if sampled && !baked {
			image := textures.ImagePng{}.Read(raw)
			if len(image.Mem) != w*h*4 {
				return bakeTexture{}, errors.New("could not decode project PNG")
			}
			return rgbaBakeInput(image, filter), nil
		}
	}
	data, _, _, err := textures.DecodeBaked(raw)
	return bakeTexture{data, w, h, format, filter}, err
}

func rgbaBakeInput(img textures.TextureData, filter string) bakeTexture {
	values := make([]float32, len(img.Mem))
	for i, component := range img.Mem {
		values[i] = float32(component) / 255
	}
	return bakeTexture{values, img.Width, img.Height, "rgba8", filter}
}

// Downsample independent data channels, including RGB under zero alpha.
// Integer overlap lengths give a box filter for non-integral ratios too.
func (src bakeTexture) resize(ctx context.Context, w, h int) (bakeTexture, error) {
	n := src.components()
	out := bakeTexture{make([]float32, w*h*n), w, h, src.format, src.filter}
	for y := range h {
		if err := ctx.Err(); err != nil {
			return bakeTexture{}, err
		}
		y0, y1 := y*src.height, (y+1)*src.height
		for x := range w {
			x0, x1 := x*src.width, (x+1)*src.width
			var sum [4]float64
			for j := y0 / h; j*h < y1; j++ {
				dy := min(y1, (j+1)*h) - max(y0, j*h)
				for i := x0 / w; i*w < x1; i++ {
					dx := min(x1, (i+1)*w) - max(x0, i*w)
					for k := range n {
						sum[k] += float64(src.pixels[n*(j*src.width+i)+k]) * float64(dx*dy)
					}
				}
			}
			for k := range n {
				out.pixels[(y*w+x)*n+k] = float32(sum[k] / float64(src.width*src.height))
			}
		}
	}
	return out, nil
}

func (d *Document) textureTransform(ctx context.Context, s ms.State, r ms.BakeRecipe, deps map[string]string) ([]float32, error) {
	limit := 16 << 20
	if r.Kind == "pack" {
		limit = r.Width * r.Height
	}
	load := func(id string) (bakeTexture, error) {
		p := ms.Parameter(&s.Doc, id)
		if p == nil || p.Type != m.Texture2D {
			return bakeTexture{}, fmt.Errorf("%s must be a raw data texture", id)
		}
		return d.bakeTexture(p.Asset, deps, limit, false)
	}
	if r.Kind == "resize" {
		src, err := load(r.Node)
		if err != nil {
			return nil, err
		}
		if r.Width > src.width || r.Height > src.height || r.Width == src.width && r.Height == src.height {
			return nil, errors.New("choose a lower resolution")
		}
		// Do not silently drop meaningful channels on an existing data texture.
		if textures.BakedChannels(r.Format) < textures.BakedChannels(src.format) {
			return nil, fmt.Errorf("resize from %s to %s would discard channels", src.format, r.Format)
		}
		dst, err := src.resize(ctx, r.Width, r.Height)
		return dst.pixels, err
	}
	out := make([]float32, 4*r.Width*r.Height)
	for i := 3; i < len(out); i += 4 {
		out[i] = 1
	}
	uv := ""
	for k, id := range r.Channels {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n := ms.FindNode(&s.Doc, "", id)
		if n == nil || len(n.Args) != 1 || slices.Contains(r.Channels[:k], id) {
			return nil, errors.New("pack distinct scalar x/y/z/w graph nodes")
		}
		c := slices.Index([]string{"x", "y", "z", "w"}, n.Op)
		if c < 0 {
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
		src, err := load(input.Ref)
		if err != nil {
			return nil, err
		}
		if src.width != r.Width || src.height != r.Height {
			return nil, errors.New("all source channels must match the output resolution")
		}
		if src.sampling(ms.Parameter(&s.Doc, sampler.Ref).Asset) != r.Filter {
			return nil, errors.New("packed channels require a shared filter")
		}
		for i := 0; i < len(out); i += 4 {
			out[i+k] = src.pixels[i+c]
		}
	}
	return out, nil
}

func (d *Document) BakeStudio(ctx context.Context, s ms.State, r ms.BakeRecipe, locks []ms.Lock) (ms.State, error) {
	if err := ctx.Err(); err != nil {
		return ms.State{}, err
	}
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

		var pixels []float32
		var typ m.Type
		var err error
		if r.Kind == "pack" || r.Kind == "resize" {
			pixels, err = d.textureTransform(ctx, s, r, deps)
		} else {
			var p m.Program
			p, typ, err = ms.BakeCompute(s, r)
			if err == nil {
				pixels, err = d.evaluateBake(ctx, p, r, deps)
			}
		}
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		w, h := r.AtlasSize()
		encoded, err := textures.EncodeBaked(r.Format, w, h, pixels)
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		return ms.InsertBake(next, r, textures.EmbedBaked(encoded), typ)
	}, locks)
}
