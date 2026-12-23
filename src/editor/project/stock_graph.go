// Copyright (c) 2015-present Brent Farris. MIT License.

package project

import (
	"encoding/json"
	"fmt"
	"go/scanner"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering"
)

// Stock keys share the project graph, but never shadow a project alias.
func stockKey(name string) string { return "#stock/" + name }

// A native material's motion shader shares the engine's pass and pipeline.
func motionDependencies(raw []byte, refs map[string]bool) {
	var m struct{ MotionShader string }
	if json.Unmarshal(raw, &m) == nil && m.MotionShader != "" {
		refs[stockKey("rigid_motion.renderpass")] = true
		refs[stockKey("rigid_motion.shaderpipeline")] = true
	}
}

// The engine can request these without an authored reference, including
// fallbacks, hidden UI states and runtime changes to lights and effects.
// Materials pull in their shaders, pipelines, passes and textures by name.
const runtimeStock = `
basic.material unlit.material unlit_transparent.material
text.material text_transparent.material text3d.material text3d_transparent.material
ui.material ui_transparent.material css_text.material css_ui.material
square.png blank_square.png cube.png pbr_default_normal.png pbr_default_metallic_roughness.png
checkbox_atlas.png input_atlas.png plus.png minus.png smoke.png kaiju-icon.png
world_marker.material world_markers.png grid.material
light_depth.material light_depth_csm1.material light_depth_csm2.material
light_depth_masked.material light_depth_masked_csm1.material light_depth_masked_csm2.material
light_depth_skinned.material light_depth_skinned_csm1.material light_depth_skinned_csm2.material
vfx_transparent.material vfx_additive.material vfx_distortion.material vfx_reduced_transparent.material
vfx_cinematic_transparent.material vfx_cinematic_additive.material vfx_cinematic_distortion.material
opaque.renderpass transparent.renderpass swapchain.renderpass
motion.material motion_add.material motion_multiply.material
globals.lua debugger.lua
`

const nativeStock = `
combine.material combine_distortion.material viewport_combine.material viewport_combine_distortion.material
light_cube_depth.material rigid_motion.material skinned_motion.material vfx_motion.material
vfx_upsample.shader vfx_upsample.shaderpipeline mipmap.frag.spv
depth_paged.vert.spv depth_masked_paged.vert.spv pbr_paged.vert.spv virtual_geometry.frag.spv
`

// Read symbolic names from the project's SDK rather than assuming its
// material and texture constants match those compiled into this editor.
var stockConstant = regexp.MustCompile(`(?m)^\s*(\w+)\s*=\s*(?:FontFace\()?"([^"]+)"`)

func (p *Project) indexStock(g *contentGraph, ids map[string]string, stock map[string]bool, web bool) error {
	root := func(name string) {
		if _, ok := stock[name]; ok {
			g.roots[stockKey(name)] = true
		}
	}
	for _, name := range strings.Fields(runtimeStock) {
		root(name)
	}
	if !web {
		for _, name := range strings.Fields(nativeStock) {
			root(name)
		}
	}
	for name := range stock {
		if ids[name] == "" {
			ids[name] = stockKey(name)
		}
		if strings.HasPrefix(name, "LICENSE") || (!web && (strings.HasSuffix(name, ".comp.spv") || strings.HasPrefix(name, "ray_") && strings.HasSuffix(name, ".spv"))) {
			root(name)
		}
		refs := map[string]bool{}
		g.edges[stockKey(name)] = refs
		link := func(key string) {
			if _, ok := stock[key]; ok {
				refs[stockKey(key)] = true
			}
		}
		switch path.Ext(name) {
		case ".bin":
			// FontCache falls back to the regular face for missing styles.
			link("OpenSans-Regular.bin")
			face := strings.TrimSuffix(name, ".bin")
			if ids[face] == "" {
				ids[face] = stockKey(name)
			}
			link(face + ".png")
			link(face + ".strikes.zip")
			link(face + ".css.bin")
			link(face + ".css.strikes.zip")
			link(string(rendering.FontFace(face).AsRegular()) + ".bin")
		case ".material", ".shader", ".shaderpipeline", ".renderpass", ".html", ".lua":
			raw, err := p.fileSystem.ReadFile(path.Join(pfs.StockFolder, name))
			if err != nil {
				return err
			}
			for _, tok := range contentTokens.FindAll(raw, -1) {
				ref := strings.Trim(string(tok), "\"'\x60")
				// Stock WebGPU graphics use the reflected layout plus WGSL.
				if web && strings.HasSuffix(name, ".shader") && strings.HasSuffix(ref, ".spv") {
					continue
				}
				link(ref)
				if strings.HasSuffix(name, ".html") {
					link(ref + ".bin")
				}
			}
			if strings.HasSuffix(name, ".html") {
				link("OpenSans-Regular.bin")
				scanFontUse(string(raw), refs)
			}
			if strings.HasSuffix(name, ".material") {
				motionDependencies(raw, refs)
				link(strings.TrimSuffix(name, ".material") + "_transparent.material")
			}
		}
	}
	for _, file := range []string{"engine/assets/assets_config.go", "engine/assets/assets_config.vk.go", "rendering/font_faces.go"} {
		raw, err := p.fileSystem.ReadEngineFile(file)
		if err != nil {
			continue
		}
		for _, m := range stockConstant.FindAllSubmatch(raw, -1) {
			name := string(m[2])
			if file == "rendering/font_faces.go" {
				name += ".bin"
			}
			if _, ok := stock[name]; ok {
				ids["#go/"+string(m[1])] = stockKey(name)
			}
		}
	}
	// Computed paths cannot in general be inferred by a static packer.
	for _, pattern := range strings.Split(p.Settings.KeepAssets, ",") {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		found := false
		for name, id := range ids {
			if strings.HasPrefix(name, "#go/") {
				continue
			}
			match, err := path.Match(pattern, name)
			if err != nil {
				return fmt.Errorf("always package %q: %w", pattern, err)
			}
			if name == pattern || match {
				g.roots[id] = true
				found = true
			}
		}
		if !found {
			return fmt.Errorf("always package %q matches no content or stock assets", pattern)
		}
	}
	return nil
}

// Ignore comments, unquote escaped paths, and follow SDK constants even
// through package aliases. Keep code references from inactive gameplay paths.
func scanSource(name string, data []byte, ids map[string]string, roots map[string]bool, scan func([]byte, map[string]bool)) {
	var s scanner.Scanner
	f := token.NewFileSet().AddFile(name, -1, len(data))
	s.Init(f, data, func(token.Position, string) {}, 0)
	var source strings.Builder
	var literal string
	var prev token.Token
	for {
		_, kind, lit := s.Scan()
		if kind == token.EOF {
			break
		}
		switch kind {
		case token.STRING:
			value, err := strconv.Unquote(lit)
			if err != nil {
				continue
			}
			if prev == token.ADD {
				value = literal + value
			}
			literal = value
			switch {
			case value == "kaijuengine.com/engine/systems/console":
				roots[stockKey("console.html")] = true
			case value == "kaijuengine.com/engine/ui/markup/css/properties":
				// The generated launcher imports this solely to register CSS.
			case value == "kaijuengine.com/engine/ui", strings.HasPrefix(value, "kaijuengine.com/engine/ui/"), strings.HasPrefix(value, "kaijuengine.com/engine/motion"):
				roots[stockKey("OpenSans-Regular.bin")] = true
			}
			key, _, _ := strings.Cut(value, "#mesh=")
			if id := ids[key]; id != "" {
				roots[id] = true
			}
			scan([]byte(value), roots)
			scanFontUse(value, roots)
			source.WriteString(lit)
		case token.IDENT:
			switch lit {
			case "SetupConsole":
				roots[stockKey("console.html")] = true
			case "CreateDrawingsPBR":
				roots[stockKey("pbr.material")] = true
			case "FontCache", "FontFace", "SetFontFace", "SetText", "RenderMeshes", "MeasureString":
				roots[stockKey("OpenSans-Regular.bin")] = true
			}
			if id := ids["#go/"+lit]; id != "" {
				roots[id] = true
			}
			source.WriteString(lit)
		default:
			source.WriteString(kind.String())
		}
		source.WriteByte(' ')
		if kind != token.STRING && kind != token.ADD {
			literal = ""
		}
		prev = kind
	}
	scanFontUse(source.String(), roots)
}

var fontStyleUse = regexp.MustCompile(`(?i)(?:font(?:-weight|-style)?\s*:\s*[^;}"]*|setfont(?:weight|style)\s*\(\s*"\s*[^"]*)`)
var fontTokens = regexp.MustCompile(`(?i)\b(100|200|300|500|600|700|800|900|bold|bolder|lighter|italic|oblique)\b`)
var fontTags = regexp.MustCompile(`(?i)<(b|strong|th|h[1-6]|address|cite|dfn|em|i|var|code|kbd|pre|samp)\b`)

func scanFontUse(text string, refs map[string]bool) {
	for _, m := range fontTags.FindAllStringSubmatch(text, -1) {
		switch strings.ToLower(m[1]) {
		case "code", "kbd", "pre", "samp":
			refs[stockKey("JetBrainsMono-Regular.bin")] = true
		case "address", "cite", "dfn", "em", "i", "var":
			refs["#italic"] = true
		default:
			refs["#bold"] = true
		}
	}
	if strings.Contains(text, "monospace") {
		refs[stockKey("JetBrainsMono-Regular.bin")] = true
	}
	for _, m := range fontStyleUse.FindAllString(text, -1) {
		for _, v := range fontTokens.FindAllString(m, -1) {
			switch strings.ToLower(v) {
			case "100", "200", "300", "lighter":
				refs["#light"] = true
			case "500", "600":
				refs["#semi"] = true
			case "bold", "700":
				refs["#bold"] = true
			case "bolder", "800", "900":
				refs["#extra"] = true
			case "italic", "oblique":
				refs["#italic"] = true
			}
		}
	}
	for method, key := range map[string]string{"AsLight": "#light", "AsSemiBold": "#semi", "AsBold": "#bold", "AsExtraBold": "#extra", "AsItalic": "#italic"} {
		if strings.Contains(text, method) {
			refs[key] = true
		}
	}
}

// Styles can be inherited across documents. Take the union of reachable
// declarations and keep matching variants for each reachable family.
func selectFontStyles(seen map[string]bool, visit func(string)) {
	if seen["#bold"] || seen["#italic"] || seen["#semi"] || seen["#extra"] || seen["#light"] {
		visit(stockKey("OpenSans-Regular.bin"))
	}
	var faces []rendering.FontFace
	for key := range seen {
		name, ok := strings.CutPrefix(key, stockKey(""))
		if !ok || !strings.HasSuffix(name, ".bin") {
			continue
		}
		face := rendering.FontFace(strings.TrimSuffix(strings.TrimSuffix(name, ".bin"), ".css"))
		if !slices.Contains(faces, face) {
			faces = append(faces, face)
		}
	}
	for _, face := range faces {
		add := func(f rendering.FontFace) {
			visit(stockKey(string(f) + ".bin"))
			if seen["#italic"] {
				visit(stockKey(string(f.AsItalic()) + ".bin"))
			}
		}
		add(face)
		if seen["#light"] {
			add(face.AsLight())
		}
		if seen["#semi"] {
			add(face.AsSemiBold())
		}
		if seen["#bold"] {
			add(face.AsBold())
		}
		if seen["#extra"] {
			add(face.AsExtraBold())
		}
	}
}
