package ui

import (
	"cmp"
	"fmt"
	"slices"
	"sync/atomic"
	"weak"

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

type nativePrimitive struct {
	custom   *rendering.Material
	mesh     *rendering.Mesh
	texture  *rendering.Texture
	instance rendering.DrawInstance
	frame    uint64 // the full walk that last painted it
	// culled is set while the primitive paints nothing, such as a glyph
	// scrolled out of its clip. It is kept, not drawn, so scrolling back
	// does not create it again (see nativePaint.skipSlot).
	culled bool
}

func (p *nativePrimitive) cull() {
	if !p.culled {
		p.culled = true
		p.instance.Base().Deactivate()
	}
}

func (p *nativePrimitive) uncull() {
	if p.culled {
		p.culled = false
		p.instance.Base().Activate()
	}
}

type isolationLayer struct {
	view   *rendering.RenderView
	target *rendering.RenderTarget
	// texture is the target output the last full walk composited, nil while
	// the renderer has not realized it yet.
	texture   *rendering.Texture
	composite *nativePrimitive
	frame     uint64
}

// nativePaint is a manager's CSS paint: the primitives of every element it
// painted, and the state of the walk painting them (see paint_retained.go).
type nativePaint struct {
	records                      map[*UI]*elementPaint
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
	// extraAxes holds the clip axes of the placement being made beyond those
	// that fit in UIPaintPlacement.Axes.
	extraAxes []matrix.Vec4
	// transforms holds the CSS transforms of the label being painted, so its
	// glyphs share one walk of its ancestors (see paintTransformSteps).
	transforms []paintTransformStep
	// space is where the element being painted is placed, and nodes are
	// the scroll nodes registered with the renderer (see scroll_nodes.go).
	// nodesMoved is set when a scroll may have moved a node since the last
	// paint.
	space      paintSpace
	nodes      []*scrollNode
	nodesMoved atomic.Bool

	// box is the record of the element being painted, and slot its next
	// slot. grew is set when a repaint uses more slots than the last full
	// walk did.
	box        *elementPaint
	grew       bool
	repainting bool

	// What the last full walk depended on besides the elements it painted.
	self          weak.Pointer[Manager]
	roots         []paintedRoot
	width, height int
	// foreign is set when the last full walk painted an element of another
	// manager, whose marks go to that manager.
	foreign bool

	marks         paintMarks
	restoreQueued atomic.Bool
	// headless keeps the paint marks without a renderer, for tests that call
	// paintFrame themselves.
	headless bool
}

func comparePaintPhase(a, b cssPaintEntry) int { return cmp.Compare(a.phase, b.phase) }

func (man *Manager) clearPaint() {
	n := &man.native
	n.restoreQueued.Store(false)
	for u, rec := range n.records {
		rec.destroy(u)
	}
	for _, layer := range n.layers {
		man.releaseLayer(layer)
	}
	man.releaseScrollNodes()
	clear(n.roots)
	n.records, n.layers, n.roots = nil, nil, n.roots[:0]
	n.frame, n.view, n.box = 0, nil, nil
	// The manager can be initialized again on another host (see Shutdown).
	n.panelMaterial, n.glyphMaterial = nil, nil
	n.white, n.checkMasks = nil, nil
}

func (man *Manager) releaseLayer(l *isolationLayer) {
	if l.composite != nil {
		l.composite.instance.Destroy()
	}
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
	if man.Host.HasRenderer() {
		man.paintFrame()
	}
}

// A full walk or Suspend can retire a hidden subtree's ordered drawings.
// Activation may run on a worker, partway through showing that subtree.
// Let the normal paint satisfy the request if it still runs this frame,
// otherwise rebuild once after all updaters have finished.
func (man *Manager) requestPaintRestore() {
	if man.native.restoreQueued.CompareAndSwap(false, true) {
		// A preview's own dirty marks go to its manager, which need
		// not be the one painting this tree.
		man.native.marks.structure.Store(true)
		man.Host.RunAfterUpdate(man.restorePaint)
	}
}

func (man *Manager) restorePaint() {
	if man.native.restoreQueued.Load() {
		man.paintFrame()
	}
}

// paintFrame brings the CSS primitives up to date with the UI: with a full
// walk when the paint structure may have changed, otherwise by repainting
// the elements marked since the last paint (see paint_retained.go).
func (man *Manager) paintFrame() {
	man.native.restoreQueued.Store(false)
	dirty := man.native.marks.take()
	walk := man.walkNeeded()
	// Whatever moved an element may have moved or resized a scroll node.
	// Placing the nodes first gives the paint their current offsets.
	if man.native.nodesMoved.Swap(false) || walk || len(dirty) > 0 {
		man.syncScrollNodes()
		walk = walk || man.native.marks.structure.Load()
	}
	// A repaint that does not fit its record stops at once; the full walk
	// then paints everything in the same frame.
	if walk || !man.repaint(dirty) {
		man.fullWalk()
	}
	man.native.marks.done(len(dirty))
}

// fullWalk paints every element of the manager's trees, in paint order.
func (man *Manager) fullWalk() {
	n := &man.native
	n.marks.structure.Store(false)
	if n.records == nil {
		n.records = make(map[*UI]*elementPaint)
		n.layers = make(map[*UI]*isolationLayer)
	}
	if n.self.Value() != man {
		n.self = weak.Make(man)
	}
	n.frame++
	n.order = 0
	n.view = nil
	n.foreign = false
	for _, node := range n.nodes {
		node.custom = false // set again as the walk paints custom shaders
	}
	clear(n.roots)
	n.roots = n.roots[:0]
	n.width, n.height = man.Host.Window.GameWidth(), man.Host.Window.GameHeight()
	for _, root := range man.itrRoots {
		if root == man.modal || root == man.backdrop || !root.canPaint() {
			continue
		}
		n.rootZ = man.rootPaintZ(root)
		n.roots = append(n.roots, paintedRoot{root, n.rootZ})
		man.visitPaintRoot(root)
	}
	for _, u := range [...]*UI{man.backdrop, man.modal} {
		if u != nil && u.canPaint() {
			n.rootZ = man.rootPaintZ(u)
			n.roots = append(n.roots, paintedRoot{u, n.rootZ})
			u.queuePaintTree(man, 0)
		}
	}
	man.sweepPaint()
}

func (man *Manager) visitPaintRoot(u *UI) {
	if !u.canPaint() || u == man.modal || u == man.backdrop {
		return
	}
	if u.man != man.native.self {
		man.native.foreign = true
	}
	if !u.IsType(ElementTypeLabel) && (u.ToPanel().paintState(false) != nil || u.ToPanel().SortKey() != 0) {
		n := &man.native
		rootZ := n.rootZ
		n.rootZ += u.ToPanel().SortKey()
		u.queuePaintTree(man, 0)
		n.rootZ = rootZ
		return
	}
	u.restoreNativePaint()
	if u.IsType(ElementTypeLabel) {
		if d := u.ToLabel().LabelData(); d.selectable || d.decoration != nil || d.sortKey != 0 {
			rootZ := man.native.rootZ
			man.native.rootZ += d.sortKey
			u.queuePaintBox(man)
			man.native.rootZ = rootZ
		}
		return
	}
	for _, e := range u.entity.Children {
		if c := FirstOnEntity(e); c != nil {
			man.visitPaintRoot(c)
		}
	}
}

func (u *UI) restoreNativePaint() {
	if u.IsType(ElementTypeLabel) {
		for _, sd := range u.ToLabel().LabelData().runeShaderData {
			sd.SetUIPaintReplaced(false)
		}
	} else {
		u.shaderData.SetUIPaintReplaced(false)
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
	n.box.layer = layer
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
		man.compositeLayer(u, layer, opacity)
	}
}

// compositeLayer paints the layer that u's subtree was painted into back
// onto the view around it, once the renderer has realized its texture.
func (man *Manager) compositeLayer(u *UI, layer *isolationLayer, opacity float32) {
	tex, err := layer.target.Texture(rendering.RenderTargetOutputColor)
	if err != nil {
		layer.texture = nil
		return
	}
	layer.texture = tex
	width, height := float32(man.Host.Window.GameWidth()), float32(man.Host.Window.GameHeight())
	m := matrix.Mat4Identity()
	m.Scale(matrix.NewVec3(width, height, 1))
	data := ShaderData{UVs: matrix.Vec4{0, 0, 1, 1}, FgColor: matrix.Color{1, 1, 1, opacity}, Size2D: matrix.NewVec4(width, height, -width, height), Scissor: matrix.NewVec4(-width, -height, width, height)}
	// The composite belongs to the layer, not to u's record, so it takes its
	// paint order here rather than from a slot. It covers the window, where
	// no scroll moves it; the layer's content scrolls inside the texture.
	man.native.order++
	man.native.space = worldSpace()
	mesh := man.quadMesh()
	if inst := man.primitiveAt(&layer.composite, tex, mesh, false, nil); inst != nil {
		man.writePanel(u, inst.(*orderedPanel), mesh, &data, m, false)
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
	w, h := man.Host.Window.GameWidth(), man.Host.Window.GameHeight()
	t, err := man.Host.RenderTargets.Create(rendering.RenderTargetOptions{Name: name, Width: w, Height: h, ResizeMode: rendering.RenderTargetResizeModeMatchWindow})
	if err != nil {
		return nil
	}
	v, err := man.Host.RenderViews.Create(rendering.RenderViewOptions{Name: name, Target: t, LayerMask: rendering.RenderLayerUI, Clear: true, Sort: -100000 - depth, UIIsolation: true})
	if err != nil {
		man.Host.RenderTargets.Destroy(name)
		return nil
	}
	l := &isolationLayer{view: v, target: t, frame: n.frame}
	n.layers[u] = l
	return l
}

func (u *UI) suppressPaintSubtree() {
	// Zero opacity or an empty clip can suppress the original drawing
	// even before the first retained box has been painted.
	u.paintLink().needsRestore = true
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

// queuePaintBox paints u's own box, not its children, as the full walk
// reaches it, and records what it painted where (see elementPaint).
func (u *UI) queuePaintBox(man *Manager) {
	n := &man.native
	rec := n.beginBox(u)
	u.paintBox(man)
	rec.count = n.slot
}

// paintBox writes the primitives of u's own box into its record, from the
// first slot, at the paint order, view and root Z set on man.native.
func (u *UI) paintBox(man *Manager) {
	n := &man.native
	n.slot, n.grew = 0, false
	n.box.show()
	n.space = man.paintSpace(u)
	if u.IsType(ElementTypeLabel) {
		u.ToLabel().paintGlyphs(man)
	} else {
		u.ToPanel().paintPanel(man)
	}
}

func (l *Label) paintGlyphs(man *Manager) {
	u := l.Base()
	l.paintTextEffects(man)
	d := l.LabelData()
	// Culling against the clips inside the label's scroll node, not the
	// node's own, keeps a scroll from culling or showing glyphs.
	clip := man.native.space.clip
	world := u.entity.Transform.WorldMatrix()
	transparentBG := d.bgColor.A() == 0 && !d.isForcedBGColor
	n := &man.native
	n.transforms = u.paintTransformSteps(n.transforms[:0])
	for i, draw := range d.runeDrawings {
		if len(draw.Material.Textures) == 0 {
			continue
		}
		sd := d.runeShaderData[i]
		m := applyPaintTransformSteps(matrix.Mat4Multiply(sd.InitModel, world), n.transforms)
		if glyphOutsideClip(m, clip) {
			sd.SetUIPaintReplaced(true)
			n.skipSlot() // Keep later glyphs in their original paint slots.
			continue
		}
		inst := u.paintInstance(man, draw.Material.Textures[0], draw.Mesh, true, nil)
		if inst == nil {
			continue
		}
		sd.SetUIPaintReplaced(true)
		man.writeGlyph(u, inst.(*orderedGlyph), draw.Mesh, sd, transparentBG, m, clip)
	}
}

func (p *Panel) paintPanel(man *Manager) {
	u := p.Base()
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
			data.FgColor = s.backgroundColor
			data.BorderLen = matrix.Vec2{}
		}
		data.Scissor = p.clipBackground(man.native.space.clip)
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
			data.BgColor = matrix.ColorFromVec4(y.Subtract(x))
		}
		var custom *rendering.Material
		if pd.customMaterial {
			custom = pd.drawing.Material
		}
		model = u.applyPaintTransform(model)
		if s != nil && s.backgroundImage != nil && custom == nil && !u.IsType(ElementTypeCheckbox) {
			tex = p.paintBackgroundImage(man, s, &data, model, size)
			data.Size2D[2], data.Size2D[3] = matrix.Float(tex.Width), matrix.Float(tex.Height)
		}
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

// quadMesh returns the mesh every CSS panel primitive draws. The mesh
// cache keeps it, so finding it again does not allocate.
func (man *Manager) quadMesh() *rendering.Mesh {
	return rendering.NewMeshQuad(man.Host.MeshCache())
}

// paintInstance returns the primitive for the next slot of the element
// being painted, for tex and mesh, or nil when there is nothing to paint.
// The caller writes its data next.
func (u *UI) paintInstance(man *Manager, tex *rendering.Texture, mesh *rendering.Mesh, glyph bool, custom *rendering.Material) rendering.DrawInstance {
	if tex == nil || mesh == nil {
		return nil
	}
	at := man.native.nextSlot()
	if at == nil {
		return nil
	}
	return man.primitiveAt(at, tex, mesh, glyph, custom)
}

// primitiveAt returns the primitive kept at at, first replacing one made
// for another texture, mesh or material, or creating it.
func (man *Manager) primitiveAt(at **nativePrimitive, tex *rendering.Texture, mesh *rendering.Mesh, glyph bool, custom *rendering.Material) rendering.DrawInstance {
	n := &man.native
	inst := *at
	if inst != nil {
		_, wasGlyph := inst.instance.(*orderedGlyph)
		if inst.custom != custom || inst.texture != tex || inst.mesh != mesh || wasGlyph != glyph {
			inst.instance.Destroy()
			inst, *at = nil, nil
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
		// The renderer has no copy of a new instance yet.
		data.Base().MarkDataChanged()
		inst = &nativePrimitive{custom: custom, mesh: mesh, texture: tex, instance: data}
		*at = inst
		var material *rendering.Material
		if custom != nil {
			material = custom.OrderedUIVariant(*mat, man.Host.ShaderCache())
		} else {
			material = (*mat).CreateInstance([]*rendering.Texture{tex})
		}
		man.Host.Drawings.AddDrawing(rendering.Drawing{Mesh: mesh, Material: material, ShaderData: data, Layer: rendering.RenderLayerUI})
	}
	inst.frame = n.frame
	inst.uncull()
	return inst.instance
}

// placement returns where the primitive of the current slot goes in paint
// order, the scroll node it is placed by, and the clip axes that do not fit
// in its Axes. The extra axes are only valid until the next call.
func (u *UI) placement(man *Manager, customShader bool) (rendering.UIPaintPlacement, []matrix.Vec4) {
	n := &man.native
	p := rendering.UIPaintPlacement{View: n.view, RootZ: n.rootZ, Manager: n.manager, Order: n.order}
	if node := n.space.node; node != nil && !customShader {
		p.Node = node.id
	}
	extra := n.extraAxes[:0]
	i := 0
	for c := u.obliqueAncestorClip(); c != nil; c = c.Parent {
		for j := 0; j < c.Count; j++ {
			if !customShader && i < len(p.Axes) {
				p.Axes[i] = c.Axes[j]
				i++
			} else {
				extra = append(extra, c.Axes[j])
			}
		}
	}
	n.extraAxes = extra
	return p, extra
}
func (u *UI) submitPanel(man *Manager, tex *rendering.Texture, data *ShaderData, model matrix.Mat4, custom *rendering.Material) bool {
	mesh := man.quadMesh()
	inst := u.paintInstance(man, tex, mesh, false, custom)
	if inst == nil {
		return false
	}
	man.writePanel(u, inst.(*orderedPanel), mesh, data, model, custom != nil)
	return true
}
func (u *UI) paintQuad(man *Manager, tex *rendering.Texture, model matrix.Mat4, color matrix.Color) {
	if tex == nil {
		tex = man.whiteTexture()
	}
	if tex == nil {
		return
	}
	data := ShaderData{UVs: matrix.Vec4{0, 0, 1, 1}, FgColor: color, Size2D: matrix.NewVec4(matrix.Abs(model[0]), matrix.Abs(model[5]), tex.Width, tex.Height), Scissor: man.native.space.clip}
	u.submitPanel(man, tex, &data, u.applyPaintTransform(model), nil)
}
