package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"
)

// CheckEngineCompatibility runs before generating build files. Both debug and
// archive packaging serialize the editor's full lighting profile, including
// defaults absent from the source file. An older game's strict decoder can
// therefore reject even a project with no saved lighting settings.
func (p *Project) CheckEngineCompatibility() error {
	fs := &p.fileSystem
	if err := fs.CheckLightingCompatibility(); err != nil {
		return err
	}
	if !fs.Exists(pfs.EngineConfigFile) {
		return nil // Legacy projects can provide their own Go workspace.
	}
	cfg, err := fs.EngineConfig()
	if err != nil {
		return err
	}
	root, err := fs.EngineRoot()
	if err != nil {
		return err
	}
	// An older runtime can still launch successfully while silently ignoring
	// the display asset. Check the selected SDK, not the editor's own sources.
	if ppu := p.Settings.PixelsPerUnit; ppu != 0 && ppu != textures.DefaultPixelsPerUnit {
		if _, err := fs.ReadEngineFile("engine/pixels.go"); err != nil {
			return fmt.Errorf("%s SDK at %s lacks project pixels per unit. Upgrade the SDK or select a compatible engine", cfg.Mode, root)
		}
	}
	if _, err := fs.ReadEngineFile("engine/cameras/pixel_layout.go"); err != nil {
		for _, cc := range p.cacheDatabase.TypeFilter([]string{"Stage", "Template"}) {
			if cc.Missing {
				continue
			}
			raw, err := fs.ReadFile(cc.ContentPath())
			if err != nil {
				return err
			}
			if usesPixelCamera(raw, cc.Config.Type == "Template") {
				return fmt.Errorf("%s SDK at %s lacks pixel-perfect cameras used in %s. Upgrade the SDK or select a compatible engine", cfg.Mode, root, cc.Path)
			}
		}
	}
	if p.Settings.Display != (display.Settings{}) {
		if _, err := fs.ReadEngineFile("engine/display/display.go"); err != nil {
			if cfg.Mode == "managed" {
				return fmt.Errorf("managed SDK %s lacks project display settings. Upgrade with \"-upgradeproject=%s\" or select this editor's managed SDK", cfg.Version, fs.Name())
			}
			return fmt.Errorf("%s engine at %s lacks project display settings. Select File > Project engine > Use managed SDK or update the engine sources", cfg.Mode, root)
		}
	}
	schema, err := readLightingSchema(filepath.Join(root, "rendering", "lighting"))
	if err != nil {
		return fmt.Errorf("inspect %s engine lighting: %w", cfg.Mode, err)
	}
	if schema == nil {
		return nil
	}
	lights, err := lighting.ReadProject(fs)
	if err != nil {
		return fmt.Errorf("read %s: %w", lighting.ProjectPath, err)
	}
	if field := schema.unsupported(reflect.ValueOf(lights), ""); field != "" {
		if cfg.Mode == "managed" {
			return fmt.Errorf("managed SDK %s cannot read %s field %q. Use a matching editor or explicitly upgrade with \"-upgradeproject=%s\"", cfg.Version, lighting.AssetKey, field, fs.Name())
		}
		return fmt.Errorf("%s engine at %s cannot read %s field %q. Update that runtime or select a compatible SDK", cfg.Mode, root, lighting.AssetKey, field)
	}
	return nil
}

// Older SDKs have no compatibility manifest. Inspect their JSON tags without
// compiling or executing code from the target workspace. A different SDK hash
// by itself is not evidence of an incompatible format.
type lightingSchema map[string]map[string]bool

func readLightingSchema(dir string) (lightingSchema, error) {
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil // Runtime predates lighting profiles.
	}
	if err != nil {
		return nil, err
	}
	schema := lightingSchema{}
	strict := false
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, f.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for node := range ast.Preorder(file) {
			switch n := node.(type) {
			case *ast.SelectorExpr:
				strict = strict || n.Sel.Name == "DisallowUnknownFields"
			case *ast.TypeSpec:
				st, ok := n.Type.(*ast.StructType)
				if !ok {
					continue
				}
				names := map[string]bool{}
				for _, field := range st.Fields.List {
					var tag string
					if field.Tag != nil {
						tag, _ = strconv.Unquote(field.Tag.Value)
					}
					for _, id := range field.Names {
						if id.IsExported() {
							key, _ := lightingKey(id.Name, reflect.StructTag(tag))
							// encoding/json accepts case-insensitive matches too.
							names[strings.ToLower(key)] = true
						}
					}
				}
				schema[n.Name.Name] = names
			}
		}
	}
	if !strict {
		return nil, nil
	}
	return schema, nil
}

func lightingKey(name string, tag reflect.StructTag) (string, bool) {
	key, options, _ := strings.Cut(tag.Get("json"), ",")
	if key == "" {
		key = name
	}
	return key, options == "omitempty" || options == "omitzero"
}

// Follow only the structured fields that will be emitted. This avoids copying
// large probe buffers and excludes optional features the project doesn't use.
func (s lightingSchema) unsupported(v reflect.Value, path string) string {
	switch v.Kind() {
	case reflect.Pointer:
		return s.unsupported(v.Elem(), path)
	case reflect.Map:
		for _, key := range v.MapKeys() {
			if bad := s.unsupported(v.MapIndex(key), path+"["+key.String()+"]"); bad != "" {
				return bad
			}
		}
	case reflect.Array, reflect.Slice:
		if v.Type().Elem().Kind() == reflect.Struct {
			for i := range v.Len() {
				if bad := s.unsupported(v.Index(i), path+"["+strconv.Itoa(i)+"]"); bad != "" {
					return bad
				}
			}
		}
	case reflect.Struct:
		fields := s[v.Type().Name()]
		if fields == nil {
			return "" // External or renamed types have no reliable match.
		}
		for i := range v.NumField() {
			f := v.Type().Field(i)
			name, omit := lightingKey(f.Name, f.Tag)
			child := v.Field(i)
			if !f.IsExported() || name == "-" {
				continue
			}
			if omit && (child.IsZero() || child.Kind() == reflect.Map && child.Len() == 0) {
				continue
			}
			key := strings.TrimPrefix(path+"."+name, ".")
			if !fields[strings.ToLower(name)] {
				return key
			}
			if bad := s.unsupported(child, key); bad != "" {
				return bad
			}
		}
	}
	return ""
}

// Only inspect Stage sources when the selected SDK predates pixel cameras.
// Older projects with disabled camera options can keep their existing pin.
func usesPixelCamera(raw []byte, template bool) bool {
	if !bytes.Contains(raw, []byte("PixelPerfect")) {
		return false
	}

	type node struct {
		Data, DataBinding        []stages.EntityDataBinding
		Kids, Children, Entities []node
	}
	var root node
	if json.Unmarshal(raw, &root) != nil {
		return false
	}
	var visit func(*node) bool
	visit = func(n *node) bool {
		bindings, children := n.Data, n.Kids
		if template {
			bindings, children = n.DataBinding, n.Children
		}
		for _, b := range bindings {
			if b.RegistraionKey == "engine_entity_data_camera.CameraEntityData" && b.Fields["PixelPerfect"] == true {
				return true
			}
		}
		for i := range children {
			if visit(&children[i]) {
				return true
			}
		}
		return false
	}
	if template {
		return visit(&root)
	}
	for i := range root.Entities {
		if visit(&root.Entities[i]) {
			return true
		}
	}
	return false
}
