package project

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/rendering/lighting"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// Read each owner once, including code literals and nested submesh references.
// Explicit exports are roots for dynamically selected content.
type contentGraph struct {
	edges map[string]map[string]bool
	roots map[string]bool
}

var contentTokens = regexp.MustCompile("[a-zA-Z0-9_.-]+|[\"'`][^\"'`\n]+[\"'`]")
var bareTokens = regexp.MustCompile("[a-zA-Z0-9_.-]+")

func (p *Project) packageContent() ([]db.CachedContent, error) {
	return p.collectMaterials(&archiveMaterials{programs: map[string][]byte{}, embedded: map[string][]byte{}})
}

func (p *Project) collectMaterials(materials *archiveMaterials) ([]db.CachedContent, error) {
	return p.collectContent(materials, map[string][]byte{}, nil, false)
}

func (p *Project) collectContent(materials *archiveMaterials, motions map[string][]byte, stock map[string]bool, debugConsole bool) ([]db.CachedContent, error) {
	switch p.Settings.MaterialQuality {
	case "", "Desktop", "Handheld", "Mobile":
	default:
		return nil, fmt.Errorf("invalid MaterialQuality %q, choose Desktop, Handheld, Mobile or blank", p.Settings.MaterialQuality)
	}
	materialErrors := map[string]error{}
	uiErrors := map[string]error{}
	motionAssets := map[string]bool{}
	list, err := p.cacheDatabase.Snapshot()
	if err != nil {
		return nil, err
	}
	review, ids, err := resolveAlwaysPackage(&p.fileSystem, list, stock, p.Settings.KeepAssets)
	if err != nil {
		return nil, err
	}
	// Debug tombstone checks have no stock index. Only release packaging
	// can reject unmatched expressions.
	if stock != nil && len(review.Warnings) > 0 {
		return nil, errors.New(strings.Join(review.Warnings, "\n"))
	}
	graph := contentGraph{edges: map[string]map[string]bool{}, roots: map[string]bool{}}
	for id := range review.Assets {
		graph.roots[id] = true
	}
	if stock != nil {
		if err := p.indexStock(&graph, ids, stock, materials.web); err != nil {
			return nil, err
		}
		// The debug bootstrap opens the console even when the game's own
		// source never imports it. Follow its font dependencies as well.
		if debugConsole {
			graph.roots[stockKey("console.html")] = true
		}
	}
	if id := p.Settings.EntryPointStage; id != "" {
		if ids[id] == "" {
			return nil, fmt.Errorf("missing entry stage %s", id)
		}
		graph.roots[id] = true
	}
	// Lighting profiles can be the only owner of a graph. Include disabled
	// passes as well, since runtime overrides may enable them.
	lights, err := lighting.ReadProject(&p.fileSystem)
	if err != nil {
		return nil, err
	}
	cameraAssets := map[string]bool{}
	include := func(profile lighting.Profile) {
		for _, pass := range profile.Post.Passes {
			if pass.Effect == lighting.CameraGraph {
				graph.roots[pass.Asset] = true
				cameraAssets[pass.Asset] = true
			}
		}
	}
	include(lights.Default)
	for _, profile := range lights.Overrides {
		include(profile)
	}
	scan := func(data []byte, refs map[string]bool) {
		for _, token := range contentTokens.FindAll(data, -1) {
			value := strings.Trim(string(token), "\"'`")
			value, _, _ = strings.Cut(value, "#mesh=")
			if id := ids[value]; id != "" {
				refs[id] = true
				continue
			}
			if strings.ContainsAny(value, "()#=: ,") {
				for _, word := range bareTokens.FindAllString(value, -1) {
					if id := ids[word]; id != "" {
						refs[id] = true
					}
				}
			}
		}
	}
	for _, cc := range list {
		if cc.Missing || cc.IsTerrain() {
			continue
		}
		refs := graph.edges[cc.Id()]
		if refs == nil {
			refs = map[string]bool{}
			graph.edges[cc.Id()] = refs
		}
		for _, path := range cc.Dependencies {
			if dep := ids[path]; dep != "" {
				refs[dep] = true
			}
		}
		if cc.Virtual && cc.Config.LinkedId != "" {
			if graph.edges[cc.Config.LinkedId] == nil {
				graph.edges[cc.Config.LinkedId] = map[string]bool{}
			}
			graph.edges[cc.Config.LinkedId][cc.Id()] = true
		}
		if cc.Config.Mesh != nil {
			for _, sub := range cc.Config.Mesh.Submeshes {
				if !sub.Missing && sub.Material != "" {
					if id := ids[sub.Material]; id != "" {
						refs[id] = true
					} else {
						refs[sub.Material] = true
					}
				}
			}
		}
		switch cc.Config.Type {
		case "Motion":
			// Resolve only reachable compositions. Titles, scripts and local
			// object identities are not reliable Content references.
			motionAssets[cc.Id()] = true
			continue
		// Self-contained SVG IDs and text never name other project assets.
		case "SVG", "Sound", "Music", "Texture", "Font", "Spv", "Mesh", "Animation", "RVT":
			continue
		}
		data, err := p.fileSystem.ReadFile(cc.ContentPath())
		if err != nil {
			return nil, err
		}
		if stock != nil && cc.Config.Type != "Material" && cc.Config.Type != "Shader" {
			scanFontUse(string(data), refs)
		}
		if cc.Config.Type == "Kui" {
			refs[stockKey("OpenSans-Regular.bin")] = true
			// Resolve authored component and stylesheet IDs, including inactive
			// branches. Only reachable documents can fail a game build.
			textures, validationErr := kui.StaticAssets(string(data), func(id, ext string) (string, error) {
				dep, err := p.cacheDatabase.Read(id)
				if err != nil || dep.Missing || filepath.Ext(dep.Path) != ext {
					return "", fmt.Errorf("missing %s dependency %s", ext, id)
				}
				refs[id] = true
				raw, err := p.fileSystem.ReadFile(dep.ContentPath())
				return string(raw), err
			})
			for _, id := range textures {
				dep, e := p.cacheDatabase.Read(id)
				if e != nil || dep.Missing || !dep.IsTexture() {
					validationErr = fmt.Errorf("missing UI texture %q", id)
					break
				}
				refs[id] = true
			}
			uiErrors[cc.Id()] = validationErr
		}
		if cc.Config.Type == "Material" {
			data, err = p.materialForArchive(materials, cc, data)
			if err != nil {
				materialErrors[cc.Id()] = err
				continue
			}
			if keys, ok := materials.references[cc.Id()]; ok {
				// Studio's runtime slots are authoritative. Do not mistake
				// asset names inside shader binaries or UI labels for dependencies.
				for _, key := range keys {
					if id := ids[key]; id != "" {
						refs[id] = true
					}
				}
				continue
			}
			motionDependencies(data, refs)
		}
		scan(data, refs)
	}
	for id := range cameraAssets {
		if err := materialErrors[id]; err != nil {
			return nil, fmt.Errorf("camera effect %s: %w", id, err)
		}
		if !materials.camera[id] {
			return nil, fmt.Errorf("lighting references a missing or invalid Camera Effect %s", id)
		}
	}
	err = fs.WalkDir(p.fileSystem.FS(), pfs.ProjectCodeFolder, func(path string, d fs.DirEntry, err error) error {
		if path == pfs.ProjectCodeFolder && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := p.fileSystem.ReadFile(path)
		if err != nil {
			return err
		}
		scanSource(path, data, ids, graph.roots, scan)
		return nil
	})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	motionErrors := map[string]error{}
	var visit func(string)
	visit = func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		if motionAssets[id] {
			// Keep the exact bytes that passed validation, including links.
			sources := MotionSources{Files: &p.fileSystem, Index: &p.cacheDatabase}
			links := motionLinks{sources: &sources, seen: map[string]bool{}, archive: motions}
			composition, err := motiondoc.Load(&links, id, nil)
			if err != nil {
				motionErrors[id] = err
				return
			}
			composition.Canvas.Close()
			if stock != nil {
				// Motion text can name a bundled face without a project ID.
				visit(stockKey("OpenSans-Regular.bin"))
				for _, part := range contentTokens.FindAll(motions[id], -1) {
					if key := ids[strings.Trim(string(part), "\"'\x60")]; strings.HasPrefix(key, stockKey("")) {
						visit(key)
					}
				}
			}
			for _, key := range sources.Inputs {
				visit(key)
			}
		}
		for dep := range graph.edges[id] {
			visit(dep)
		}
	}
	for id := range graph.roots {
		visit(id)
	}
	if stock != nil {
		selectFontStyles(seen, visit)
		for name := range stock {
			stock[name] = seen[stockKey(name)]
		}
	}
	var out []db.CachedContent
	for _, cc := range list {
		if !seen[cc.Id()] || cc.IsTerrain() {
			continue
		}
		if err := materialErrors[cc.Id()]; err != nil {
			return nil, fmt.Errorf("package material %s: %w", cc.Path, err)
		}
		if err := uiErrors[cc.Id()]; err != nil {
			return nil, fmt.Errorf("package UI %s: %w", cc.Path, err)
		}
		if err := motionErrors[cc.Id()]; err != nil {
			return nil, fmt.Errorf("package Motion %s: %w", cc.Path, err)
		}
		if cc.Missing {
			return nil, fmt.Errorf("required content missing or invalid: %s (%s)", cc.Path, cc.Id())
		}
		if cc.Config.Type == "RVT" {
			data, err := p.fileSystem.ReadFile(cc.ContentPath())
			if err != nil {
				return nil, err
			}
			if _, err := vt.DecodeAsset(data); err != nil {
				return nil, fmt.Errorf("package RVT %s: %w", cc.Path, err)
			}
		}
		out = append(out, cc)
	}
	return out, nil
}
