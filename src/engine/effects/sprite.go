package effects

import (
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
	"kaijuengine.com/vfx"
)

// SpriteOptions places a playback in the same alpha pass as ordered sprite
// and tile drawings. The optional region supplies the sprite layers' sheet.
type SpriteOptions struct {
	Order          rendering.DrawOrder
	Sprite, Region string
}

// Resolve keeps sheet references stable across reimport. The effect continues
// to own particle size, flipbook timing, tint, motion and ribbon history.
func (o SpriteOptions) Resolve(p *vfx.Plan, read func(string) ([]byte, error)) (visual2d.SpriteDocument, visual2d.Region, error) {
	var doc visual2d.SpriteDocument
	var region visual2d.Region
	if p == nil || o.Order.SortY {
		return doc, region, fmt.Errorf("ordered VFX needs a plan and a fixed draw order")
	}
	if (o.Sprite == "") != (o.Region == "") {
		return doc, region, fmt.Errorf("choose both Sprite and Region for ordered VFX")
	}
	sprites := 0
	for i := range p.Layers() {
		if p.Light(i) {
			continue
		}
		if p.MeshParticle(i) || p.Decal(i) || p.Distortion(i) || p.Cinematic(i) != (vfx.Cinematic{}) {
			return doc, region, fmt.Errorf("layer %q requires the 3D effect pass", p.LayerName(i))
		}
		if p.RGBATexture(i) {
			sprites++
		}
	}
	if o.Sprite == "" {
		return doc, region, nil
	}
	if sprites == 0 {
		return doc, region, fmt.Errorf("a sprite region requires at least one sprite layer")
	}
	raw, err := read(o.Sprite)
	if err != nil {
		return doc, region, err
	}
	doc, err = visual2d.DecodeSprite(raw, o.Sprite)
	if err != nil {
		return doc, region, err
	}
	var ok bool
	region, ok = doc.Region(o.Region)
	if !ok {
		return doc, region, fmt.Errorf("missing effect sprite region %q", o.Region)
	}
	for i := range p.Layers() {
		if !p.RGBATexture(i) {
			continue
		}
		cols, rows := p.AtlasGrid(i)
		if int(region.Source[2])%cols != 0 || int(region.Source[3])%rows != 0 {
			return doc, region, fmt.Errorf("sprite region %q must fit the %dx%d flipbook in %q", o.Region, cols, rows, p.LayerName(i))
		}
	}
	return doc, region, nil
}

type orderedSource struct {
	order   rendering.DrawOrder
	texture *rendering.Texture
	mesh    *rendering.Mesh
}

// New2D uses source-over blending for the entire effect, in authored layer order.
// Its particle simulation and parameter bindings are shared with New.
func New2D(host *engine.Host, p *vfx.Plan, o SpriteOptions) (*Playback, error) {
	doc, r, err := o.Resolve(p, host.AssetDatabase().Read)
	if err != nil {
		return nil, err
	}
	src := orderedSource{order: o.Order}
	if o.Sprite != "" {
		tex, err := host.TextureCache().Texture(doc.Texture, textures.TextureFilterLinear)
		if err != nil {
			return nil, err
		}
		size := matrix.Vec2i{int32(tex.Width), int32(tex.Height)}
		if _, err := r.Frame.Quad(size, doc.PixelsPerUnit, false, false); err != nil {
			return nil, err
		}
		key := fmt.Sprintf("vfx2d:%v:%v", size, r.Source)
		mesh, ok := host.MeshCache().FindMesh(key)
		if !ok {
			verts, indices := rendering.MeshQuadData()
			// VFX samples top-left sheet coordinates. Store the rect in vertex
			// color so the standard 64-byte particle instance stays unchanged.
			for i := range verts {
				for j, v := range r.Source {
					verts[i].Color[j] = matrix.Float(v) / matrix.Float(size[j%2])
				}
			}
			mesh = host.MeshCache().Mesh(key, verts, indices)
		}
		src.mesh, src.texture = mesh, tex
	}
	pool, err := reserveDraws(host, p, 1, 16384, Budget{}, &src)
	if err != nil {
		return nil, err
	}
	pool.standalone = true
	b, _ := pool.Acquire()
	return &b, nil
}
