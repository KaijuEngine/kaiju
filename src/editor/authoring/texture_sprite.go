/******************************************************************************/
/* texture_sprite.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package authoring

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/rendering/textures"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

func (d *Document) resolveTexture(a args) (db.CachedContent, error) {
	if d.Files == nil || d.Cache == nil {
		return db.CachedContent{}, errors.New("project assets unavailable")
	}
	id, _ := a["id"].(string)
	if id == "" {
		if path, _ := a["path"].(string); path != "" {
			for _, cc := range d.Cache.List() {
				if !cc.Virtual && !cc.Missing && (cc.Path == path || strings.TrimPrefix(cc.Path, "Content/") == path) {
					id = cc.Id()
					break
				}
			}
		}
	}
	if id == "" {
		return db.CachedContent{}, errors.New("expected texture id or path")
	}
	cc, err := d.Cache.Read(id)
	if err != nil {
		return db.CachedContent{}, err
	}
	if !cc.CanSetTextureFilter() {
		return db.CachedContent{}, fmt.Errorf("asset %q is not a texture source file", id)
	}
	return cc, nil
}

func (d *Document) decodeTextureImage(cc db.CachedContent) (image.Image, error) {
	raw, err := d.Files.ReadFile(cc.ContentPath())
	if err != nil {
		return nil, err
	}
	img, _, err := textures.DecodeImage(raw)
	if err != nil {
		return nil, fmt.Errorf("decoding texture %s: %w", cc.Path, err)
	}
	return img, nil
}

func (d *Document) saveTextureMetaLocked(id string, meta *textures.TextureMeta) error {
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return err
		}
		defer release()
	}
	return d.Cache.SetTextureMeta(d.Files, id, meta)
}

func (d *Document) textureMetaResponse(cc db.CachedContent, w, h int, meta *textures.TextureMeta) args {
	if meta == nil {
		meta = &textures.TextureMeta{}
	}
	sprites := meta.Sprites
	if sprites == nil {
		sprites = []textures.SpriteRect{}
	}
	anims := meta.Animations
	if anims == nil {
		anims = []textures.SpriteAnimation{}
	}
	out := args{
		"id":                    cc.Id(),
		"path":                  cc.Path,
		"name":                  cc.Config.Name,
		"width":                 w,
		"height":                h,
		"filter":                cc.Filter(),
		"isSprite":              meta.IsSprite,
		"pixelsPerUnit":         meta.ResolvePPU(d.PixelsPerUnit()),
		"pixelsPerUnitOverride": meta.PixelsPerUnit,
		"inheritsPixelsPerUnit": meta.PixelsPerUnit == 0,
		"spriteCount":           len(sprites),
		"sprites":               sprites,
		"animations":            anims,
	}
	d.virtualTextureDetails(cc, out)
	if meta.NineSlice.HasBorders() {
		out["nineSlice"] = meta.NineSlice
		out["borderImageSlice"] = meta.NineSlice.BorderImageSliceCSS()
	} else {
		out["nineSlice"] = nil
	}
	return out
}

// TextureMeta inspects a texture's dimensions, nine-slice borders, sprites, and animations.
func (d *Document) TextureMeta(a args) (args, error) {
	cc, err := d.resolveTexture(a)
	if err != nil {
		return nil, err
	}
	w, h := d.textureDimensions(cc)
	return d.textureMetaResponse(cc, w, h, cc.Config.Texture), nil
}

func (d *Document) textureDimensions(cc db.CachedContent) (int, int) {
	if raw, err := d.Files.ReadFile(cc.ContentPath()); err == nil {
		if textures.IsKTX(raw) {
			if w, h, _, err := textures.BakedInfo(raw); err == nil {
				return w, h
			}
		}
		if cfg, _, err := textures.DecodeConfig(raw); err == nil {
			return cfg.Width, cfg.Height
		}
	}
	return 0, 0
}

func parseDetectOptions(a args, defaultPrefix string) (textures.DetectOptions, error) {
	opts := textures.DefaultDetectOptions()
	if defaultPrefix != "" {
		opts.NamePrefix = defaultPrefix
	}
	if mode, ok := a["mode"].(string); ok && mode != "" {
		switch mode {
		case string(textures.DetectAlpha):
			opts.Mode = textures.DetectAlpha
		case string(textures.DetectBackgroundColor):
			opts.Mode = textures.DetectBackgroundColor
		default:
			return opts, fmt.Errorf("invalid detect mode %q (expected 'alpha' or 'color')", mode)
		}
	}
	if v, ok := argInt(a, "alphaThreshold"); ok {
		opts.AlphaThreshold = uint8(max(1, min(255, v)))
	}
	if v, ok := a["autoCorner"].(bool); ok {
		opts.AutoSampleCorner = v
	}
	if bg, ok := parseRGBAColor(a["bgColor"]); ok {
		opts.BackgroundColor = bg
		if _, explicit := a["autoCorner"]; !explicit {
			opts.AutoSampleCorner = false
		}
	}
	if v, ok := argInt(a, "tolerance"); ok {
		opts.ColorTolerance = uint8(max(0, min(255, v)))
	}
	if v, ok := argInt(a, "mergeDistance"); ok {
		opts.MergeDistance = max(0, v)
	}
	if v, ok := argInt(a, "minSize"); ok {
		opts.MinWidth = max(1, v)
		opts.MinHeight = max(1, v)
	}
	if v, ok := argInt(a, "minWidth"); ok {
		opts.MinWidth = max(1, v)
	}
	if v, ok := argInt(a, "minHeight"); ok {
		opts.MinHeight = max(1, v)
	}
	if v, ok := argInt(a, "padding"); ok {
		opts.Padding = max(0, v)
	}
	if v, ok := a["eightConnected"].(bool); ok {
		opts.EightConnected = v
	}
	if p, ok := a["prefix"].(string); ok && strings.TrimSpace(p) != "" {
		opts.NamePrefix = strings.TrimSpace(p)
	}
	return opts, nil
}

// PlanDetectSprites previews sprite auto-detection without modifying the project.
func (d *Document) PlanDetectSprites(a args) (args, error) {
	cc, err := d.resolveTexture(a)
	if err != nil {
		return nil, err
	}
	img, err := d.decodeTextureImage(cc)
	if err != nil {
		return nil, err
	}
	opts, err := parseDetectOptions(a, sanitizeTexturePrefix(cc.Config.Name))
	if err != nil {
		return nil, err
	}
	detected := textures.DetectSprites(img, opts)
	if detected == nil {
		detected = []textures.SpriteRect{}
	}
	return args{
		"id":      cc.Id(),
		"path":    cc.Path,
		"width":   img.Bounds().Dx(),
		"height":  img.Bounds().Dy(),
		"count":   len(detected),
		"sprites": detected,
	}, nil
}

// DetectSprites auto-detects sprites on a texture and saves them to .kaiju.json.
func (d *Document) DetectSprites(a args) (args, error) {
	cc, err := d.resolveTexture(a)
	if err != nil {
		return nil, err
	}
	img, err := d.decodeTextureImage(cc)
	if err != nil {
		return nil, err
	}
	opts, err := parseDetectOptions(a, sanitizeTexturePrefix(cc.Config.Name))
	if err != nil {
		return nil, err
	}
	detected := textures.DetectSprites(img, opts)
	meta := cc.Config.Texture.Clone()
	if meta == nil {
		meta = &textures.TextureMeta{}
	}
	meta.IsSprite = true
	replace, _ := a["replace"].(bool)
	if replace {
		meta.Sprites = detected
	} else {
		meta.Sprites = textures.MergeWithExisting(meta.Sprites, detected)
	}
	pruneInvalidAnimationFrames(meta)
	if err := d.saveTextureMetaLocked(cc.Id(), meta); err != nil {
		return nil, err
	}
	out := d.textureMetaResponse(cc, img.Bounds().Dx(), img.Bounds().Dy(), meta)
	out["updated"] = true
	return out, nil
}

// SliceSpriteGrid slices a texture into a uniform grid and saves the sprites.
func (d *Document) SliceSpriteGrid(a args) (args, error) {
	cc, err := d.resolveTexture(a)
	if err != nil {
		return nil, err
	}
	img, err := d.decodeTextureImage(cc)
	if err != nil {
		return nil, err
	}
	opts := textures.GridSliceOptions{
		SkipEmpty:  true,
		NamePrefix: sanitizeTexturePrefix(cc.Config.Name),
	}
	if v, ok := argInt(a, "cols"); ok {
		opts.Cols = v
	}
	if v, ok := argInt(a, "rows"); ok {
		opts.Rows = v
	}
	if v, ok := argInt(a, "cellWidth"); ok {
		opts.CellWidth = v
	}
	if v, ok := argInt(a, "cellHeight"); ok {
		opts.CellHeight = v
	}
	if v, ok := argInt(a, "offsetX"); ok {
		opts.OffsetX = max(0, v)
	}
	if v, ok := argInt(a, "offsetY"); ok {
		opts.OffsetY = max(0, v)
	}
	if v, ok := argInt(a, "paddingX"); ok {
		opts.PaddingX = max(0, v)
	}
	if v, ok := argInt(a, "paddingY"); ok {
		opts.PaddingY = max(0, v)
	}
	if v, ok := a["skipEmpty"].(bool); ok {
		opts.SkipEmpty = v
	}
	if p, ok := a["prefix"].(string); ok && strings.TrimSpace(p) != "" {
		opts.NamePrefix = strings.TrimSpace(p)
	}
	if mode, ok := a["mode"].(string); ok && mode == string(textures.DetectBackgroundColor) {
		opts.Mode = textures.DetectBackgroundColor
		if bg, ok := parseRGBAColor(a["bgColor"]); ok {
			opts.BgColor = bg
		} else {
			opts.BgColor = color.NRGBAModel.Convert(img.At(img.Bounds().Min.X, img.Bounds().Min.Y)).(color.NRGBA)
		}
		if tol, ok := argInt(a, "tolerance"); ok {
			opts.Tolerance = uint8(max(0, min(255, tol)))
		}
	}
	sliced := textures.SliceGrid(img, img.Bounds().Dx(), img.Bounds().Dy(), opts)
	if len(sliced) == 0 {
		return nil, errors.New("grid slice produced no sprites; check cols/rows or cellWidth/cellHeight")
	}
	meta := cc.Config.Texture.Clone()
	if meta == nil {
		meta = &textures.TextureMeta{}
	}
	meta.IsSprite = true
	replace, _ := a["replace"].(bool)
	if replace {
		meta.Sprites = sliced
	} else {
		meta.Sprites = textures.MergeWithExisting(meta.Sprites, sliced)
	}
	pruneInvalidAnimationFrames(meta)
	if err := d.saveTextureMetaLocked(cc.Id(), meta); err != nil {
		return nil, err
	}
	out := d.textureMetaResponse(cc, img.Bounds().Dx(), img.Bounds().Dy(), meta)
	out["updated"] = true
	return out, nil
}

// SetTextureMeta updates isSprite, pixelsPerUnit, nineSlice (whole texture or
// per-sprite via spriteKey), and/or bulk sprites/animations on a texture.
func (d *Document) SetTextureMeta(a args) (args, error) {
	cc, err := d.resolveTexture(a)
	if err != nil {
		return nil, err
	}
	meta := cc.Config.Texture.Clone()
	if meta == nil {
		meta = &textures.TextureMeta{}
	}
	if v, ok := a["isSprite"].(bool); ok {
		meta.IsSprite = v
	}
	if v, ok := argFloat(a, "pixelsPerUnit"); ok {
		if v != 0 && !textures.ValidPPU(float32(v)) {
			return nil, errors.New("pixelsPerUnit must be finite and positive or zero to inherit")
		}
		meta.PixelsPerUnit = float32(v)
	}
	if rawSprites, exists := a["sprites"]; exists {
		var sprites []textures.SpriteRect
		if err := decodeViaJSON(rawSprites, &sprites); err != nil {
			return nil, fmt.Errorf("invalid sprites: %w", err)
		}
		meta.Sprites = sprites
	}
	if rawAnims, exists := a["animations"]; exists {
		var anims []textures.SpriteAnimation
		if err := decodeViaJSON(rawAnims, &anims); err != nil {
			return nil, fmt.Errorf("invalid animations: %w", err)
		}
		meta.Animations = anims
	}
	if rawNS, exists := a["nineSlice"]; exists {
		var ns *textures.NineSlice
		if rawNS != nil {
			if b, isBool := rawNS.(bool); isBool {
				if b {
					return nil, errors.New("pass a nineSlice table {left,top,right,bottom} or false/nil to clear")
				}
			} else {
				var parsed textures.NineSlice
				if err := decodeViaJSON(rawNS, &parsed); err != nil {
					return nil, fmt.Errorf("invalid nineSlice: %w", err)
				}
				if parsed.HasBorders() {
					ns = &parsed
				}
			}
		}
		if spriteKey, _ := a["spriteKey"].(string); spriteKey != "" {
			idx := slices.IndexFunc(meta.Sprites, func(s textures.SpriteRect) bool { return s.Key == spriteKey })
			if idx < 0 {
				return nil, fmt.Errorf("sprite %q not found on texture %q", spriteKey, cc.Id())
			}
			meta.Sprites[idx].NineSlice = ns
		} else {
			meta.NineSlice = ns
		}
	}
	pruneInvalidAnimationFrames(meta)
	if err := d.saveTextureMetaLocked(cc.Id(), meta); err != nil {
		return nil, err
	}
	w, h := 0, 0
	if raw, err := d.Files.ReadFile(cc.ContentPath()); err == nil {
		if cfg, _, err := textures.DecodeConfig(raw); err == nil {
			w, h = cfg.Width, cfg.Height
		}
	}
	out := d.textureMetaResponse(cc, w, h, meta)
	out["updated"] = true
	return out, nil
}

// UpsertSprite adds a new sprite box or updates an existing one by key.
func (d *Document) UpsertSprite(a args) (args, error) {
	cc, err := d.resolveTexture(a)
	if err != nil {
		return nil, err
	}
	meta := cc.Config.Texture.Clone()
	if meta == nil {
		meta = &textures.TextureMeta{}
	}
	key, _ := a["key"].(string)
	key = strings.TrimSpace(key)
	name, _ := a["name"].(string)
	name = strings.TrimSpace(name)
	if key == "" {
		key = name
	}
	if key == "" {
		prefix := sanitizeTexturePrefix(cc.Config.Name)
		used := map[string]bool{}
		for _, sp := range meta.Sprites {
			used[sp.Key] = true
		}
		for i := len(meta.Sprites); ; i++ {
			cand := fmt.Sprintf("%s_%d", prefix, i)
			if !used[cand] {
				key = cand
				break
			}
		}
	}
	if name == "" {
		name = key
	}

	idx := slices.IndexFunc(meta.Sprites, func(s textures.SpriteRect) bool { return s.Key == key })
	var sp textures.SpriteRect
	if idx >= 0 {
		sp = meta.Sprites[idx].Clone()
		if rawName, ok := a["name"].(string); ok && strings.TrimSpace(rawName) != "" {
			sp.Name = strings.TrimSpace(rawName)
		}
	} else {
		sp = textures.SpriteRect{Key: key, Name: name}
	}
	if v, ok := argInt(a, "x"); ok {
		sp.X = v
	}
	if v, ok := argInt(a, "y"); ok {
		sp.Y = v
	}
	if v, ok := argInt(a, "width"); ok {
		sp.Width = v
	}
	if v, ok := argInt(a, "height"); ok {
		sp.Height = v
	}
	if rawPivot, exists := a["pivot"]; exists {
		if rawPivot == nil {
			sp.Pivot = nil
		} else {
			var p [2]float32
			if err := decodeViaJSON(rawPivot, &p); err != nil {
				return nil, fmt.Errorf("invalid pivot (expected [x, y]): %w", err)
			}
			sp.Pivot = &p
		}
	}
	if rawNS, exists := a["nineSlice"]; exists {
		if rawNS == nil {
			sp.NineSlice = nil
		} else {
			var ns textures.NineSlice
			if err := decodeViaJSON(rawNS, &ns); err != nil {
				return nil, fmt.Errorf("invalid nineSlice: %w", err)
			}
			if ns.HasBorders() {
				sp.NineSlice = &ns
			} else {
				sp.NineSlice = nil
			}
		}
	}
	meta.IsSprite = true
	if idx >= 0 {
		meta.Sprites[idx] = sp
	} else {
		meta.Sprites = append(meta.Sprites, sp)
	}
	if err := d.saveTextureMetaLocked(cc.Id(), meta); err != nil {
		return nil, err
	}
	return args{"id": cc.Id(), "updated": true, "sprite": sp, "spriteCount": len(meta.Sprites)}, nil
}

// DeleteSprites removes one or more sprites by key and prunes invalid animation frames.
func (d *Document) DeleteSprites(a args) (args, error) {
	cc, err := d.resolveTexture(a)
	if err != nil {
		return nil, err
	}
	keys, err := argStringSlice(a, "keys")
	if err != nil || len(keys) == 0 {
		return nil, errors.New("expected non-empty keys list")
	}
	meta := cc.Config.Texture.Clone()
	if meta == nil {
		return nil, errors.New("texture has no sprites")
	}
	removeSet := make(map[string]bool, len(keys))
	for _, k := range keys {
		removeSet[k] = true
	}
	deleted := 0
	kept := meta.Sprites[:0]
	for _, sp := range meta.Sprites {
		if removeSet[sp.Key] {
			deleted++
			continue
		}
		kept = append(kept, sp)
	}
	if deleted == 0 {
		return nil, errors.New("none of the specified sprite keys were found")
	}
	meta.Sprites = kept
	pruneInvalidAnimationFrames(meta)
	if err := d.saveTextureMetaLocked(cc.Id(), meta); err != nil {
		return nil, err
	}
	return args{"id": cc.Id(), "updated": true, "deleted": deleted, "spriteCount": len(meta.Sprites)}, nil
}

// CombineSprites merges 2 or more sprites by key into a single encompassing bounding box.
func (d *Document) CombineSprites(a args) (args, error) {
	cc, err := d.resolveTexture(a)
	if err != nil {
		return nil, err
	}
	keys, err := argStringSlice(a, "keys")
	if err != nil || len(keys) < 2 {
		return nil, errors.New("expected at least 2 sprite keys to combine")
	}
	meta := cc.Config.Texture.Clone()
	if meta == nil {
		return nil, errors.New("texture has no sprites")
	}
	var indices []int
	for _, k := range keys {
		idx := slices.IndexFunc(meta.Sprites, func(s textures.SpriteRect) bool { return s.Key == k })
		if idx < 0 {
			return nil, fmt.Errorf("sprite %q not found on texture %q", k, cc.Id())
		}
		indices = append(indices, idx)
	}
	updated, keepIdx, removedKeys := textures.CombineSprites(meta.Sprites, indices)
	if keepIdx < 0 {
		return nil, errors.New("select at least 2 distinct sprites to combine")
	}
	meta.Sprites = updated
	kept := meta.Sprites[keepIdx]
	if len(removedKeys) > 0 {
		removedSet := make(map[string]bool, len(removedKeys))
		for _, k := range removedKeys {
			removedSet[k] = true
		}
		for i := range meta.Animations {
			for j := range meta.Animations[i].Frames {
				if removedSet[meta.Animations[i].Frames[j].SpriteKey] {
					meta.Animations[i].Frames[j].SpriteKey = kept.Key
				}
			}
		}
	}
	if err := d.saveTextureMetaLocked(cc.Id(), meta); err != nil {
		return nil, err
	}
	return args{"id": cc.Id(), "updated": true, "sprite": kept, "merged": len(indices), "spriteCount": len(meta.Sprites)}, nil
}

// SetSpriteAnimation creates or updates a named sprite animation clip on a texture.
func (d *Document) SetSpriteAnimation(a args) (args, error) {
	cc, err := d.resolveTexture(a)
	if err != nil {
		return nil, err
	}
	name, _ := a["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("expected animation name")
	}
	meta := cc.Config.Texture.Clone()
	if meta == nil {
		meta = &textures.TextureMeta{}
	}
	idx := slices.IndexFunc(meta.Animations, func(c textures.SpriteAnimation) bool { return c.Name == name })
	var clip textures.SpriteAnimation
	if idx >= 0 {
		clip = meta.Animations[idx].Clone()
	} else {
		clip = textures.SpriteAnimation{Name: name, FPS: textures.DefaultAnimationFPS, Loop: "loop"}
	}
	if fps, ok := argFloat(a, "fps"); ok {
		clip.FPS = float32(fps)
	}
	if loop, ok := a["loop"].(string); ok && loop != "" {
		clip.Loop = loop
	}
	if rawFrames, exists := a["frames"]; exists {
		frames, err := parseAnimFrames(rawFrames)
		if err != nil {
			return nil, err
		}
		clip.Frames = frames
	}
	meta.IsSprite = true
	if idx >= 0 {
		meta.Animations[idx] = clip
	} else {
		meta.Animations = append(meta.Animations, clip)
	}
	if err := d.saveTextureMetaLocked(cc.Id(), meta); err != nil {
		return nil, err
	}
	return args{"id": cc.Id(), "updated": true, "animation": clip, "animationCount": len(meta.Animations)}, nil
}

// DeleteSpriteAnimation deletes a named animation clip from a texture.
func (d *Document) DeleteSpriteAnimation(a args) (args, error) {
	cc, err := d.resolveTexture(a)
	if err != nil {
		return nil, err
	}
	name, _ := a["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("expected animation name")
	}
	meta := cc.Config.Texture.Clone()
	if meta == nil {
		return nil, errors.New("texture has no animations")
	}
	idx := slices.IndexFunc(meta.Animations, func(c textures.SpriteAnimation) bool { return c.Name == name })
	if idx < 0 {
		return nil, fmt.Errorf("animation %q not found on texture %q", name, cc.Id())
	}
	meta.Animations = slices.Delete(meta.Animations, idx, idx+1)
	if err := d.saveTextureMetaLocked(cc.Id(), meta); err != nil {
		return nil, err
	}
	return args{"id": cc.Id(), "updated": true, "deleted": name, "animationCount": len(meta.Animations)}, nil
}

func pruneInvalidAnimationFrames(meta *textures.TextureMeta) {
	if meta == nil || len(meta.Animations) == 0 {
		return
	}
	valid := make(map[string]struct{}, len(meta.Sprites))
	for _, sp := range meta.Sprites {
		valid[sp.Key] = struct{}{}
	}
	for i := range meta.Animations {
		kept := meta.Animations[i].Frames[:0]
		for _, f := range meta.Animations[i].Frames {
			if _, ok := valid[f.SpriteKey]; ok {
				kept = append(kept, f)
			}
		}
		meta.Animations[i].Frames = kept
	}
}

func parseAnimFrames(raw any) ([]textures.SpriteAnimationFrame, error) {
	list, ok := raw.([]any)
	if !ok {
		if strList, ok := raw.([]string); ok {
			out := make([]textures.SpriteAnimationFrame, len(strList))
			for i, k := range strList {
				out[i] = textures.SpriteAnimationFrame{SpriteKey: k, Hold: 1}
			}
			return out, nil
		}
		return nil, errors.New("frames must be a list of sprite keys or {spriteKey, hold} tables")
	}
	out := make([]textures.SpriteAnimationFrame, 0, len(list))
	for i, item := range list {
		switch v := item.(type) {
		case string:
			out = append(out, textures.SpriteAnimationFrame{SpriteKey: v, Hold: 1})
		default:
			var f textures.SpriteAnimationFrame
			if err := decodeViaJSON(v, &f); err != nil {
				return nil, fmt.Errorf("frame %d: %w", i, err)
			}
			if f.Hold <= 0 {
				f.Hold = 1
			}
			out = append(out, f)
		}
	}
	return out, nil
}

func parseRGBAColor(raw any) (color.NRGBA, bool) {
	switch v := raw.(type) {
	case string:
		s := strings.TrimPrefix(strings.TrimSpace(v), "#")
		if len(s) == 6 || len(s) == 8 {
			var r, g, b, a uint8 = 0, 0, 0, 255
			if len(s) == 6 {
				if _, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b); err == nil {
					return color.NRGBA{R: r, G: g, B: b, A: 255}, true
				}
			} else {
				if _, err := fmt.Sscanf(s, "%02x%02x%02x%02x", &r, &g, &b, &a); err == nil {
					return color.NRGBA{R: r, G: g, B: b, A: a}, true
				}
			}
		}
	case []any:
		if len(v) >= 3 {
			r, okR := anyToInt(v[0])
			g, okG := anyToInt(v[1])
			b, okB := anyToInt(v[2])
			a := 255
			if len(v) >= 4 {
				if av, ok := anyToInt(v[3]); ok {
					a = av
				}
			}
			if okR && okG && okB {
				return color.NRGBA{R: uint8(max(0, min(255, r))), G: uint8(max(0, min(255, g))), B: uint8(max(0, min(255, b))), A: uint8(max(0, min(255, a)))}, true
			}
		}
	}
	return color.NRGBA{}, false
}

func decodeViaJSON(src any, dst any) error {
	b, err := json.Marshal(src)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func argInt(a args, key string) (int, bool) {
	v, ok := a[key]
	if !ok || v == nil {
		return 0, false
	}
	return anyToInt(v)
}

func anyToInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	}
	return 0, false
}

func argFloat(a args, key string) (float64, bool) {
	v, ok := a[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

func argStringSlice(a args, key string) ([]string, error) {
	raw, ok := a[key]
	if !ok || raw == nil {
		return nil, nil
	}
	switch list := raw.(type) {
	case []string:
		return list, nil
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s entries must be strings", key)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%s must be a list of strings", key)
	}
}

func sanitizeTexturePrefix(name string) string {
	base := strings.TrimSpace(name)
	if idx := strings.LastIndex(base, "."); idx > 0 {
		base = base[:idx]
	}
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_")
	if res == "" {
		return "sprite"
	}
	return strings.ToLower(res)
}
