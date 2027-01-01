/******************************************************************************/
/* font.go                                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/textures"
)

const (
	distanceFieldRange = 4.0
	invalidRuneProxy   = '_'
)

// Draw these backgrounds behind neighboring letters. With no background,
// keep 2D text on its plane. At canvas Z zero any offset away from the
// camera would put the glyph beyond the far plane.
var overlappingLetters = []rune{'j', 'J', ' '}

type FontJustify int

const (
	FontJustifyLeft = FontJustify(iota)
	FontJustifyCenter
	FontJustifyRight
	FontJustifyJustify
)

type FontBaseline int

const (
	FontBaselineBottom = FontBaseline(iota)
	FontBaselineCenter
	FontBaselineTop
	FontBaselineLineBox
)

var (
	DefaultFontEMSize = BaseFontEMSize * UIScale
)

type fontBinMetrics struct {
	EMSize, LineHeight, Ascender, Descender, UnderlineY, UnderlineThickness float32
}

type fontBinChar struct {
	letter                   rune
	advance                  float32
	planeBounds, atlasBounds [4]float32
}

type fontBin struct {
	fallbacks                         []fontBin
	atlasKey                          string
	strikes                           *fontStrikeSet
	ligatures                         *strings.Replacer
	controlWidths                     [2]float32
	texture                           *Texture
	width, height                     int32
	metrics                           fontBinMetrics
	letters                           map[rune]fontBinChar
	cachedLetters, cachedOrthoLetters map[rune]*cachedLetterMesh
}

type cachedLetterMesh struct {
	mesh           *Mesh
	pxRange        matrix.Vec2
	uvs            matrix.Vec4
	material       *Material
	texture        *Texture
	transformation matrix.Mat4
}

const BaseFontEMSize = 14.0

type FontCache struct {
	fallbacks                    []fontBin
	available                    map[FontFace]bool
	textMaterial                 *Material
	textOrthoMaterial            *Material
	textMaterialTransparent      *Material
	textOrthoMaterialTransparent *Material
	device                       *GPUDevice
	renderCaches                 RenderCaches
	assetDb                      assets.Database
	fontFaces                    map[string]fontBin
	strikeSets                   map[string]*fontStrikeSet
	// cssFaces remembers the face CSSFace picked for each face it was asked
	// about, so layout can ask on every pass without building a name.
	cssFaces    map[FontFace]FontFace
	instanceKey int64
	FaceMutex   sync.RWMutex
}

type TextShaderData struct {
	ShaderDataBase
	UVs     matrix.Vec4
	FgColor matrix.Color
	BgColor matrix.Color
	Scissor matrix.Vec4
	PxRange matrix.Vec2
}

func (s TextShaderData) Size() int {
	return int(ShaderBaseDataSize +
		unsafe.Sizeof([4]float32{}) +
		unsafe.Sizeof(TextShaderData{}.FgColor) +
		unsafe.Sizeof(TextShaderData{}.BgColor) +
		unsafe.Sizeof([4]float32{}) +
		unsafe.Sizeof([2]float32{}))
}

func msdfAtlasPxRange() matrix.Vec2 {
	return matrix.Vec2{distanceFieldRange, distanceFieldRange}
}

func (cache *FontCache) TransparentMaterial(target *Material) *Material {
	defer tracing.NewRegion("FontCache.TransparentMaterial").End()
	if target.SelectRoot() == cache.textMaterial.SelectRoot() {
		return cache.textMaterialTransparent
	} else if target.SelectRoot() == cache.textOrthoMaterial.SelectRoot() {
		return cache.textOrthoMaterialTransparent
	} else if target.SelectRoot() == cache.textMaterialTransparent.SelectRoot() ||
		target.SelectRoot() == cache.textOrthoMaterialTransparent.SelectRoot() {
		return target
	}
	slog.Error("invalid material used for getting transparent text material", "material", target.Id)
	return nil
}

// OpaqueMaterial returns the opaque counterpart for a text material. This is
// used by cutout text: the fragment shader discards pixels outside the glyph,
// leaving a transparent background while writing fully opaque glyph pixels.
func (cache *FontCache) OpaqueMaterial(target *Material) *Material {
	defer tracing.NewRegion("FontCache.OpaqueMaterial").End()
	root := target.SelectRoot()
	if root == cache.textMaterial.SelectRoot() || root == cache.textMaterialTransparent.SelectRoot() {
		return cache.textMaterial.CreateInstance(target.Textures)
	}
	if root == cache.textOrthoMaterial.SelectRoot() || root == cache.textOrthoMaterialTransparent.SelectRoot() {
		return cache.textOrthoMaterial.CreateInstance(target.Textures)
	}
	slog.Error("invalid material used for getting opaque text material", "material", target.Id)
	return nil
}

// nextInstanceKey names the mesh of a glyph that isn't instanced, which gets
// a mesh of its own: "font_", the rune, "_" and a number unique to the cache.
func (cache *FontCache) nextInstanceKey(key rune) string {
	cache.instanceKey++
	name := make([]byte, 0, 32)
	name = append(name, "font_"...)
	name = utf8.AppendRune(name, key)
	name = append(name, '_')
	name = strconv.AppendInt(name, cache.instanceKey, 10)
	return string(name)
}

// Font records are immutable after publication. Copy the record under the lock
// so parallel layout can measure one face while another is first loaded.
func (cache *FontCache) requireFace(face FontFace) fontBin {
	key := face.string()
	cache.FaceMutex.RLock()
	bin, ok := cache.fontFaces[key]
	bin.fallbacks = cache.fallbacks
	cache.FaceMutex.RUnlock()
	if ok {
		return bin
	}
	defer tracing.NewRegion("FontCache.requireFace").End()
	cache.FaceMutex.Lock()
	defer cache.FaceMutex.Unlock()
	if bin, ok = cache.loadFaceLocked(face); ok {
		bin.fallbacks = cache.fallbacks
		return bin
	}

	// Styling can request a weight the family doesn't ship. Try the base
	// metrics for a CSS variant, then the family's regular or unsuffixed
	// face before leaving the family. Share the loaded atlas and meshes.
	plain := FontFace(strings.TrimSuffix(key, ".css"))
	candidates := [...]FontFace{plain, plain.AsRegular(), plain.Base(), FontRegular}
	for i, fallback := range candidates {
		if fallback == face || fallback == "" || slices.Contains(candidates[:i], fallback) {
			continue
		}
		if bin, ok = cache.loadFaceLocked(fallback); ok {
			cache.fontFaces[key] = bin
			bin.fallbacks = cache.fallbacks
			return bin
		}
	}
	return fontBin{}
}

// loadFaceLocked looks up one exact face without re-entering FaceMutex.
func (cache *FontCache) loadFaceLocked(face FontFace) (fontBin, bool) {
	if bin, ok := cache.fontFaces[face.string()]; ok {
		return bin, true
	}
	if cache.assetDb == nil || !cache.initFont(face, cache.assetDb) {
		return fontBin{}, false
	}
	return cache.fontFaces[face.string()], true
}

func (cache *FontCache) PreloadFace(face FontFace) {
	defer tracing.NewRegion("FontCache.PreloadFace").End()
	cache.requireFace(face)
}

func (cache *FontCache) EMSize(face FontFace) float32 {
	return cache.requireFace(face).metrics.EMSize * BaseFontEMSize * UIScaleFor(cache.renderCaches)
}

func NewFontCache(device *GPUDevice, assetDb assets.Database) FontCache {
	defer tracing.NewRegion("rendering.NewFontCache").End()
	return FontCache{
		device:    device,
		assetDb:   assetDb,
		fontFaces: make(map[string]fontBin),
	}
	// TODO:  Deal with the freeing of mesh/shaders/textures
}

func (c fontBinChar) Width() float32 {
	return c.planeBounds[2] - c.planeBounds[0]
}

func (c fontBinChar) Height() float32 {
	return c.planeBounds[3] - c.planeBounds[1]
}

func (c fontBinChar) AtlasWidth() float32 {
	return c.atlasBounds[2] - c.atlasBounds[0]
}

func (c fontBinChar) AtlasHeight() float32 {
	return c.atlasBounds[3] - c.atlasBounds[1]
}

// Compose Latin base/mark pairs for the atlas only. Keep one layout slot
// per input rune so selection, hit testing and the original text stay intact.
func displayRunes(text string) string {
	if !strings.Contains(text, "\xcc") && !strings.Contains(text, "\xcd") {
		return text
	}
	var result []rune
	for i, r := range text {
		if r >= 0x300 && r <= 0x36f && i > 0 {
			base, _ := utf8.DecodeLastRuneInString(text[:i])
			if unicode.Is(unicode.Latin, base) {
				pair := norm.NFC.String(string([]rune{base, r}))
				composed, size := utf8.DecodeRuneInString(pair)
				if size == len(pair) {
					if result == nil {
						result = []rune(text[:i])
					}
					result[len(result)-1] = composed
					r = '\u200b'
				}
			}
		}
		if result != nil {
			result = append(result, r)
		}
	}
	if result == nil {
		return text
	}
	return string(result)
}

func findBinChar(font fontBin, letter rune) fontBinChar {
	ch, _ := resolveGlyph(font, letter)
	return ch
}

// SetFallbackFaces selects alternate atlases before laying out text. Existing
// labels keep their current layout until the next text or style change.
func (cache *FontCache) SetFallbackFaces(faces ...FontFace) {
	cache.FaceMutex.Lock()
	defer cache.FaceMutex.Unlock()
	var bins []fontBin
	for _, face := range faces {
		if b, ok := cache.loadFaceLocked(face); ok {
			bins = append(bins, b)
		}
	}
	cache.fallbacks = bins
}

// The drawer must sample the same atlas that supplied the advance.
func resolveGlyph(font fontBin, r rune) (fontBinChar, *fontBin) {
	if ch, ok := font.letters[r]; ok {
		return ch, nil
	}
	for i := range font.fallbacks {
		f := &font.fallbacks[i]
		if ch, ok := f.letters[r]; ok {
			return ch, f
		}
	}
	return font.letters[invalidRuneProxy], nil
}

func lookupGlyph(letters map[rune]fontBinChar, letter rune) fontBinChar {
	cached, ok := letters[letter]
	if !ok {
		cached = letters[invalidRuneProxy]
	}
	return cached
}

// lineLength returns how many bytes of text start its first line within
// maxWidth: up to and including the first newline, or the last space before
// the line reaches maxWidth. A space that starts the text doesn't count as a
// place to wrap. Text is walked as a string, not converted to runes, so
// measuring and laying out text allocates nothing.
func (cache *FontCache) lineLength(font fontBin, text string, maxWidth, scale, letterSpacing float32, breakWords bool) int {
	spaceIndex := 0 // in runes; 0 is also "no space yet"
	spaceEnd := 0   // the byte offset just past the space at spaceIndex
	wx := float32(0.0)
	previous := rune(-1)
	for i, start := 0, 0; start < len(text); i++ {
		r, size := utf8.DecodeRuneInString(text[start:])
		end := start + size
		last := end == len(text)
		if r == '\n' {
			return end
		} else if unicode.IsSpace(r) && r != '\u00a0' && r != '\u202f' {
			spaceIndex, spaceEnd = i, end
		}
		// TODO:  Optimize this to use a linear array
		ch := findBinChar(font, r)
		wx += ch.advance * scale
		if !last {
			wx += letterSpacing
		}
		// Prefer a normal word boundary. If the first word alone overflows,
		// break before this glyph, keeping at least one glyph on the line.
		// Letter spacing after the last glyph isn't part of the line width.
		if breakWords && spaceIndex == 0 && maxWidth > 0 {
			width := wx
			if !last {
				width -= letterSpacing
			}
			if width > maxWidth && !unicode.IsMark(r) && r != '\u200d' && (i == 0 || previous != '\u200d') {
				if i == 0 {
					return end
				}
				return start
			}
		}
		if wx >= maxWidth && spaceIndex != 0 {
			return spaceEnd
		}
		previous = r
		start = end
	}
	return len(text)
}

func (cache *FontCache) cachedMeshLetter(font fontBin, letter rune, isOrtho bool) *cachedLetterMesh {
	defer tracing.NewRegion("FontCache.cachedMeshLetter").End()
	var outLetter *cachedLetterMesh
	var ok bool
	if isOrtho {
		outLetter, ok = font.cachedOrthoLetters[letter]
	} else {
		outLetter, ok = font.cachedLetters[letter]
	}
	if !ok {
		if isOrtho {
			outLetter = font.cachedOrthoLetters[invalidRuneProxy]
		} else {
			outLetter = font.cachedLetters[invalidRuneProxy]
		}
	}
	return outLetter
}

func (cache *FontCache) createLetterMesh(font fontBin, key rune, c fontBinChar, meshCache *MeshCache) {
	defer tracing.NewRegion("FontCache.createLetterMesh").End()
	mat := cache.textMaterial
	oMat := cache.textOrthoMaterial

	w := c.Width()
	h := -c.Height()

	mesh := NewMeshScreenQuad(meshCache)
	transformation := matrix.Mat4Identity()
	transformation.Scale(matrix.NewVec3(w, h, 1))
	var clm cachedLetterMesh
	clm.mesh = mesh
	clm.material = mat
	clm.texture = font.texture
	clm.transformation = transformation
	uvx := c.atlasBounds[0]
	uvy := c.atlasBounds[3]
	uvw := c.atlasBounds[2] - c.atlasBounds[0]
	uvh := c.atlasBounds[1] - c.atlasBounds[3]
	clm.uvs = matrix.NewVec4(
		uvx/float32(font.width), uvy/float32(font.height),
		uvw/float32(font.width), uvh/float32(font.height))
	clm.pxRange = msdfAtlasPxRange()
	font.cachedLetters[key] = &clm

	clmCpy := clm
	clmCpy.material = oMat
	clmCpy.texture = font.texture
	// TODO:  [PORT] Do we need to clone the mesh anymore?
	//clmCpy.mesh = mesh.Clone()
	clmCpy.mesh = mesh
	font.cachedOrthoLetters[key] = &clmCpy
}

// initFont loads face. Before Init, as in headless tests, the cache has no
// render caches: only the face's metrics load, so text can be measured, and
// there is no atlas or glyph mesh to draw it with.
func (cache *FontCache) initFont(face FontFace, adb assets.Database) bool {
	defer tracing.NewRegion("FontCache.initFont").End()
	bin := fontBin{atlasKey: face.string() + ".png"}
	renders := cache.renderCaches != nil
	out, _ := adb.Read(face.string() + ".bin")
	if len(out) == 0 {
		return false
	}
	if err := parseFontBin(out, &bin); err != nil {
		slog.Error("invalid font metrics", "face", face, "error", err)
		return false
	}
	if renders {
		bin.texture = cache.loadAtlas(face)
		if bin.texture == nil {
			return false
		}
	}
	bin.cachedLetters = make(map[rune]*cachedLetterMesh)
	bin.cachedOrthoLetters = make(map[rune]*cachedLetterMesh)
	// The CSS variant changes layout metrics. Its hinted masks can also
	// paint the base face, using the base face's own advances and breaks.
	for _, suffix := range []string{".strikes.zip", ".css.strikes.zip"} {
		key := face.string() + suffix
		if !adb.Exists(key) {
			continue
		}
		if cache.strikeSets == nil {
			cache.strikeSets = make(map[string]*fontStrikeSet)
		}
		if cache.strikeSets[key] == nil {
			cache.strikeSets[key] = &fontStrikeSet{key: key}
		}
		bin.strikes = cache.strikeSets[key]
		break
	}
	sample := findBinChar(bin, '-')
	cSpace := fontBinChar{
		letter:      ' ',
		advance:     sample.advance,
		planeBounds: sample.planeBounds,
		atlasBounds: [4]float32{0.999, 0.001, 1.0, 0.0},
	}
	const tabRune = '\t'
	const tabSize = 4
	cTab := fontBinChar{
		letter:  tabRune,
		advance: cSpace.advance * 4,
		planeBounds: [4]float32{
			cSpace.planeBounds[0] * tabSize / 2,
			cSpace.planeBounds[1],
			cSpace.planeBounds[2] * tabSize / 2,
			cSpace.planeBounds[3],
		},
		atlasBounds: cSpace.atlasBounds,
	}
	if authored, ok := bin.letters[' ']; ok {
		cSpace.advance = authored.advance
		cTab.advance = authored.advance * 4
	}
	bin.letters[' '] = cSpace
	bin.letters['\u200b'] = fontBinChar{letter: '\u200b'}
	for _, r := range []rune{'\u00a0', '\u202f'} {
		if _, ok := bin.letters[r]; !ok {
			ch := cSpace
			ch.letter = r
			if r == '\u202f' {
				ch.advance *= 0.6
			}
			bin.letters[r] = ch
		}
	}
	bin.letters[tabRune] = cTab
	cReturn := fontBinChar{letter: '\r', advance: 0.0,
		planeBounds: [4]float32{0, 0, 0, 0}, atlasBounds: [4]float32{0.999, 0.001, 1.0, 0.0}}
	bin.letters['\r'] = cReturn
	// bin.letters is keyed by codepoint (not a dense 0..count-1 array), so range
	// over its values to pre-create a mesh for every glyph. Indexing by i would
	// only build meshes for codepoints < count, leaving higher glyphs (symbols,
	// arrows, geometric shapes) to fall back to the invalidRuneProxy.
	if renders {
		for r, fbc := range bin.letters {
			cache.createLetterMesh(bin, r, fbc, cache.renderCaches.MeshCache())
		}
	}
	cache.fontFaces[face.string()] = bin
	return true
}

// loadAtlas returns the glyph atlas texture of face, without mipmaps, or nil
// if it can't be loaded.
func (cache *FontCache) loadAtlas(face FontFace) *Texture {
	textureKey := face.string() + ".png"
	texture, _ := cache.renderCaches.TextureCache().Texture(textureKey, textures.TextureFilterLinear)
	if texture != nil {
		needsReload := texture.IsValid() && texture.MipLevels != 1
		texture.MipLevels = 1
		if needsReload {
			if err := cache.renderCaches.TextureCache().ReloadTexture(textureKey, textures.TextureFilterLinear); err != nil {
				slog.Error("failed to reload font texture without mipmaps", "texture", textureKey, "error", err)
			}
		}
	}
	return texture
}

func (cache *FontCache) Init(caches RenderCaches) error {
	defer tracing.NewRegion("FontCache.Init").End()
	var err error
	mc := caches.MaterialCache()
	if cache.textMaterial, err = mc.Material(assets.MaterialDefinitionText3D); err != nil {
		slog.Error("failed to load the text3d material", "error", err)
		return err
	}
	if cache.textOrthoMaterial, err = mc.Material(assets.MaterialDefinitionText); err != nil {
		slog.Error("failed to load the text material", "error", err)
		return err
	}
	if cache.textMaterialTransparent, err = mc.Material(assets.MaterialDefinitionText3DTransparent); err != nil {
		slog.Error("failed to load the transparent text3d material", "error", err)
		return err
	}
	if cache.textOrthoMaterialTransparent, err = mc.Material(assets.MaterialDefinitionTextTransparent); err != nil {
		slog.Error("failed to load the transparent text material", "error", err)
		return err
	}
	cache.renderCaches = caches
	return nil
}

func (cache *FontCache) RenderMeshes(caches RenderCaches,
	text string, x, y, z, scale, maxWidth float32, fgColor, bgColor matrix.Color,
	justify FontJustify, baseline FontBaseline, rootScale matrix.Vec3, instanced,
	is3D bool, face FontFace, lineHeight float32, cam *cameras.Container) []Drawing {
	return cache.RenderMeshesWithLetterSpacing(caches, text, x, y, z, scale, maxWidth,
		fgColor, bgColor, justify, baseline, rootScale, instanced, is3D, face,
		lineHeight, 0, cam)
}

func (cache *FontCache) RenderMeshesWithLetterSpacing(caches RenderCaches,
	text string, x, y, z, scale, maxWidth float32, fgColor, bgColor matrix.Color,
	justify FontJustify, baseline FontBaseline, rootScale matrix.Vec3, instanced,
	is3D bool, face FontFace, lineHeight, letterSpacing float32, cam *cameras.Container) []Drawing {
	return cache.RenderMeshesOnPixelGrid(caches, text, x, y, z, scale, maxWidth, fgColor, bgColor, justify, baseline, rootScale, instanced, is3D, face, lineHeight, letterSpacing, cam, nil)
}

func (cache *FontCache) RenderMeshesOnPixelGrid(caches RenderCaches,
	text string, x, y, z, scale, maxWidth float32, fgColor, bgColor matrix.Color,
	justify FontJustify, baseline FontBaseline, rootScale matrix.Vec3, instanced,
	is3D bool, face FontFace, lineHeight, letterSpacing float32, cam *cameras.Container, center *matrix.Vec2) []Drawing {
	return cache.AppendWrappedMeshesOnPixelGrid(nil, caches, text, x, y, z, scale, maxWidth, fgColor, bgColor, justify, baseline, rootScale, instanced, is3D, face, lineHeight, letterSpacing, cam, center, false)
}

// TextGlyph is one glyph of laid out text: what to draw it with, and the
// shader data that places it and picks it from its atlas.
type TextGlyph struct {
	Material *Material
	Mesh     *Mesh
	Model    matrix.Mat4
	UVs      matrix.Vec4
	FgColor  matrix.Color
	BgColor  matrix.Color
	PxRange  matrix.Vec2
}

// unclippedScissor lets a glyph draw anywhere, until its owner clips it.
var unclippedScissor = matrix.Vec4{-matrix.FloatMax, -matrix.FloatMax, matrix.FloatMax, matrix.FloatMax}

// NewShaderData returns new shader data that draws the glyph.
func (g *TextGlyph) NewShaderData() *TextShaderData {
	sd := &TextShaderData{ShaderDataBase: NewShaderDataBase()}
	g.WriteShaderData(sd)
	return sd
}

// WriteShaderData makes sd draw the glyph, unclipped. sd may be the shader
// data of a drawing that is already rendering, which then draws this glyph
// instead of its old one.
func (g *TextGlyph) WriteShaderData(sd *TextShaderData) {
	sd.UVs = g.UVs
	sd.FgColor = g.FgColor
	sd.BgColor = g.BgColor
	sd.Scissor = unclippedScissor
	sd.PxRange = g.PxRange
	sd.SetModel(g.Model)
}

// AppendWrappedMeshesOnPixelGrid appends the glyph drawings for text to dst,
// each with new shader data. It uses the same emergency breaks as
// MeasureWrappedString.
func (cache *FontCache) AppendWrappedMeshesOnPixelGrid(dst []Drawing, caches RenderCaches,
	text string, x, y, z, scale, maxWidth float32, fgColor, bgColor matrix.Color,
	justify FontJustify, baseline FontBaseline, rootScale matrix.Vec3, instanced,
	is3D bool, face FontFace, lineHeight, letterSpacing float32, cam *cameras.Container, center *matrix.Vec2, breakWords bool) []Drawing {
	cache.EachWrappedGlyph(caches, text, x, y, z, scale, maxWidth, fgColor, bgColor,
		justify, baseline, rootScale, instanced, is3D, face, lineHeight, letterSpacing,
		center, breakWords, func(g TextGlyph) {
			dst = append(dst, Drawing{
				Material:   g.Material,
				Mesh:       g.Mesh,
				ShaderData: g.NewShaderData(),
				ViewCuller: cam,
			})
		})
	return dst
}

// EachWrappedGlyph lays out text and calls glyph with each of its glyphs,
// in order, so the caller decides what draws them: new drawings, or ones it
// already has. It uses the same emergency breaks as MeasureWrappedString. A
// cache without render caches (see initFont) has nothing to draw with and
// calls glyph for none.
//
// With center, the window position of the text's center, instanced 2D
// text aligns baselines to device pixels and uses hinted masks when available.
func (cache *FontCache) EachWrappedGlyph(caches RenderCaches,
	text string, x, y, z, scale, maxWidth float32, fgColor, bgColor matrix.Color,
	justify FontJustify, baseline FontBaseline, rootScale matrix.Vec3, instanced,
	is3D bool, face FontFace, lineHeight, letterSpacing float32, center *matrix.Vec2,
	breakWords bool, glyph func(TextGlyph)) {
	text = displayRunes(text)
	defer tracing.NewRegion("FontCache.RenderMeshes").End()
	if cache.renderCaches == nil {
		return
	}
	fontFace := cache.requireFace(face)
	if fontFace.texture == nil {
		// Neither the requested face nor a fallback is drawable.
		return
	}
	es := matrix.Vec2T[float32]{float32(rootScale[0]), float32(rootScale[1])}
	left := -es.X() * 0.5
	inverseWidth := 1.0 / es.X()
	inverseHeight := 1.0 / es.Y()
	cx := x * inverseWidth
	cy := y * inverseHeight
	var strike *fontStrike
	onGrid := center != nil && instanced && !is3D
	if onGrid {
		strike = fontFace.strikes.selectSize(cache, scale)
	}
	var material *Material
	if fgColor.A() < 1 || bgColor.A() < 1 {
		if is3D {
			material = cache.textMaterialTransparent
		} else {
			material = cache.textOrthoMaterialTransparent
		}
	} else {
		if is3D {
			material = cache.textMaterial
		} else {
			material = cache.textOrthoMaterial
		}
	}
	// Every glyph samples the face's atlas or the strike's, so look their
	// material instances up once.
	atlasMaterial := material.CreateInstance([]*Texture{fontFace.texture})
	var strikeMaterial *Material
	if strike != nil {
		strikeMaterial = material.CreateInstance([]*Texture{strike.texture})
	}
	g := TextGlyph{FgColor: fgColor, BgColor: bgColor}
	textLen := len(text)
	lineLen := textLen
	current := 0
	lineAdvance := fontFace.metrics.LineHeight * scale
	if lineHeight > 0 {
		lineAdvance = lineHeight
	}
	lineAdvanceNormalized := lineAdvance * inverseHeight
	maxHeight := -lineAdvance
	for current < textLen {
		if maxWidth > 0 {
			lineLen = cache.lineLength(fontFace, text[current:], maxWidth, scale, letterSpacing, breakWords)
		}
		line := text[current : current+lineLen]
		first, _ := utf8.DecodeRuneInString(text[current:])
		lineWidth := float32(0.0)
		if lineLen > 0 || unicode.IsSpace(first) {
			lineWidth = cache.lineWidth(fontFace, line, scale, letterSpacing)
		}
		var xOffset, yOffset float32
		switch justify {
		case FontJustifyRight:
			xOffset = left + (maxWidth - lineWidth)
		case FontJustifyCenter:
			xOffset = -(lineWidth * 0.5)
		case FontJustifyJustify:
			xOffset = left
		case FontJustifyLeft:
			xOffset = left
		default:
			xOffset = left
		}
		switch baseline {
		case FontBaselineLineBox:
			fromTop, _ := fontFace.metrics.cssBaseline(scale, lineAdvance)
			yOffset = es.Y()*.5 - fromTop + fontFace.metrics.Descender*scale
		case FontBaselineTop:
			yOffset = (es.Y() * 0.5) + maxHeight
		case FontBaselineCenter:
			yOffset = maxHeight * 0.5
		case FontBaselineBottom:
		default:
			yOffset = es.Y() * -0.5
		}
		xOffset *= inverseWidth
		yOffset -= fontFace.metrics.Descender * scale
		yOffset *= inverseHeight
		if onGrid {
			// Align the line once, including MSDF fallback glyphs. Retain
			// fractional advances and avoid accumulating rounding over lines.
			penY := float32(center.Y()) - (cy+yOffset)*es.Y()
			yOffset += (penY - matrix.Round(penY)) * inverseHeight
		}
		justifySpaceAdvance := float32(0)
		if justify == FontJustifyJustify && current+lineLen < textLen && maxWidth > lineWidth {
			spaceCount := 0
			for _, c := range line {
				if unicode.IsSpace(c) && c != '\n' {
					spaceCount++
				}
			}
			if spaceCount > 0 {
				justifySpaceAdvance = (maxWidth - lineWidth) / float32(spaceCount)
			}
		}
		if lineLen > 0 || (unicode.IsSpace(first) && first != '\n') {
			for start := 0; start < len(line); {
				c, size := utf8.DecodeRuneInString(line[start:])
				start += size
				if c == '\n' {
					continue
				}
				ch, alternate := resolveGlyph(fontFace, c)
				// Use the replacement glyph's mesh and strike for unsupported runes.
				if alternate == nil && ch.letter == invalidRuneProxy {
					c = invalidRuneProxy
				}
				glyphFace := fontFace
				var mask *strikeGlyph
				g.Material = atlasMaterial
				snap := float32(0)
				if alternate != nil {
					glyphFace = *alternate
					g.Material = material.CreateInstance([]*Texture{glyphFace.texture})
				} else if strike != nil {
					if phases, ok := strike.glyphs[c]; ok {
						pen := float32(center.X()) + (cx+xOffset)*es.X()
						quarters := matrix.Round(4 * pen)
						snap = quarters*.25 - pen
						record := phases[int(quarters)&3]
						mask = &record
						ch.planeBounds = record.plane
						g.Material = strikeMaterial
					}
				}
				xPos := cx + (ch.planeBounds[0] * scale * inverseWidth)
				yPos := cy + (ch.planeBounds[1] * scale * inverseHeight)
				xPos += xOffset + snap*inverseWidth
				yPos += yOffset
				w := ch.Width() * scale * inverseWidth
				h := ch.Height() * scale * inverseHeight
				g.PxRange = msdfAtlasPxRange()
				var clm *cachedLetterMesh = nil
				if instanced {
					clm = cache.cachedMeshLetter(glyphFace, c, !is3D)
					if clm == nil {
						cache.createLetterMesh(glyphFace, c, glyphFace.letters[c], cache.renderCaches.MeshCache())
						clm = cache.cachedMeshLetter(glyphFace, c, !is3D)
					}
				}
				g.Model = matrix.Mat4Identity()
				zPos := z
				if (is3D || bgColor.A() > 0) && slices.Contains(overlappingLetters, c) {
					zPos -= 0.0001
				}
				if mask != nil {
					g.Model.Scale(matrix.NewVec3(w, -h, 1))
					g.Model.Translate(matrix.NewVec3(xPos, yPos+h, zPos))
					g.UVs = mask.uv
					g.UVs[1] = 1 - g.UVs[1] - g.UVs[3]
					g.Mesh = clm.mesh
					g.PxRange = matrix.Vec2{}
				} else if clm == nil {
					g.Mesh = cache.glyphQuad(caches, c, xPos, yPos, zPos, w, h)
					uvx := ch.atlasBounds[0]
					uvy := ch.atlasBounds[1]
					uvw := ch.atlasBounds[2] - ch.atlasBounds[0]
					uvh := ch.atlasBounds[3] - ch.atlasBounds[1]
					g.UVs = matrix.NewVec4(
						uvx/float32(glyphFace.width), uvy/float32(glyphFace.height),
						uvw/float32(glyphFace.width), uvh/float32(glyphFace.height))
				} else {
					// TODO:  Scale and place the mesh based on justify, baseline, etc.
					g.Model.MultiplyAssign(clm.transformation)
					g.Model.Scale(matrix.NewVec3(scale*inverseWidth, scale*inverseHeight, 1.0))
					g.Model.Translate(matrix.NewVec3(xPos, (yPos + h), zPos))
					g.UVs = clm.uvs
					g.Mesh = clm.mesh
				}
				glyph(g)
				cx += ch.advance * scale * inverseWidth
				if start < len(line) {
					cx += letterSpacing * inverseWidth
				}
				if justifySpaceAdvance > 0 && unicode.IsSpace(c) && c != '\n' {
					cx += justifySpaceAdvance * inverseWidth
				}
			}
		}
		cx = x
		cy -= lineAdvanceNormalized
		current += lineLen
	}
}

// lineWidth returns the width of one laid out line: the advance of every
// glyph but newlines, with letterSpacing between them.
func (cache *FontCache) lineWidth(font fontBin, line string, scale, letterSpacing float32) float32 {
	width := float32(0)
	for start := 0; start < len(line); {
		c, size := utf8.DecodeRuneInString(line[start:])
		start += size
		if c != '\n' {
			width += findBinChar(font, c).advance * scale
			if start < len(line) {
				width += letterSpacing
			}
		}
	}
	return width
}

// glyphQuad returns a new mesh for a glyph that isn't instanced: a quad with
// its corner at x, y, z, w wide and h high.
func (cache *FontCache) glyphQuad(caches RenderCaches, c rune, x, y, z, w, h float32) *Mesh {
	var verts [4]Vertex
	verts[0].Position = matrix.NewVec3(x, y, z)
	verts[0].Normal = matrix.NewVec3(0.0, 0.0, 1.0)
	verts[0].UV0 = matrix.Vec2{0.0, 1.0}
	verts[0].Color = matrix.ColorWhite()
	verts[1].Position = matrix.NewVec3(x, y+h, z)
	verts[1].Normal = matrix.NewVec3(0.0, 0.0, 1.0)
	verts[1].UV0 = matrix.Vec2{0.0, 0.0}
	verts[1].Color = matrix.ColorWhite()
	verts[2].Position = matrix.NewVec3(x+w, y+h, z)
	verts[2].Normal = matrix.NewVec3(0.0, 0.0, 1.0)
	verts[2].UV0 = matrix.Vec2{1.0, 0.0}
	verts[2].Color = matrix.ColorWhite()
	verts[3].Position = matrix.NewVec3(x+w, y, z)
	verts[3].Normal = matrix.NewVec3(0.0, 0.0, 1.0)
	verts[3].UV0 = matrix.Vec2{1.0, 1.0}
	verts[3].Color = matrix.ColorWhite()
	indexes := [6]uint32{0, 1, 2, 0, 2, 3}
	return caches.MeshCache().Mesh(cache.nextInstanceKey(c), verts[:], indexes[:])
}

func (cache *FontCache) MeasureString(face FontFace, text string, scale float32) float32 {
	return cache.MeasureStringWithLetterSpacing(face, text, scale, 0)
}

func (cache *FontCache) MeasureStringWithLetterSpacing(face FontFace, text string, scale, letterSpacing float32) float32 {
	text = displayRunes(text)
	return cache.measureString(cache.requireFace(face), text, scale, letterSpacing)
}

// measureString returns the width of the widest line of text, with
// letterSpacing after every glyph that another glyph follows on its line.
func (cache *FontCache) measureString(font fontBin, text string, scale, letterSpacing float32) float32 {
	x, maxX := float32(0.0), float32(0.0)
	for start := 0; start < len(text); {
		r, size := utf8.DecodeRuneInString(text[start:])
		start += size
		if r == '\n' {
			x = 0.0
		} else {
			ch := findBinChar(font, r)
			x += ch.advance * scale
			// A newline is one byte, which no other rune contains.
			if start < len(text) && text[start] != '\n' {
				x += letterSpacing
			}
			maxX = max(maxX, x)
		}
	}
	return maxX
}

func (cache *FontCache) MeasureStringWithin(face FontFace, text string, scale, maxWidth float32, lineHeight float32) matrix.Vec2 {
	return cache.MeasureStringWithinWithLetterSpacing(face, text, scale, maxWidth, lineHeight, 0)
}

func (cache *FontCache) MeasureStringWithinWithLetterSpacing(face FontFace, text string, scale, maxWidth float32, lineHeight float32, letterSpacing float32) matrix.Vec2 {
	return cache.MeasureWrappedString(face, text, scale, maxWidth, lineHeight, letterSpacing, false)
}

// MeasureWrappedString optionally breaks long words that exceed a full line.
func (cache *FontCache) MeasureWrappedString(face FontFace, text string, scale, maxWidth, lineHeight, letterSpacing float32, breakWords bool) matrix.Vec2 {
	text = displayRunes(text)
	fontFace := cache.requireFace(face)
	maxHeight := fontFace.metrics.LineHeight * scale
	if lineHeight != 0 {
		maxHeight = lineHeight
	}
	var x, y float32 = 0.0, 0.0
	for clip := text; len(clip) > 0; {
		count := klib.Clamp(cache.lineLength(fontFace, clip, maxWidth, scale, letterSpacing, breakWords), 0, len(clip))
		x = max(x, cache.measureString(fontFace, clip[:count], scale, letterSpacing))
		y += maxHeight
		clip = clip[count:]
	}
	return matrix.NewVec2(x, y)
}

func (cache *FontCache) StringRectsWithinNew(face FontFace, text string, scale, maxWidth float32) []matrix.Vec4 {
	return cache.StringRectsWithinWithLetterSpacing(face, text, scale, maxWidth, 0, 0)
}

func (cache *FontCache) StringRectsWithinWithLetterSpacing(face FontFace, text string, scale, maxWidth, lineHeight, letterSpacing float32) []matrix.Vec4 {
	text = displayRunes(text)
	defer tracing.NewRegion("FontCache.StringRectsWithinNew").End()
	fontFace := cache.requireFace(face)
	rects := make([]matrix.Vec4, 0)
	current := 0
	var x, y float32 = 0.0, 0.0
	height := fontFace.metrics.LineHeight * scale
	if lineHeight > 0 {
		height = lineHeight
	}
	for current < len(text) {
		count := len(text) - current
		if maxWidth > 0 {
			count = cache.lineLength(fontFace, text[current:], maxWidth, scale, letterSpacing, false)
		}
		line := text[current : current+count]
		current += count
		x = 0.0
		for start := 0; start < len(line); {
			r, size := utf8.DecodeRuneInString(line[start:])
			start += size
			w := float32(0)
			if r != '\n' {
				ch := findBinChar(fontFace, r)
				w = ch.advance * scale
			}
			rects = append(rects, matrix.NewVec4(x, y, w, height))
			if r == '\n' {
				continue
			}
			x += w
			if start < len(line) {
				x += letterSpacing
			}
		}
		y += height
	}
	return rects
}

func (cache *FontCache) LineCountWithin(face FontFace, text string, scale, maxWidth float32) int {
	text = displayRunes(text)
	defer tracing.NewRegion("FontCache.LineCountWithin").End()
	fontFace := cache.requireFace(face)
	lines := 0
	for current := 0; current < len(text); {
		current += cache.lineLength(fontFace, text[current:], maxWidth, scale, 0, false)
		lines++
	}
	return max(1, lines)
}

func (cache *FontCache) MeasureCharacter(face string, r rune, pixelSize float32) matrix.Vec2 {
	ch := findBinChar(cache.requireFace(FontFace(face)), r)
	return matrix.NewVec2(ch.Width()*pixelSize, ch.Height()*pixelSize)
}

func (cache *FontCache) PointOffsetWithin(face FontFace, text string, point matrix.Vec2, scale, maxWidth float32) int {
	return cache.PointOffsetWithinWithLetterSpacing(face, text, point, scale, maxWidth, 0, 0)
}

func (cache *FontCache) PointOffsetWithinWithLetterSpacing(face FontFace, text string, point matrix.Vec2, scale, maxWidth, lineHeight, letterSpacing float32) int {
	defer tracing.NewRegion("FontCache.PointOffsetWithin").End()
	cache.requireFace(face)
	textLen := utf8.RuneCountInString(text)
	idx := textLen
	rects := cache.StringRectsWithinWithLetterSpacing(face, text, scale, maxWidth, lineHeight, letterSpacing)
	for i := 0; i < textLen; i++ {
		width := rects[i].Z()
		height := rects[i].W()
		if (rects[i].X()+width*0.5) > point.X() && ((rects[i].Y()+height) > point.Y() || point.Y() > rects[i].Y()) {
			idx = i
			break
		}
	}
	return idx
}

func (cache *FontCache) Destroy() {
	cache.fallbacks = nil
	cache.textMaterial = nil
	cache.textOrthoMaterial = nil
	cache.textMaterialTransparent = nil
	cache.textOrthoMaterialTransparent = nil
	cache.fontFaces = make(map[string]fontBin)
}

func (cache *FontCache) HasFace(face FontFace) bool {
	cache.FaceMutex.RLock()
	available, seen := cache.available[face]
	cache.FaceMutex.RUnlock()
	if seen {
		return available
	}
	cache.FaceMutex.Lock()
	defer cache.FaceMutex.Unlock()
	if available, seen = cache.available[face]; !seen && cache.assetDb != nil {
		available = cache.assetDb.Exists(string(face) + ".bin")
		if cache.available == nil {
			cache.available = make(map[FontFace]bool)
		}
		cache.available[face] = available
	}
	return available
}

func (cache *FontCache) CSSLineMetrics(face FontFace, size, lineHeight float32) (descent, leading float32) {
	face = cache.CSSFace(face)
	f := cache.requireFace(face)
	if f.letters == nil {
		return (lineHeight - size) / 2, lineHeight - size
	}
	baseline, leading := f.metrics.cssBaseline(size, lineHeight)
	return lineHeight - baseline, leading
}

func (m fontBinMetrics) cssBaseline(size, lineHeight float32) (baseline, leading float32) {
	ascender := matrix.Round(m.Ascender * size)
	descender := matrix.Round(-m.Descender * size)
	leading = lineHeight - ascender - descender
	return ascender + matrix.Floor(leading*0.5), leading
}

func (cache *FontCache) CSSInputWidth(face FontFace, size float32, columns int) float32 {
	face = cache.CSSFace(face)
	w := cache.requireFace(face).controlWidths
	if w[0] == 0 {
		return float32(columns) * cache.MeasureString(face, "0", size)
	}
	average := w[0] * size
	return float32(math.Ceil(float64(float32(columns)*average + max(0, w[1]*size-average))))
}

func parseFontBin(out []byte, bin *fontBin) error {
	read := bytes.NewReader(out)
	var count int32
	if err := binary.Read(read, binary.LittleEndian, &count); err != nil {
		return err
	}
	if err := binary.Read(read, binary.LittleEndian, &bin.width); err != nil {
		return err
	}
	if err := binary.Read(read, binary.LittleEndian, &bin.height); err != nil {
		return err
	}
	if err := binary.Read(read, binary.LittleEndian, &bin.metrics); err != nil {
		return err
	}
	if count < 0 || int64(count)*40 > int64(read.Len()) {
		return fmt.Errorf("invalid font glyph count %d", count)
	}
	bin.letters = make(map[rune]fontBinChar, count)
	for i := int32(0); i < count; i++ {
		var fbc fontBinChar
		var letter uint32
		if err := binary.Read(read, binary.LittleEndian, &letter); err != nil {
			return err
		}
		fbc.letter = rune(letter)
		if err := binary.Read(read, binary.LittleEndian, &fbc.advance); err != nil {
			return err
		}
		if err := binary.Read(read, binary.LittleEndian, &fbc.planeBounds); err != nil {
			return err
		}
		if err := binary.Read(read, binary.LittleEndian, &fbc.atlasBounds); err != nil {
			return err
		}
		bin.letters[fbc.letter] = fbc
	}
	tail := out[len(out)-read.Len():]
	if bytes.HasPrefix(tail, []byte("WDTH")) {
		if len(tail) < 12 {
			return errors.New("truncated font width metrics")
		}
		for i := range bin.controlWidths {
			bin.controlWidths[i] = math.Float32frombits(binary.LittleEndian.Uint32(tail[4+i*4:]))
		}
		tail = tail[12:]
	}
	if bytes.HasPrefix(tail, []byte("LIGA")) {
		var parts []string
		if err := json.Unmarshal(tail[4:], &parts); err != nil {
			return err
		}
		if len(parts)%2 != 0 {
			return fmt.Errorf("incomplete font ligature pair")
		}
		for i := 0; i < len(parts); i += 2 {
			r := []rune(parts[i+1])
			if len(r) != 1 || len([]rune(parts[i])) < 2 {
				return fmt.Errorf("invalid font ligature pair")
			}
			if _, ok := bin.letters[r[0]]; !ok {
				return fmt.Errorf("ligature missing from atlas: %s", parts[i+1])
			}
		}
		bin.ligatures = strings.NewReplacer(parts...)
	}
	return nil
}

func (cache *FontCache) ShapeStaticText(face FontFace, text string) string {
	replacer := cache.requireFace(face).ligatures
	if replacer == nil {
		return text
	}
	return replacer.Replace(text)
}

// CSSFace selects optional browser-layout metrics without changing the atlas
// used by programmatic text or world-space labels. Like HasFace, it decides
// once per face, so layout can call it on every pass.
func (cache *FontCache) CSSFace(face FontFace) FontFace {
	cache.FaceMutex.RLock()
	css, ok := cache.cssFaces[face]
	cache.FaceMutex.RUnlock()
	if ok {
		return css
	}
	css = face
	if variant := FontFace(string(face) + ".css"); cache.HasFace(variant) {
		css = variant
	}
	cache.FaceMutex.Lock()
	if cache.cssFaces == nil {
		cache.cssFaces = make(map[FontFace]FontFace)
	}
	cache.cssFaces[face] = css
	cache.FaceMutex.Unlock()
	return css
}
