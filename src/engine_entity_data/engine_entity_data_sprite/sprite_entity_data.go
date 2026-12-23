/******************************************************************************/
/* sprite_entity_data.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package engine_entity_data_sprite

import (
	"log/slog"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

var bindingKey = ""

func init() {
	engine.RegisterEntityData(SpriteEntityData{})
}

func BindingKey() string {
	if bindingKey == "" {
		bindingKey = pod.QualifiedNameForLayout(SpriteEntityData{})
	}
	return bindingKey
}

type SpriteEntityData struct {
	TextureId  content_id.Texture `tip:"Texture asset or sprite atlas used to render this sprite."`
	SpriteKey  string             `options:"sprites" tip:"Named sprite region inside the texture. Leave empty to use the entire texture."`
	ClipName   string             `options:"spriteClips" tip:"Optional sprite animation clip defined on this texture."`
	FPS        float32            `default:"0" tip:"Playback frame rate override. Set 0 to use the clip's authored FPS."`
	Loop       string             `default:"inherit" options:"inherit,loop,once,pingpong" tip:"Loop mode override for the selected animation clip."`
	AutoPlay   bool               `default:"true" tip:"Start playing the selected animation clip automatically."`
	NineSlice  bool               `default:"false" tip:"Render using the texture or sprite nine-slice borders."`
	Width      float32            `default:"0" tip:"World width override (0 auto-sizes from pixels per unit)."`
	Height     float32            `default:"0" tip:"World height override (0 auto-sizes from pixels per unit)."`
	PlaneXZ    bool               `default:"false" tip:"Lay flat on the 3D XZ ground plane instead of an upright XY quad."`
	FlipX      bool               `default:"false" tip:"Flip the sprite horizontally."`
	FlipY      bool               `default:"false" tip:"Flip the sprite vertically."`
	Color      matrix.Color       `default:"1,1,1,1" tip:"Tint color multiplied with the sprite texture."`
	RenderMode string             `default:"transparent" options:"opaque,alpha-cutout,transparent" tip:"Opaque ignores alpha. Alpha-cutout keeps pixels at or above 50% alpha. Transparent blends partial alpha. Solid pixels write depth in all modes."`
}

type SpriteController struct {
	// OnDrawingAdded runs on the main thread for the initial drawing and
	// each replacement, including animated nine-slice meshes.
	OnDrawingAdded events.EventWithArg[rendering.Drawing]

	config    SpriteEntityData
	host      weak.Pointer[engine.Host]
	entity    weak.Pointer[engine.Entity]
	meta      *textures.TextureMeta
	texture   *rendering.Texture
	drawing   rendering.Drawing
	surface   rendering.DrawInstance
	hasDraw   bool
	updateId  engine.UpdateId
	clip      textures.SpriteAnimation
	hasClip   bool
	elapsed   float64
	frameIdx  int
	paused    bool
	activeKey string
	geometry  spriteGeometry
}

func (c SpriteEntityData) Init(e *engine.Entity, host *engine.Host) {
	if c.TextureId == "" {
		return
	}
	ctrl := NewSpriteController(e, host, c)
	if ctrl == nil {
		return
	}
	e.AddNamedData(BindingKey(), ctrl)
	wh := weak.Make(host)
	e.OnDestroy.Add(func() {
		ctrl.Destroy(wh.Value())
	})
}

func NewSpriteController(e *engine.Entity, host *engine.Host, cfg SpriteEntityData) *SpriteController {
	if e == nil || host == nil || cfg.TextureId == "" {
		return nil
	}
	if cfg.Color == (matrix.Color{}) {
		cfg.Color = matrix.ColorWhite()
	}
	tex, err := host.TextureCache().Texture(string(cfg.TextureId), textures.TextureFilterLinear)
	if err != nil {
		slog.Error("failed to load sprite texture", "id", cfg.TextureId, "error", err)
		return nil
	}
	meta, err := assets.ReadTextureMeta(host.AssetDatabase(), string(cfg.TextureId))
	if err != nil {
		slog.Warn("failed to read sprite texture metadata", "id", cfg.TextureId, "error", err)
	}
	ctrl := &SpriteController{
		config:   cfg,
		host:     weak.Make(host),
		entity:   weak.Make(e),
		meta:     meta,
		texture:  tex,
		frameIdx: -1,
		paused:   !cfg.AutoPlay,
	}
	ctrl.resolveClip()
	ctrl.rebuildDrawing(host, e)
	if ctrl.hasClip && len(ctrl.clip.Frames) > 1 {
		ctrl.updateId = host.Updater.AddUpdate(ctrl.update)
	}
	return ctrl
}

func (s *SpriteController) Destroy(host *engine.Host) {
	if e := s.entity.Value(); e != nil {
		s.setSurface(e, nil)
	}
	if host != nil && s.updateId != 0 {
		host.Updater.RemoveUpdate(&s.updateId)
		s.updateId = 0
	}
	if s.hasDraw && s.drawing.ShaderData != nil {
		s.drawing.ShaderData.Destroy()
		s.drawing.ShaderData = nil
		s.hasDraw = false
	}
}

// Keep only the published sprite draw on the entity, even when a clip
// replaces its geometry. StoreShaderData also applies inherited visibility.
func (s *SpriteController) setSurface(e *engine.Entity, surface rendering.DrawInstance) {
	if s.surface != nil {
		e.RemoveNamedData("ShaderData", s.surface)
	}
	s.surface = surface
	e.StoreShaderData(surface)
}

func (s *SpriteController) Play()  { s.paused = false }
func (s *SpriteController) Pause() { s.paused = true }

func (s *SpriteController) SetClip(name string) {
	s.config.ClipName = name
	s.elapsed = 0
	s.frameIdx = -1
	s.resolveClip()
	if h, e := s.host.Value(), s.entity.Value(); h != nil && e != nil {
		if s.hasClip && len(s.clip.Frames) > 1 && s.updateId == 0 {
			s.updateId = h.Updater.AddUpdate(s.update)
		}
		s.applyFrame(h, e, 0)
	}
}

func (s *SpriteController) SetSprite(key string) {
	s.config.SpriteKey = key
	s.config.ClipName = ""
	s.hasClip = false
	s.frameIdx = -1
	if h, e := s.host.Value(), s.entity.Value(); h != nil && e != nil {
		s.rebuildDrawing(h, e)
	}
}

func (s *SpriteController) resolveClip() {
	s.hasClip = false
	if s.meta == nil || s.config.ClipName == "" {
		return
	}
	clip, ok := s.meta.AnimationByName(s.config.ClipName)
	if !ok || len(clip.Frames) == 0 {
		return
	}
	if s.config.FPS > 0 {
		clip.FPS = s.config.FPS
	}
	if s.config.Loop != "" && s.config.Loop != "inherit" {
		clip.Loop = s.config.Loop
	}
	s.clip = clip
	s.hasClip = true
}

func (s *SpriteController) currentSpriteRect() (*textures.SpriteRect, string) {
	key := s.config.SpriteKey
	if s.hasClip && len(s.clip.Frames) > 0 {
		idx := s.frameIdx
		if idx < 0 || idx >= len(s.clip.Frames) {
			idx = 0
		}
		key = s.clip.Frames[idx].SpriteKey
	}
	if s.meta != nil && key != "" {
		if rect, ok := s.meta.SpriteByKey(key); ok {
			return &rect, key
		}
	}
	return nil, key
}

func (s *SpriteController) resolveDimensions(rect *textures.SpriteRect) (float32, float32, [2]float32, float32) {
	ppu := s.meta.ResolvePPU(s.host.Value().PixelsPerUnit())
	pxW := s.texture.Width
	pxH := s.texture.Height
	pivot := [2]float32{0.5, 0.5}
	if rect != nil && rect.Width > 0 && rect.Height > 0 {
		pxW = rect.Width
		pxH = rect.Height
		pivot = rect.EffectivePivot()
	}
	w, h := textures.SpriteSize(s.config.Width, s.config.Height, pxW, pxH, ppu)
	if w <= 0 {
		w = 1
	}
	if h <= 0 {
		h = 1
	}
	return w, h, pivot, ppu
}

// Nine-slice UVs are part of the mesh. Ordinary frames with identical
// dimensions and pivots share a mesh and only need new shader UVs.
type spriteGeometry struct {
	width, height, ppu float32
	pivot              [2]float32
	slicedKey          string
	sliced             bool
}

func (s *SpriteController) frameGeometry(rect *textures.SpriteRect, key string) spriteGeometry {
	w, h, pivot, ppu := s.resolveDimensions(rect)
	g := spriteGeometry{width: w, height: h, pivot: pivot, ppu: ppu}
	if s.config.NineSlice && s.meta.EffectiveNineSlice(key).HasBorders() {
		g.sliced = true
		g.slicedKey = key
	}
	return g
}

func (s *SpriteController) buildMeshAndUVs(host *engine.Host) (*rendering.Mesh, matrix.Vec4) {
	rect, key := s.currentSpriteRect()
	s.activeKey = key
	s.geometry = s.frameGeometry(rect, key)
	w, h, pivot, ppu := s.geometry.width, s.geometry.height, s.geometry.pivot, s.geometry.ppu
	ns := s.meta.EffectiveNineSlice(key)
	if s.config.NineSlice && ns.HasBorders() {
		mesh := rendering.NewMeshNineSlice(host.MeshCache(), rendering.NineSliceMeshOptions{
			Width:         w,
			Height:        h,
			Pivot:         pivot,
			TexWidth:      s.texture.Width,
			TexHeight:     s.texture.Height,
			SubRect:       rect,
			Borders:       *ns,
			PixelsPerUnit: ppu,
			PlaneXZ:       s.config.PlaneXZ,
			FlipX:         s.config.FlipX,
			FlipY:         s.config.FlipY,
		})
		return mesh, matrix.NewVec4(0, 0, 1, 1)
	}
	mesh := rendering.NewMeshSpriteQuad(host.MeshCache(), w, h, pivot, s.config.PlaneXZ, s.config.FlipX, s.config.FlipY)
	uvs := matrix.NewVec4(0, 0, 1, 1)
	if rect != nil {
		u := rect.ShaderUVs(s.texture.Width, s.texture.Height)
		uvs = matrix.NewVec4(u[0], u[1], u[2], u[3])
	}
	return mesh, uvs
}

func (s *SpriteController) rebuildDrawing(host *engine.Host, e *engine.Entity) {
	if s.hasDraw && s.drawing.ShaderData != nil {
		s.drawing.ShaderData.Destroy()
		s.drawing.ShaderData = nil
		s.hasDraw = false
	}
	mode := sprite.RenderMode(s.config.RenderMode)
	mat, err := host.MaterialCache().Material(mode.Material())
	if err != nil {
		slog.Error("failed to load sprite material", "error", err)
		return
	}
	mat = mat.CreateInstance([]*rendering.Texture{s.texture})
	mesh, uvs := s.buildMeshAndUVs(host)
	sd := shader_data_registry.Create(mat.Shader.DrawInstanceDataName()).(*shader_data_registry.ShaderDataUnlit)
	sd.Color = s.config.Color
	mode.Apply(sd)
	sprite.ConfigureSampling(sd, host.AssetDatabase(), string(s.config.TextureId))
	sd.UVs = uvs
	s.drawing = rendering.Drawing{
		Material:   mat,
		Mesh:       mesh,
		ShaderData: sd,
		Transform:  &e.Transform,
		ViewCuller: &host.Cameras.Primary,
	}
	s.hasDraw = true
	host.RunOnMainThread(func() {
		host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			s.texture.DelayedCreate(device)
		})
		if s.hasDraw && s.drawing.ShaderData == sd {
			s.setSurface(e, sd)
			host.Drawings.AddDrawing(s.drawing)
			s.OnDrawingAdded.Execute(s.drawing)
		}
	})
}

func (s *SpriteController) applyFrame(host *engine.Host, e *engine.Entity, idx int) {
	if idx == s.frameIdx {
		return
	}
	s.frameIdx = idx
	rect, key := s.currentSpriteRect()
	s.activeKey = key
	if s.frameGeometry(rect, key) != s.geometry {
		s.rebuildDrawing(host, e)
		return
	}
	if !s.hasDraw || s.drawing.ShaderData == nil {
		s.rebuildDrawing(host, e)
		return
	}
	if s.geometry.sliced {
		// Repeated frames share a mesh with the region already baked into its UVs.
		return
	}
	sd := s.drawing.ShaderData.(*shader_data_registry.ShaderDataUnlit)
	if rect != nil {
		u := rect.ShaderUVs(s.texture.Width, s.texture.Height)
		sd.UVs = matrix.NewVec4(u[0], u[1], u[2], u[3])
	} else {
		sd.UVs = matrix.NewVec4(0, 0, 1, 1)
	}
	sd.MarkDataChanged()
}

func (s *SpriteController) update(deltaTime float64) {
	if s.paused || !s.hasClip || len(s.clip.Frames) <= 1 {
		return
	}
	e := s.entity.Value()
	h := s.host.Value()
	if e == nil || h == nil || !e.IsActive() {
		return
	}
	s.elapsed += deltaTime
	idx := s.clip.FrameIndexAt(s.elapsed)
	if idx >= 0 {
		s.applyFrame(h, e, idx)
	}
}
