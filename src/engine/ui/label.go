/******************************************************************************/
/* label.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"math"
	"slices"
	"time"
	"unicode/utf8"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

var (
	LabelFontSize = rendering.BaseFontEMSize * rendering.UIScale
)

type colorRange struct {
	start, end int
	hue, bgHue matrix.Color
}

type glyphBox struct{ Model matrix.Mat4 }

type labelData struct {
	retained        paintLink
	pendingStyle    pendingStyleCache
	decoration      *textDecoration
	sortKey         float32
	runeInstances   []*glyphBox
	runeOffset      matrix.Vec2 // content offset when runeInstances were baked
	highlightRects  []matrix.Vec4
	selectable      bool
	selStart        int
	selEnd          int
	dragAnchorStart int
	dragAnchorEnd   int
	selectionColor  matrix.Color
	clickCount      int
	lastClickTime   time.Time
	renderedText    string
	keyCallbackId   hid.KeyCallbackId
	selEvtIds       labelSelectionEventIds
	selHooksSet     bool

	colorRanges          []colorRange
	text                 string
	textLength           int
	fontSize             float32
	defaultFontSize      bool
	lineHeight           float32
	letterSpacing        float32
	overrideMaxWidth     float32
	fgColor              matrix.Color
	bgColor              matrix.Color
	justify              rendering.FontJustify
	baseline             rendering.FontBaseline
	diffScore            int
	runeShaderData       []*rendering.TextShaderData
	runeDrawings         []rendering.Drawing
	fontFace             rendering.FontFace
	lastRenderWidth      float32
	unEnforcedFGColor    matrix.Color
	unEnforcedBGColor    matrix.Color
	isForcedFGColor      bool
	isForcedBGColor      bool
	wordWrap             bool
	breakWords           bool
	renderRequired       bool
	transparentBG        bool
	textOverflowEllipsis bool
	// The last measurement and what it was measured from. Layout measures a
	// label several times per pass; an unchanged key skips the font work.
	measureKey   labelMeasureKey
	measured     matrix.Vec2
	measureValid bool
	// The origin renderText snapped the glyphs to the pixel grid from, and
	// whether it snapped them at all (see pixelGridOrigin).
	gridOrigin  matrix.Vec2
	gridSnapped bool
	// The last text displayText shaped, and what it was shaped from.
	shaped   string
	shapeKey labelShapeKey
	// The last text renderText fit with an ellipsis, and what it was fit
	// from (see ellipsized).
	ellipsisText string
	ellipsisKey  labelEllipsisKey
}

// labelShapeKey holds what shaping a label's text depends on: the font
// cache applies the same ligatures to a face for its lifetime.
type labelShapeKey struct {
	text string
	face rendering.FontFace
}

// labelEllipsisKey holds what fitting a label's text with an ellipsis
// depends on.
type labelEllipsisKey struct {
	text                                          string
	face                                          rendering.FontFace
	fontSize, lineHeight, letterSpacing, maxWidth float32
}

// labelMeasureKey holds every input that a label's measured size depends on.
// A font cache resolves faces and ligatures the same way for its lifetime,
// so equal keys always measure to equal sizes.
type labelMeasureKey struct {
	text                                          string
	face                                          rendering.FontFace
	baseline                                      rendering.FontBaseline
	fontSize, maxWidth, lineHeight, letterSpacing float32
	selectable, colored, renderer, breakWords     bool
}

func (l *labelData) innerPanelData() *panelData { panic("label isn't a panel") }

type Label UI

func (u *UI) ToLabel() *Label          { return (*Label)(u) }
func (l *Label) Base() *UI             { return (*UI)(l) }
func (l *Label) LabelData() *labelData { return l.elmData.(*labelData) }

func (label *Label) Init(text string) {
	defer tracing.NewRegion("Label.Init").End()
	size := LabelFontSize
	if host := label.Base().Host(); host != nil {
		size = rendering.BaseFontEMSize * host.UIScale()
	}
	label.elmData = &labelData{
		text:           text,
		selectionColor: defaultLabelSelectionColor,
		textLength:     utf8.RuneCountInString(text),
		fgColor:        matrix.ColorWhite(),
		// Transparent (alpha 0) by default so the font renderer blends glyph
		// edges against the label's calculated surface (the real opaque color
		// behind the text) instead of a fixed color, avoiding halos. An opaque
		// bgColor (alpha >= 1) is treated as an intentional text-highlight box.
		bgColor:         matrix.ColorTransparent(),
		fontSize:        size,
		defaultFontSize: true,
		baseline:        rendering.FontBaselineTop,
		justify:         rendering.FontJustifyLeft,
		colorRanges:     make([]colorRange, 0),
		runeDrawings:    make([]rendering.Drawing, 0),
		fontFace:        rendering.FontRegular,
		wordWrap:        true,
		renderRequired:  true,
		lastRenderWidth: 0,
	}
	label.elmType = ElementTypeLabel
	label.postLayoutUpdate = label.labelPostLayoutUpdate
	label.render = label.labelRender
	label.Base().init(matrix.Vec2Zero())
	label.SetText(text)
	label.Base().SetDirty(DirtyTypeGenerated)
	label.entity.OnActivate.Add(func() {
		label.activateDrawings()
		label.Base().activated(&label.LabelData().retained)
		label.LabelData().renderRequired = true
	})
	label.entity.OnDeactivate.Add(func() {
		label.Base().deactivated(&label.LabelData().retained)
		label.deactivateDrawings()
	})
	label.Base().AddEvent(EventTypeDestroy, func() {
		if label.elmData != nil {
			label.clearDrawings()
		}
	})
}

func (label *Label) Show() {
	label.Base().Show()
}

func (label *Label) Hide() {
	label.Base().Hide()
}

func (label *Label) activateDrawings() {
	ld := label.LabelData()
	for _, sd := range ld.runeShaderData {
		sd.Activate()
	}
}

func (label *Label) deactivateDrawings() {
	ld := label.LabelData()
	for _, sd := range ld.runeShaderData {
		sd.Deactivate()
	}
}

func (label *Label) FontFace() rendering.FontFace { return label.LabelData().fontFace }

func (label *Label) colorRange(section colorRange) {
	label.Base().paintChanged()
	ld := label.LabelData()
	end := len(ld.runeShaderData)
	fg, bg := label.resolveFontColors(section.hue, section.bgHue)
	for i := max(0, section.start); i < min(section.end, end); i++ {
		ld.runeShaderData[i].FgColor = fg
		ld.runeShaderData[i].BgColor = bg
	}
}

func (label *Label) clearDrawings() { label.dropGlyphsFrom(0) }

// dropGlyphsFrom destroys the label's glyph drawings from index i on.
func (label *Label) dropGlyphsFrom(i int) {
	ld := label.LabelData()
	for _, sd := range ld.runeShaderData[i:] {
		sd.Destroy()
	}
	// Keep the storage for the next renderText, but drop the references to
	// the destroyed glyphs.
	clear(ld.runeShaderData[i:])
	clear(ld.runeDrawings[i:])
	ld.runeShaderData = ld.runeShaderData[:i]
	ld.runeDrawings = ld.runeDrawings[:i]
}

func (label *Label) labelPostLayoutUpdate() {
	defer tracing.NewFineRegion("Label.labelPostLayoutUpdate").End()
	if label.layout.stylizerControlsHeight() || label.htmlInlineParent() != nil {
		return
	}
	maxWidth := label.MaxWidth()
	l := label.LabelData()
	if l.wordWrap && l.overrideMaxWidth <= 0 {
		maxWidth = label.nonOverrideMaxWidth()
	} else if !l.wordWrap {
		maxWidth = math.MaxFloat32
	}
	label.updateHeight(maxWidth)
}

// HTML line layout measures and positions each text run alongside its siblings.
// Native controls manage their own captions and editable text.
func (label *Label) htmlInlineParent() *Panel {
	if label.entity.Parent == nil || label.LabelData().overrideMaxWidth > 0 {
		return nil
	}
	parent := FirstPanelOnEntity(label.entity.Parent)
	if parent != nil && parent.Base().IsType(ElementTypePanel) && parent.usesHTMLFlow() {
		return parent
	}
	return nil
}

func (label *Label) updateHeight(maxWidth float32) {
	if label.layout.stylizerControlsHeight() {
		return
	}
	m := label.measure(maxWidth)
	label.layout.ScaleHeight(float32(m.Y()))
}

func (label *Label) layoutFontFace() rendering.FontFace {
	ld := label.LabelData()
	if ld.baseline == rendering.FontBaselineLineBox && label.Base().Host().HasRenderer() {
		return label.Base().Host().FontCache().CSSFace(ld.fontFace)
	}
	return ld.fontFace
}
func (label *Label) displayText() string {
	d := label.LabelData()
	host := label.Base().Host()
	if d.baseline != rendering.FontBaselineLineBox || d.letterSpacing != 0 || d.selectable || len(d.colorRanges) > 0 || !host.HasRenderer() {
		return d.text
	}
	if key := (labelShapeKey{d.text, label.layoutFontFace()}); key != d.shapeKey {
		d.shapeKey, d.shaped = key, host.FontCache().ShapeStaticText(key.face, key.text)
	}
	return d.shaped
}

// currentMeasureKey describes what measuring the label at maxWidth depends on.
func (label *Label) currentMeasureKey(maxWidth float32) labelMeasureKey {
	ld := label.LabelData()
	return labelMeasureKey{
		text:          ld.text,
		face:          ld.fontFace,
		baseline:      ld.baseline,
		fontSize:      ld.fontSize,
		maxWidth:      maxWidth,
		lineHeight:    ld.lineHeight,
		letterSpacing: ld.letterSpacing,
		selectable:    ld.selectable,
		colored:       len(ld.colorRanges) > 0,
		renderer:      label.Base().Host().HasRenderer(),
		breakWords:    ld.wordWrap && ld.breakWords,
	}
}

func (label *Label) measure(maxWidth float32) matrix.Vec2 {
	ld := label.LabelData()
	key := label.currentMeasureKey(maxWidth)
	if ld.measureValid && ld.measureKey == key {
		return ld.measured
	}
	size := label.Base().Host().FontCache().MeasureWrappedString(label.layoutFontFace(),
		label.displayText(), ld.fontSize, maxWidth, ld.lineHeight, ld.letterSpacing, key.breakWords)
	ld.measureKey, ld.measured, ld.measureValid = key, size, true
	return size
}

func (label *Label) renderText() {
	defer tracing.NewRegion("Label.renderText").End()
	ld := label.LabelData()
	if ld.textLength == 0 {
		label.clearDrawings()
	} else {
		maxWidth := label.MaxWidth()
		inlineParent := label.htmlInlineParent()
		if inlineParent != nil {
			// Scale() accepts subpixel differences. Allow that same tolerance
			// when fitting (or ellipsizing) text in the measured inline box.
			maxWidth = float32(label.layout.PixelSize().X() + fractionOfPixel)
			if ld.wordWrap {
				// Use the same line breaks as layoutHTMLChildren, including
				// when an unbreakable word overflows the available width.
				lineWidth := inlineParent.htmlAvailableWidth() + fractionOfPixel
				if ld.justify == rendering.FontJustifyRight {
					// The font cache also uses this width as the right edge.
					lineWidth = min(lineWidth, maxWidth)
				}
				maxWidth = lineWidth
			}
		} else if label.entity.Parent != nil && !matrix.Approx(label.entity.Transform.Scale().X(), 0) {
			parent := FirstPanelOnEntity(label.entity.Parent)
			pl := &parent.layout
			contentWidth := pl.PixelSize().X() -
				pl.padding.Horizontal() - pl.border.Horizontal()
			itemOfParent := parent.IsFlex() || parent.IsGrid()
			if itemOfParent {
				// A flex or grid parent sizes the label as one of its items.
				// Filling the parent's width here would undo that, and the
				// next layout would set it back, every other frame.
				contentWidth = label.layout.PixelSize().X() + fractionOfPixel
			}
			if contentWidth > 0 {
				if ld.overrideMaxWidth <= 0 && !itemOfParent {
					// Re-anchor after growing: a transform's position is its
					// CENTER (layoutFloating -> al() = -parentW/2 + selfW/2),
					// so changing the width without re-running layoutFloating
					// leaves the center where the narrow label sat. The glyphs
					// (built below from WorldScale, origin -es.X()/2) would then
					// be emitted ~(newW-oldW)/2 px left of the box and the
					// parent scissor would clip the start of the text. Re-anchor
					// for the new width before the meshes are generated.
					if label.layout.ScaleWidth(float32(contentWidth)) {
						layoutFloating(&label.layout)
					}
				}
				if ld.overrideMaxWidth <= 0 || maxWidth > float32(contentWidth) {
					maxWidth = float32(contentWidth)
				}
			}
		}
		renderMaxWidth := maxWidth
		if inlineParent == nil && !ld.wordWrap {
			renderMaxWidth = math.MaxFloat32
		}
		if inlineParent == nil && !label.layout.stylizerControlsHeight() {
			label.layout.ScaleHeight(float32(label.measure(renderMaxWidth).Height()))
		}

		renderText := label.displayText()
		if ld.textOverflowEllipsis && !ld.wordWrap && maxWidth > 0 {
			renderText = label.ellipsized(renderText, maxWidth)
		}

		// Resolve against the calculated surface so the font cache picks the
		// crisp non-OIT material (both colors opaque) instead of fringing the
		// edges over solid backgrounds.
		fg, bg := label.resolveFontColors(ld.fgColor, ld.bgColor)
		ld.gridOrigin, ld.gridSnapped = label.pixelGridOrigin()
		var grid *matrix.Vec2
		if ld.gridSnapped {
			grid = &ld.gridOrigin
		}
		label.buildGlyphs(renderText, renderMaxWidth, fg, bg, grid)
		ld.renderedText = renderText
		for i := 0; i < len(ld.colorRanges); i++ {
			label.colorRange(ld.colorRanges[i])
		}
	}
}

// ellipsized returns text fit in maxWidth with an ellipsis (see
// fitWithEllipsis). Fitting measures the text once per rune it removes, so
// the result is kept for as long as the text and width stay the same.
func (label *Label) ellipsized(text string, maxWidth float32) string {
	ld := label.LabelData()
	key := labelEllipsisKey{text, label.layoutFontFace(), ld.fontSize, ld.lineHeight, ld.letterSpacing, maxWidth}
	if key != ld.ellipsisKey {
		ld.ellipsisKey, ld.ellipsisText = key, label.fitWithEllipsis(key)
	}
	return ld.ellipsisText
}

// fitWithEllipsis returns the key's text if it fits on one line of the key's
// width. Otherwise it returns the longest start of the text that fits when
// followed by "...", with the "...", or "..." alone.
func (label *Label) fitWithEllipsis(key labelEllipsisKey) string {
	fonts := label.Base().Host().FontCache()
	fits := func(text string) bool {
		m := fonts.MeasureStringWithinWithLetterSpacing(key.face, text, key.fontSize, math.MaxFloat32, key.lineHeight, key.letterSpacing)
		return m.Width() <= matrix.Float(key.maxWidth)
	}
	if fits(key.text) {
		return key.text
	}
	for end := len(key.text); end > 0; {
		if fitted := key.text[:end] + "..."; fits(fitted) {
			return fitted
		}
		_, size := utf8.DecodeLastRuneInString(key.text[:end])
		end -= size
	}
	return "..."
}

// buildGlyphs lays text out as the label's glyph drawings (see glyphRebuild).
func (label *Label) buildGlyphs(text string, maxWidth float32, fg, bg matrix.Color, grid *matrix.Vec2) {
	ld := label.LabelData()
	host := label.Base().Host()
	fonts := host.FontCache()
	cutout := label.usesCutout(ld.bgColor)
	var cutoutOf, cutoutMaterial *rendering.Material
	size := label.layout.PixelSize()
	rebuild := glyphRebuild{label: label}
	fonts.EachWrappedGlyph(host, text, 0, 0, 0, ld.fontSize, maxWidth, fg, bg,
		ld.justify, ld.baseline, matrix.Vec3{size.X(), size.Y(), 1}, true, false,
		label.layoutFontFace(), ld.lineHeight, ld.letterSpacing, grid,
		ld.wordWrap && ld.breakWords, func(g rendering.TextGlyph) {
			if cutout {
				// Use the opaque shader as a glyph cutout: it discards the
				// transparent background and writes opaque foreground pixels.
				if g.Material != cutoutOf {
					cutoutOf, cutoutMaterial = g.Material, fonts.OpaqueMaterial(g.Material)
				}
				g.Material = cutoutMaterial
			}
			rebuild.add(g)
		})
	if added := rebuild.finish(); len(added) > 0 {
		host.Drawings.AddDrawings(added)
	}
}

// glyphRebuild replaces a label's glyph drawings with the glyphs it's given,
// in order. A glyph drawing stays in host.Drawings until it is destroyed, so
// a glyph keeps the drawing already at its index when that draws with the
// same material and mesh, and rewrites its shader data in place: a rebuild
// that adds no glyphs allocates nothing. From the first glyph that can't
// keep its drawing on, the old drawings are destroyed and new ones made.
type glyphRebuild struct {
	label *Label
	count int // glyphs added so far
	kept  int // glyphs that kept the drawing at their index
}

func (r *glyphRebuild) add(g rendering.TextGlyph) {
	ld := r.label.LabelData()
	i := r.count
	r.count++
	if r.kept == i {
		if r.label.canKeepGlyph(i, g.Material, g.Mesh) {
			g.WriteShaderData(ld.runeShaderData[i])
			r.kept++
			return
		}
		r.label.dropGlyphsFrom(i)
	}
	sd := g.NewShaderData()
	ld.runeShaderData = append(ld.runeShaderData, sd)
	ld.runeDrawings = append(ld.runeDrawings, rendering.Drawing{
		Material:   g.Material,
		Mesh:       g.Mesh,
		ShaderData: sd,
		Transform:  &r.label.entity.Transform,
		Layer:      rendering.RenderLayerUI,
		ViewCuller: &r.label.Base().Host().Cameras.UI,
	})
}

// finish destroys the old drawings that no glyph kept, and returns the new
// drawings, which the caller adds to host.Drawings.
func (r *glyphRebuild) finish() []rendering.Drawing {
	if r.kept == r.count {
		r.label.dropGlyphsFrom(r.count)
	}
	if r.kept > 0 {
		// A drawing recomputes its model from the glyph's placement only
		// when the transform it follows changes.
		r.label.entity.Transform.SetDirty()
	}
	return r.label.LabelData().runeDrawings[r.kept:]
}

// canKeepGlyph reports whether the glyph drawing at index i can draw a new
// glyph with material and mesh. The renderer groups drawings by both when
// they are added, so a drawing can't change either.
func (label *Label) canKeepGlyph(i int, material *rendering.Material, mesh *rendering.Mesh) bool {
	ld := label.LabelData()
	return i < len(ld.runeDrawings) && !ld.runeShaderData[i].IsDestroyed() &&
		ld.runeDrawings[i].Material == material && ld.runeDrawings[i].Mesh == mesh
}

func (label *Label) labelRender() {
	defer tracing.NewFineRegion("Label.labelRender").End()
	//label.Base().render() ---v
	label.Base().ExecuteEvent(EventTypeRender)
	maxWidth := label.nonOverrideMaxWidth()
	ld := label.LabelData()
	if !matrix.Approx(ld.lastRenderWidth, maxWidth) {
		ld.lastRenderWidth = maxWidth
		if ld.wordWrap {
			ld.renderRequired = true
		}
	}
	if ld.renderRequired || label.pixelGridChanged() {
		label.renderText()
	}
	label.setLabelScissors()
	if !label.Base().IsActive() {
		label.deactivateDrawings()
	}
	label.updateColors()
	for i := range ld.colorRanges {
		label.colorRange(ld.colorRanges[i])
	}
	ld.renderRequired = false
}

// pixelGridOrigin returns the window position (y down) of the label's center.
// Only axis-aligned text can map a hinted mask directly to device pixels.
func (label *Label) pixelGridOrigin() (origin matrix.Vec2, snapped bool) {
	host := label.Base().Host()
	if host == nil || host.Window == nil {
		return matrix.Vec2{}, false
	}
	m := label.entity.Transform.WorldMatrix()
	if livePaintStates.Load() != 0 {
		m = label.Base().applyPaintTransform(m)
	}
	size := label.layout.PixelSize()
	if m[1] != 0 || m[2] != 0 || m[4] != 0 || m[6] != 0 ||
		!matrix.ApproxTo(m[0], size.X(), fractionOfPixel) || !matrix.ApproxTo(m[5], size.Y(), fractionOfPixel) {
		return matrix.Vec2{}, false
	}
	return matrix.Vec2{matrix.Float(host.Window.Width())/2 + m[12], matrix.Float(host.Window.Height())/2 - m[13]}, true
}

// pixelGridChanged reports whether the label's glyphs would now snap to the
// pixel grid differently than when renderText built them. Glyph drawings
// follow the label's transform, and Clean runs the label's render after every
// layout, which refreshes their scissors, so a move needs no new glyphs unless
// the text is snapped and the move is not by whole pixels.
func (label *Label) pixelGridChanged() bool {
	ld := label.LabelData()
	if len(ld.runeDrawings) == 0 {
		return false
	}
	origin, snapped := label.pixelGridOrigin()
	if snapped != ld.gridSnapped {
		return true
	}
	return snapped && !wholePixelMove(ld.gridOrigin, origin, label.positionError())
}

// positionError bounds, in pixels, the float error in the label's window
// position. Each transform above the label adds its local position with the
// rounding of the largest value involved, so a label in a container
// thousands of pixels tall, such as a long scrolled list, has a position
// that is only known to a fraction of a pixel, wherever it is in the window.
func (label *Label) positionError() matrix.Float {
	magnitude := matrix.Float(0)
	for e := &label.entity; e != nil; e = e.Parent {
		p := e.Transform.Position()
		magnitude += max(matrix.Abs(p.X()), matrix.Abs(p.Y()))
	}
	return gridPositionSteps * magnitude * matrix.FloatEpsilon
}

// gridPhaseTolerance is how far, in pixels, a move may be from whole pixels
// and still keep the glyphs' pixel-grid snapping. It absorbs float error in
// world positions and is far below a visible offset: glyphs snap to quarter
// pixels horizontally and to whole pixels vertically.
const gridPhaseTolerance = 1.0 / 256

// gridPositionSteps is how many of the smallest steps between Floats of a
// given magnitude a label's window position can be off by, per unit of that
// magnitude (see Label.positionError).
const gridPositionSteps = 4

// wholePixelMove reports whether moving between two window positions is a
// whole number of pixels on both axes, within gridPhaseTolerance or the
// positions' float error, whichever is larger. A whole-pixel scroll of a
// long list moves its labels by a fraction off whole pixels, from float
// error alone, and would otherwise rebuild every visible label's glyphs. A
// move within that error is not one that snapping again could show.
func wholePixelMove(from, to matrix.Vec2, positionError matrix.Float) bool {
	d := to.Subtract(from)
	for axis := range d {
		magnitude := max(matrix.Abs(from[axis]), matrix.Abs(to[axis]))
		tolerance := max(gridPhaseTolerance, positionError, gridPositionSteps*magnitude*matrix.FloatEpsilon)
		if !matrix.ApproxTo(d[axis], matrix.Round(d[axis]), tolerance) {
			return false
		}
	}
	return true
}

// usesCutout reports whether the label should render as an opaque glyph cutout
// rather than blending against its calculated surface. This is the case when
// cutout was explicitly requested, or when the parent panel paints an image:
// the panel color is then only a tint for that image, so the real color under
// the text is unknown and filling glyph quads with it would box in the text.
func (label *Label) usesCutout(bg matrix.Color) bool {
	if bg.A() >= 1.0 {
		return false
	}
	if label.LabelData().transparentBG {
		return true
	}
	if label.entity.Parent != nil {
		if p := FirstPanelOnEntity(label.entity.Parent); p != nil {
			if tex := p.Background(); tex != nil && tex.Key != assets.TextureSquare {
				return true
			}
		}
	}
	return false
}

// calculatedSurface returns the opaque "used" color this text visually sits on:
// the parent panel's calculated background, or the manager's root backdrop when
// the label has no parent panel. Used as the glyph-edge blend target so
// anti-aliasing produces no halo.
func (label *Label) calculatedSurface() matrix.Color {
	if label.entity.Parent != nil {
		if p := FirstPanelOnEntity(label.entity.Parent); p != nil {
			return p.CalculatedBGColor()
		}
	}
	if m := label.man.Value(); m != nil {
		return m.RootBackgroundColor()
	}
	return matrix.ColorBlack()
}

// resolveFontColors maps an intended (fg, bg) pair to the colors handed to the
// font shader. When bg is already opaque (alpha >= 1) it is an intentional
// highlight box and the pair is used as-is. Otherwise the glyph blends against
// the label's calculated surface: the foreground is composited over that surface
// to a fully opaque RGB (partial fg transparency folded into the color, so muted
// text stays halo-free) and the background becomes the opaque surface itself.
//
// Both returned colors are opaque, which selects the cheap non-OIT text material
// (see rendering/font.go: opaque iff fg.A==1 && bg.A==1). That matters for
// crispness: the order-independent-transparency material darkens glyph edges
// (a visible fringe over bright solid backgrounds like accent buttons). The
// shader does mix(bg, fg, coverage), so the per-glyph quad is filled with the
// surface color outside the glyph — but since the surface IS the real backdrop,
// that fill is invisible and the anti-aliased edges blend toward the correct
// color with no halo.
func (label *Label) resolveFontColors(fg, bg matrix.Color) (matrix.Color, matrix.Color) {
	if label.usesCutout(bg) {
		// The negative background alpha selects the opaque cutout branch in the
		// text shader. RGB matches the foreground for consistency if this value is
		// inspected before material selection.
		// Negative alpha is the text shader's marker for opaque cutout mode.
		return fg, matrix.NewColor(fg.R(), fg.G(), fg.B(), -1)
	}
	if bg.A() >= 1.0 {
		return fg, bg
	}
	surface := label.calculatedSurface()
	return matrix.ColorOver(fg, surface), surface
}

func (label *Label) updateColors() {
	label.Base().paintChanged()
	ld := label.LabelData()
	fg, bg := label.resolveFontColors(ld.fgColor, ld.bgColor)
	for i := range ld.runeShaderData {
		ld.runeShaderData[i].FgColor = fg
		ld.runeShaderData[i].BgColor = bg
	}
}

func (label *Label) FontSize() float32 { return label.LabelData().fontSize }

func (label *Label) SetFontSize(size float32) {
	label.setFontSize(size, false)
}

func (label *Label) setFontSize(size float32, useDefault bool) {
	ld := label.LabelData()
	ld.defaultFontSize = useDefault
	if ld.fontSize == size {
		return
	}
	ld.fontSize = size
	label.Base().SetDirty(DirtyTypeGenerated)
}

func (label *Label) SetLineHeight(height float32) {
	ld := label.LabelData()
	if ld.lineHeight == height {
		return
	}
	ld.lineHeight = height
	label.Base().SetDirty(DirtyTypeGenerated)
}

func (label *Label) LineHeight() float32 { return label.LabelData().lineHeight }

func (label *Label) SetLetterSpacing(spacing float32) {
	ld := label.LabelData()
	if matrix.Approx(ld.letterSpacing, spacing) {
		return
	}
	ld.letterSpacing = spacing
	ld.renderRequired = true
	label.Base().SetDirty(DirtyTypeGenerated)
}

func (label *Label) LetterSpacing() float32 { return label.LabelData().letterSpacing }

func (label *Label) Text() string { return label.LabelData().text }

func (label *Label) SetText(text string) {
	ld := label.LabelData()
	if ld.text == text {
		return
	}
	ld.text = text
	ld.selStart, ld.selEnd = 0, 0
	label.syncSelectionWatch()
	ld.renderRequired = true
	// TODO:  Put a cap on the length of the string
	ld.textLength = utf8.RuneCountInString(ld.text)
	label.Base().SetDirty(DirtyTypeGenerated)
	ld.colorRanges = ld.colorRanges[:0]
}

func (label *Label) setLabelScissors() {
	s := label.selectionScissor()
	ld := label.LabelData()
	for i := 0; i < len(ld.runeDrawings); i++ {
		ld.runeDrawings[i].ShaderData.(*rendering.TextShaderData).Scissor = s
	}
}

func (label *Label) SetColor(newColor matrix.Color) {
	ld := label.LabelData()
	if ld.isForcedFGColor || ld.fgColor.Equals(newColor) {
		return
	}
	for i := range ld.colorRanges {
		if ld.colorRanges[i].hue.Equals(ld.fgColor) {
			ld.colorRanges[i].hue = newColor
		}
	}
	ld.fgColor = newColor
	label.updateColors()
	for i := range ld.colorRanges {
		label.colorRange(ld.colorRanges[i])
	}
}

func (label *Label) EnforceFGColor(color matrix.Color) {
	ld := label.LabelData()
	ld.unEnforcedFGColor = ld.fgColor
	label.SetColor(color)
	ld.isForcedFGColor = true
}

func (label *Label) UnEnforceFGColor() {
	ld := label.LabelData()
	if !ld.isForcedFGColor {
		return
	}
	ld.isForcedFGColor = false
	label.SetColor(ld.unEnforcedFGColor)
}

func (label *Label) EnforceBGColor(color matrix.Color) {
	ld := label.LabelData()
	ld.unEnforcedBGColor = ld.bgColor
	label.SetBGColor(color)
	ld.isForcedBGColor = true
}

func (label *Label) UnEnforceBGColor() {
	ld := label.LabelData()
	if !ld.isForcedBGColor {
		return
	}
	ld.isForcedBGColor = false
	label.SetBGColor(ld.unEnforcedBGColor)
}

func (label *Label) SetBGColor(newColor matrix.Color) {
	ld := label.LabelData()
	if ld.isForcedBGColor || ld.bgColor.Equals(newColor) {
		return
	}
	for i := range ld.colorRanges {
		if ld.colorRanges[i].bgHue.Equals(ld.bgColor) {
			ld.colorRanges[i].bgHue = newColor
		}
	}
	ld.bgColor = newColor
	label.updateColors()
	for i := range ld.colorRanges {
		label.colorRange(ld.colorRanges[i])
	}
	label.Base().SetDirty(DirtyTypeColorChange)
}

// SetTransparentBackground enables opaque cutout text: pixels outside glyphs
// are discarded while glyph pixels are written through the opaque text pass.
// By default, transparent backgrounds are instead resolved to the parent's
// calculated solid color to preserve smooth anti-aliased edges.
func (label *Label) SetTransparentBackground(enabled bool) {
	ld := label.LabelData()
	if ld.transparentBG == enabled {
		return
	}
	ld.transparentBG = enabled
	ld.renderRequired = true
	label.Base().SetDirty(DirtyTypeGenerated)
}

func (label *Label) SetJustify(justify rendering.FontJustify) {
	ld := label.LabelData()
	if ld.justify == justify {
		return
	}
	ld.justify = justify
	label.Base().SetDirty(DirtyTypeGenerated)
}

func (label *Label) Justify() rendering.FontJustify { return label.LabelData().justify }

func (label *Label) SetBaseline(baseline rendering.FontBaseline) {
	ld := label.LabelData()
	if ld.baseline == baseline {
		return
	}
	ld.baseline = baseline
	label.Base().SetDirty(DirtyTypeGenerated)
}

func (label *Label) SetMaxWidth(maxWidth float32) {
	label.LabelData().overrideMaxWidth = maxWidth
}

func (label *Label) nonOverrideMaxWidth() float32 {
	if label.entity.IsRoot() {
		// TODO:  Return a the window width?
		return math.MaxFloat32
	} else if label.LabelData().wordWrap {
		return label.CalculateMaxWidth()
	} else {
		return float32(label.layout.PixelSize().X())
	}
}

func (label *Label) MaxWidth() float32 {
	mw := label.LabelData().overrideMaxWidth
	if mw <= 0 {
		mw = label.nonOverrideMaxWidth()
	}
	return mw
}

func (label *Label) SetWidthAutoHeight(width float32) {
	defer tracing.NewRegion("Label.SetWidthAutoHeight").End()
	ld := label.LabelData()
	textSize := label.Base().Host().FontCache().MeasureWrappedString(
		ld.fontFace, ld.text, ld.fontSize, width, ld.lineHeight, ld.letterSpacing, ld.wordWrap && ld.breakWords)
	label.layout.Scale(width, float32(textSize.Y()))
}

func (label *Label) findColorRange(start, end int) *colorRange {
	// TODO:  Remove/update overlapped ranges
	ld := label.LabelData()
	return appendColorRange(ld, start, end)
}

// appendColorRange appends a new colorRange seeded with the label's current
// fgColor/bgColor to ld.colorRanges and returns a pointer to the freshly
// stored element. It exists as a small package-private helper so the storage
// invariant (returned pointer is a slice element, not a stack local) can be
// exercised by an in-package unit test without standing up a font cache.
func appendColorRange(ld *labelData, start, end int) *colorRange {
	newRange := colorRange{
		start: start,
		end:   end,
		hue:   ld.fgColor,
		bgHue: ld.bgColor,
	}
	ld.colorRanges = append(ld.colorRanges, newRange)
	return &ld.colorRanges[len(ld.colorRanges)-1]
}

func (label *Label) ColorRange(start, end int, newColor, bgColor matrix.Color) {
	cRange := label.findColorRange(start, end)
	cRange.hue = newColor
	cRange.bgHue = bgColor
	label.colorRange(*cRange)
}

// ClearColorRanges drops every persisted color range overlay on this
// label and re-runs the base color pass. Use this when a consumer
// wants to wipe all overlays without changing the underlying text.
func (label *Label) ClearColorRanges() {
	ld := label.LabelData()
	ld.colorRanges = ld.colorRanges[:0]
	label.updateColors()
}

func (label *Label) BoldRange(start, end int) {
	defer tracing.NewRegion("Label.BoldRange").End()
	cRange := label.findColorRange(start, end)
	ld := label.LabelData()
	cRange.hue = ld.fgColor
	cRange.bgHue = ld.bgColor
	label.colorRange(*cRange)
	label.updateColors()
}

func (label *Label) SetBreakWords(enabled bool) {
	ld := label.LabelData()
	if ld.breakWords != enabled {
		ld.breakWords = enabled
		ld.renderRequired = true
		label.Base().SetDirty(DirtyTypeGenerated)
	}
}

func (label *Label) SetWrap(wrapText bool) {
	defer tracing.NewRegion("Label.SetWrap").End()
	ld := label.LabelData()
	if ld.wordWrap == wrapText {
		return
	}
	ld.wordWrap = wrapText
	ld.renderRequired = true
	label.Base().SetDirty(DirtyTypeGenerated)
}

func (label *Label) SetFontFace(face rendering.FontFace) {
	defer tracing.NewRegion("Label.SetFontFace").End()
	ld := label.LabelData()
	if ld.fontFace == face {
		return
	}
	ld.fontFace = face
	label.Base().SetDirty(DirtyTypeGenerated)
	ld.renderRequired = true
}

func (label *Label) SetTextOverflowEllipsis(ellipsis bool) {
	defer tracing.NewRegion("Label.SetTextOverflowEllipsis").End()
	ld := label.LabelData()
	if ld.textOverflowEllipsis == ellipsis {
		return
	}
	ld.textOverflowEllipsis = ellipsis
	label.Base().SetDirty(DirtyTypeGenerated)
}

func (label *Label) SetFontWeight(weight string) {
	defer tracing.NewRegion("Label.SetFontWeight").End()
	ld := label.LabelData()
	face := ld.fontFace
	switch weight {
	case "normal", "400":
		face = face.RemoveBold()
	case "100", "200", "300":
		face = face.AsLight()
	case "500", "600":
		face = face.AsSemiBold()
	case "bold", "700":
		face = face.AsBold()
	case "bolder", "800", "900":
		face = face.AsExtraBold()
	case "lighter":
		face = face.AsLight()
	}
	label.SetFontFace(face)
}

func (label *Label) SetFontStyle(style string) {
	ld := label.LabelData()
	face := ld.fontFace
	switch style {
	case "normal":
		face = face.RemoveItalic()
	case "italic":
		face = face.AsItalic()
	}
	label.SetFontFace(face)
}

func (label *Label) CalculateMaxWidth() float32 {
	var maxWidth matrix.Float
	parent := label.entity.Parent
	//if parent == nil || (p.Base().layout.Positioning() == PositioningAbsolute && p.FittingContent()) {
	if parent == nil {
		// TODO:  This will need to be bounded by left offset
		maxWidth = matrix.Float(label.Base().Host().Window.GameWidth())
	} else {
		panel := FirstPanelOnEntity(parent)
		o := panel.layout.Padding()
		w := panel.layout.PixelSize().X()
		if panel.FittingContentWidth() {
			w = label.measure(math.MaxFloat32).X() + o.X() + o.Z() + 1
		} else {
			o = o.Add(panel.layout.Border())
			w -= o.X() + o.Z()
		}
		maxWidth = w
	}
	return float32(maxWidth)
}

func (label *Label) Measure() matrix.Vec2 {
	if label.LabelData().wordWrap {
		return label.measure(label.MaxWidth())
	} else {
		return label.measure(math.MaxFloat32)
	}
}

func (label *Label) Clone(to *Label) {
	ld := label.LabelData()
	to.Init(ld.text)
	toLD := to.LabelData()
	toLD.colorRanges = slices.Clone(ld.colorRanges)
	toLD.diffScore = ld.diffScore
	if !ld.defaultFontSize {
		to.SetFontSize(ld.fontSize)
	}
	to.SetLineHeight(ld.lineHeight)
	to.SetLetterSpacing(ld.letterSpacing)
	to.SetMaxWidth(ld.overrideMaxWidth)
	to.SetColor(ld.fgColor)
	to.SetBGColor(ld.bgColor)
	to.SetTransparentBackground(ld.transparentBG)
	to.SetJustify(ld.justify)
	to.SetBaseline(ld.baseline)
	// TODO:  Set font face?
	to.SetWrap(ld.wordWrap)
	to.SetBreakWords(ld.breakWords)
}

func (label *Label) SetSortKey(sortKey float32) {
	ld := label.LabelData()
	if ld.sortKey == sortKey {
		return
	}
	ld.sortKey = sortKey
	// Rebuild the cached glyph draws so they carry the new key.
	label.Base().SetDirty(DirtyTypeGenerated)
}
