// Copyright (c) 2015-present Brent Farris. MIT License.
package project_file_system

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
)

// CheckStockCompatibility also covers switching back to an older SDK after
// a refresh. Legacy UI passes still work with either generation of renderer.
func (fs *FileSystem) CheckStockCompatibility() error {
	if err := fs.CheckLightingCompatibility(); err != nil {
		return err
	}
	return fs.checkUICompatibility(fs.Root.FS(), StockFolder+"/ui_opaque.renderpass", EngineConfig{}, "")
}

// CheckUIRefresh uses the incoming pass and, during creation, the resolved
// SDK rather than any engine.json stored in a template.
func (fs *FileSystem) CheckUIRefresh(cfg EngineConfig, root string) error {
	const path = "editor/editor_embedded_content/editor_content/renderer/passes/ui_opaque.renderpass"
	return fs.checkUICompatibility(EngineFS, path, cfg, root)
}

func (p *FileSystem) checkUICompatibility(source fs.FS, path string, cfg EngineConfig, root string) error {
	raw, err := fs.ReadFile(source, path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var pass struct{ Premultiplied bool }
	if err := json.Unmarshal(raw, &pass); err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if !pass.Premultiplied {
		return nil
	}
	if root == "" {
		cfg, root, err = p.stockRuntime()
		if err != nil {
			return err
		}
	}
	return p.checkUIRuntime(cfg, root)
}

// Inspect the selected SDK without running project code.
// Older renderers silently ignore Premultiplied and apply coverage twice.
func (fs *FileSystem) checkUIRuntime(cfg EngineConfig, root string) error {
	path := filepath.Join(root, "rendering", "render_pass.go")
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if errors.Is(err, os.ErrNotExist) && cfg.Mode == "embedded" && !fs.Exists(KaijuSrcFolder) {
		return nil // No renderer to identify in a content-only workspace.
	}
	if err != nil {
		return fmt.Errorf("inspect %s engine render passes: %w", cfg.Mode, err)
	}
	for node := range ast.Preorder(file) {
		decl, ok := node.(*ast.TypeSpec)
		if !ok || decl.Name.Name != "RenderPassData" {
			continue
		}
		st, ok := decl.Type.(*ast.StructType)
		if !ok {
			continue
		}
		for _, field := range st.Fields.List {
			typ, ok := field.Type.(*ast.Ident)
			if !ok || typ.Name != "bool" {
				continue
			}
			for _, name := range field.Names {
				if name.Name == "Premultiplied" {
					return nil
				}
			}
		}
	}
	if cfg.Mode == "managed" {
		return fmt.Errorf("managed SDK %s cannot composite the premultiplied ui_opaque.renderpass. Upgrade with \"-upgradeproject=%s\" or use the matching editor", cfg.Version, fs.Name())
	}
	return fmt.Errorf("%s engine at %s cannot composite the premultiplied ui_opaque.renderpass. Update its sources or select a compatible SDK before refreshing stock content", cfg.Mode, root)
}
