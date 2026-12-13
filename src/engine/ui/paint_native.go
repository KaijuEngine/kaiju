package ui

import (
	"cmp"
	"fmt"
	"slices"
	"sync/atomic"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Each manager owns its persistent native instances. Changes to CSS order
// update frame metadata without reallocating textures, descriptors or meshes.
var paintManagerIDs atomic.Uint64

type orderedPanel struct {
	ShaderData
	placement rendering.UIPaintPlacement
}

func (p *orderedPanel) UIPaintPlacement() rendering.UIPaintPlacement { return p.placement }

type orderedGlyph struct {
	rendering.TextShaderData
	placement rendering.UIPaintPlacement
}

func (p *orderedGlyph) UIPaintPlacement() rendering.UIPaintPlacement { return p.placement }

type paintKey struct {
	owner *UI
	slot  int
}
type nativePrimitive struct {
	custom   *rendering.Material
	mesh     *rendering.Mesh
	texture  *rendering.Texture
	instance rendering.DrawInstance
	frame    uint64
}
type isolationLayer struct {
	view   *rendering.RenderView
	target *rendering.RenderTarget
	frame  uint64
}
type nativePaint struct {
	primitives                   map[paintKey]*nativePrimitive
	layers                       map[*UI]*isolationLayer
	manager, frame, order        uint64
	rootZ                        float32
	slot                         int
	view                         *rendering.RenderView
	panelMaterial, glyphMaterial *rendering.Material
	white                        *rendering.Texture
	checkMasks                   *rendering.Texture
	// paintStack holds the ordered child entries of every queuePaintTree
	// call in progress. Each call works on its own range at the end, and
	// nested calls push past it, so one buffer serves the whole paint walk.
	paintStack []cssPaintEntry
}

func comparePaintPhase(a, b cssPaintEntry) int { return cmp.Compare(a.phase, b.phase) }

func (man *Manager) clearPaint() {
	for _, p := range man.native.primitives {
		p.instance.Destroy()
	}
	for _, layer := range man.native.layers {
		man.releaseLayer(layer)
	}
	man.native = nativePaint{manager: man.native.manager}
}

func (man *Manager) releaseLayer(l *isolationLayer) {
	man.Host.RenderViews.Destroy(l.view.Name())
	man.Host.RenderTargets.Destroy(l.target.Name())
}

// Event handlers can destroy a document after the roots were gathered.
// Skip those elements so their primitives retire in this same paint pass,
// even if the document's manager never runs again.
func (u *UI) canPaint() bool {
	return u.IsValid() && u.IsActive() && !u.entity.IsDestroyed()
}

func (man *Manager) updatePaint() {
	if !man.Host.HasRenderer() {
		return
	}
	n := &man.native
	if n.primitives == nil {
		n.primitives = make(map[paintKey]*nativePrimitive)
		n.layers = make(map[*UI]*isolationLayer)
	}
	n.frame++
	n.order = 0
	for _, root := range man.itrRoots {
		if root == man.modal || root == man.backdrop || !root.canPaint() {
			continue
		}
		n.rootZ = root.entity.Transform.WorldPosition().Z()
		man.visitPaintRoot(root)
	}
	for _, u := range []*UI{man.backdrop, man.modal} {
		if u != nil && u.canPaint() {
			n.rootZ = matrix.FloatMax
			u.queuePaintTree(man, 0)
		}
	}
	for k, p := range n.primitives {
		if p.frame != n.frame {
			p.instance.Destroy()
			delete(n.primitives, k)
		}
	}
	for u, l := range n.layers {
		if l.frame != n.frame {
			man.releaseLayer(l)
			delete(n.layers, u)
		}
	}
}

func (man *Manager) visitPaintRoot(u *UI) {
	if !u.canPaint() || u == man.modal || u == man.backdrop {
		return
	}
	if !u.IsType(ElementTypeLabel) && (u.ToPanel().paintState(false) != nil || u.ToPanel().SortKey() != 0) {
		n := &man.native
		rootZ := n.rootZ
		n.rootZ += u.ToPanel().SortKey()
		u.queuePaintTree(man, 0)
		n.rootZ = rootZ
		return
	}
	if u.IsType(ElementTypeLabel) {
		for _, sd := range u.ToLabel().LabelData().runeShaderData {
			sd.SetUIPaintReplaced(false)
		}
		if d := u.ToLabel().LabelData(); d.selectable || d.decoration != nil || d.sortKey != 0 {
			rootZ := man.native.rootZ
			man.native.rootZ += d.sortKey
			u.queuePaintBox(man)
			man.native.rootZ = rootZ
		}
		return
	}
	u.shaderData.SetUIPaintReplaced(false)
	for _, e := range u.entity.Children {
		if c := FirstOnEntity(e); c != nil {
			man.visitPaintRoot(c)
		}
	}
}

func (u *UI) queuePaintTree(man *Manager, depth int) {
	p := u.ToPanel()
	s := p.paintState(false)
	n := &man.native
	previous := n.view
	var layer *isolationLayer
	opacity := float32(1)
	if s != nil {
		opacity, _ = s.compositingOpacity()
		if opacity == 0 || s.clipEmpty || s.legacyClipEmpty {
			u.suppressPaintSubtree()
			return
		}
		if opacity < 1 {
			layer = man.layerFor(u, depth)
			if layer == nil {
				return
			}
			n.view = layer.view
		}
	}
	u.queuePaintBox(man)
	start := len(n.paintStack)
	n.paintStack = u.collectCSSPaint(n.paintStack, 0)
	end := len(n.paintStack)
	slices.SortStableFunc(n.paintStack[start:end], comparePaintPhase)
	for i := start; i < end; i++ {
		// Index the stack each time: nested calls may grow (move) it.
		if e := n.paintStack[i]; e.context {
			e.ui.queuePaintTree(man, depth+1)
		} else {
			e.ui.queuePaintBox(man)
		}
	}
	clear(n.paintStack[start:])
	n.paintStack = n.paintStack[:start]
	if layer != nil {
		n.view = previous
		if tex, err := layer.target.Texture(rendering.RenderTargetOutputColor); err == nil {
			width, height := float32(man.Host.Window.Width()), float32(man.Host.Window.Height())
			m := matrix.Mat4Identity()
			m.Scale(matrix.Vec3{width, height, 1})
			n.slot = -1
			data := ShaderData{UVs: matrix.Vec4{0, 0, 1, 1}, FgColor: matrix.Color{1, 1, 1, opacity}, Size2D: matrix.Vec4{width, height, -width, height}, Scissor: matrix.Vec4{-width, -height, width, height}}
			u.submitPanel(man, tex, &data, m, nil)
		}
	}
}

func (man *Manager) layerFor(u *UI, depth int) *isolationLayer {
	n := &man.native
	if l := n.layers[u]; l != nil && l.view.Sort() == -100000-depth {
		l.frame = n.frame
		return l
	}
	if l := n.layers[u]; l != nil {
		man.releaseLayer(l)
		delete(n.layers, u)
	}
	name := fmt.Sprintf("css-layer-%d-%p-%d", n.manager, u, n.frame)
	w, h := man.Host.Window.Width(), man.Host.Window.Height()
	t, err := man.Host.RenderTargets.Create(rendering.RenderTargetOptions{Name: name, Width: w, Height: h, ResizeMode: rendering.RenderTargetResizeModeMatchWindow})
	if err != nil {
		return nil
	}
	v, err := man.Host.RenderViews.Create(rendering.RenderViewOptions{Name: name, Target: t, LayerMask: rendering.RenderLayerUI, Clear: true, Sort: -100000 - depth, UIIsolation: true})
	if err != nil {
		man.Host.RenderTargets.Destroy(name)
		return nil
	}
	l := &isolationLayer{v, t, n.frame}
	n.layers[u] = l
	return l
}

func (u *UI) suppressPaintSubtree() {
	if u.IsType(ElementTypeLabel) {
		for _, sd := range u.ToLabel().LabelData().runeShaderData {
			sd.SetUIPaintReplaced(true)
		}
	} else {
		u.shaderData.SetUIPaintReplaced(true)
		for _, e := range u.entity.Children {
			if c := FirstOnEntity(e); c != nil {
				c.suppressPaintSubtree()
			}
		}
	}
}

// The glyph mesh spans [0,1] on both axes. Project both edges so rotated,
// mirrored and sheared text touching the clip remains eligible for painting.
func glyphOutsideClip(m matrix.Mat4, clip matrix.Vec4) bool {
	return m[12]+max(0, m[0])+max(0, m[4]) < clip[0] ||
		m[12]+min(0, m[0])+min(0, m[4]) > clip[2] ||
		m[13]+max(0, m[1])+max(0, m[5]) < clip[1] ||
		m[13]+min(0, m[1])+min(0, m[5]) > clip[3]
}

func (u *UI) queuePaintBox(man *Manager) {
	man.native.slot = 0
	if u.IsType(ElementTypeLabel) {
		l := u.ToLabel()
		l.paintTextEffects(man)
		d := l.LabelData()
		clip := u.ancestorPaintClip()
		world := u.entity.Transform.WorldMatrix()
		for i, draw := range d.runeDrawings {
			if len(draw.Material.Textures) == 0 {
				continue
			}
			sd := d.runeShaderData[i]
			m := u.applyPaintTransform(matrix.Mat4Multiply(sd.InitModel, world))
			if glyphOutsideClip(m, clip) {
				sd.SetUIPaintReplaced(true)
				man.native.slot++ // Keep later glyphs in their original paint slots.
				continue
			}
			inst := u.paintInstance(man, draw.Material.Textures[0], draw.Mesh, true, nil)
			if inst == nil {
				continue
			}
			sd.SetUIPaintReplaced(true)
			glyph := inst.(*orderedGlyph)
			base := glyph.ShaderDataBase
			glyph.TextShaderData = *sd
			if d.bgColor.A() == 0 && !d.isForcedBGColor {
				glyph.BgColor = matrix.ColorTransparent()
			}
			glyph.ShaderDataBase = base
			glyph.SetModel(m)
			glyph.Scissor = clip
			glyph.placement = u.placement(man, false)
		}
		return
	}
	p := u.ToPanel()
	s := p.paintState(false)
	if s != nil {
		p.queueShadow(man, false)
	}
	if pd := p.PanelData(); pd.drawing.IsValid() {
		data := *p.shaderData
		tex := p.Background()
		if s != nil && s.nativeHidden && u.IsType(ElementTypeCheckbox) {
			tex = man.whiteTexture()
			data.UVs = matrix.Vec4{0, 0, 1, 1}
			data.FgColor = s.checkBackground
			data.BorderLen = matrix.Vec2{}
		}
		data.Scissor = p.clipBackground(u.ancestorPaintClip())
		data.OutlineSize = p.usedOutlineSize()
		size, center := p.paintSizeAndCenter()
		originalSize := size
		if s != nil && s.objectFit != "" && tex != nil {
			size, data.UVs = fitImage(s.objectFit, size, u.textureSize, data.UVs)
		}
		rotation := u.entity.Transform.WorldRotation()
		if p.UsesCSSPaint() && rotation == (matrix.Vec3{}) {
			snapPaintBox(&center, &size, man.Host.Window)
		}
		data.Size2D[0], data.Size2D[1] = size[0], size[1]
		model := matrix.Mat4Identity()
		model.Scale(matrix.Vec3{size[0], size[1], 1})
		if rotation != (matrix.Vec3{}) {
			model.Rotate(rotation)
		}
		model.Translate(center)
		if s != nil && s.borderImage != nil && s.borderImage.Source != nil {
			data.BorderRadius = matrix.Vec4{}
			data.BorderLen = matrix.Vec2{}
			data.BorderSize = matrix.Vec4{}
		} else if s != nil && !pd.customMaterial {
			x, y := resolveCSSRadii(data.BorderRadius, s.cornerRadii, originalSize, size)
			data.BorderRadius = x
			data.BgColor = matrix.Color(y.Subtract(x))
		}
		var custom *rendering.Material
		if pd.customMaterial {
			custom = pd.drawing.Material
		}
		model = u.applyPaintTransform(model)
		if u.IsType(ElementTypeCheckbox) && s != nil && !s.nativeHidden && custom == nil && u.ToCheckbox().paintAccent(man, &data, model) {
			p.shaderData.SetUIPaintReplaced(true)
		} else if u.submitPanel(man, tex, &data, model, custom) {
			p.shaderData.SetUIPaintReplaced(true)
		}
	}
	if s != nil {
		p.queueGradients(man)
		p.queueShadow(man, true)
		p.queueBorderImage(man)
		if s.listItem {
			p.queueListMarker(man, s)
		}
	}
}

func (man *Manager) whiteTexture() *rendering.Texture {
	if man.native.white == nil {
		man.native.white = controlTexture(man.Host, assets.TextureSquare)
	}
	return man.native.white
}

func (u *UI) paintInstance(man *Manager, tex *rendering.Texture, mesh *rendering.Mesh, glyph bool, custom *rendering.Material) rendering.DrawInstance {
	if tex == nil || mesh == nil {
		return nil
	}
	n := &man.native
	k := paintKey{u, n.slot}
	n.slot++
	inst := n.primitives[k]
	if inst != nil {
		_, wasGlyph := inst.instance.(*orderedGlyph)
		if inst.custom != custom || inst.texture != tex || inst.mesh != mesh || wasGlyph != glyph {
			inst.instance.Destroy()
			delete(n.primitives, k)
			inst = nil
		}
	}
	if inst == nil {
		mat := &n.panelMaterial
		key := assets.MaterialDefinitionCSSPanel
		var data rendering.DrawInstance
		if glyph {
			mat = &n.glyphMaterial
			key = assets.MaterialDefinitionCSSText
			data = &orderedGlyph{}
		} else {
			data = &orderedPanel{}
		}
		if *mat == nil {
			var err error
			*mat, err = man.Host.MaterialCache().Material(key)
			if err != nil {
				return nil
			}
		}
		data.Base().Setup()
		inst = &nativePrimitive{custom: custom, mesh: mesh, texture: tex, instance: data}
		n.primitives[k] = inst
		var material *rendering.Material
		if custom != nil {
			material = custom.OrderedUIVariant(*mat, man.Host.ShaderCache())
		} else {
			material = (*mat).CreateInstance([]*rendering.Texture{tex})
		}
		man.Host.Drawings.AddDrawing(rendering.Drawing{Mesh: mesh, Material: material, ShaderData: data, Layer: rendering.RenderLayerUI})
	}
	inst.frame = n.frame
	return inst.instance
}
func (u *UI) placement(man *Manager, customShader bool) rendering.UIPaintPlacement {
	n := &man.native
	n.order++
	p := rendering.UIPaintPlacement{View: n.view, RootZ: n.rootZ, Manager: n.manager, Order: n.order}
	i := 0
	for c := u.obliqueAncestorClip(); c != nil; c = c.Parent {
		for j := 0; j < c.Count; j++ {
			if !customShader && i < len(p.Axes) {
				p.Axes[i] = c.Axes[j]
				i++
			} else {
				p.ExtraAxes = append(p.ExtraAxes, c.Axes[j])
			}
		}
	}
	return p
}
func (u *UI) submitPanel(man *Manager, tex *rendering.Texture, data *ShaderData, model matrix.Mat4, custom *rendering.Material) bool {
	inst := u.paintInstance(man, tex, rendering.NewMeshQuad(u.Host().MeshCache()), false, custom)
	if inst == nil {
		return false
	}
	panel := inst.(*orderedPanel)
	base := panel.ShaderDataBase
	panel.ShaderData = *data
	panel.ShaderDataBase = base
	panel.SetModel(model)
	panel.placement = u.placement(man, custom != nil)
	return true
}
func (u *UI) paintQuad(man *Manager, tex *rendering.Texture, model matrix.Mat4, color matrix.Color) {
	if tex == nil {
		tex = man.whiteTexture()
	}
	if tex == nil {
		return
	}
	data := ShaderData{UVs: matrix.Vec4{0, 0, 1, 1}, FgColor: color, Size2D: matrix.Vec4{matrix.Abs(model[0]), matrix.Abs(model[5]), float32(tex.Width), float32(tex.Height)}, Scissor: u.ancestorPaintClip()}
	u.submitPanel(man, tex, &data, u.applyPaintTransform(model), nil)
}
