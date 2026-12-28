package content_database

import (
	"encoding/json"
	"fmt"
	"strings"

	terrain "kaijuengine.com/editor/mesh_terrain"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// Only Kaiju's JSON documents carry an embedded Content ID. A template's
// entity Id and the ID of the template itself are distinct.
func documentKey(kind string) string {
	switch kind {
	case "Stage":
		return "Id"
	case "Material", "Shader", "ShaderPipeline", "RenderPass", "Template", "TableOfContents":
		return "ContentID"
	}
	return ""
}

func embeddedID(root *pfs.FileSystem, path, kind string) string {
	key := documentKey(kind)
	if key == "" {
		return ""
	}
	data, err := root.ReadFile(path)
	if err != nil {
		return ""
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return ""
	}
	var id string
	if json.Unmarshal(fields[key], &id) != nil || !validName(id) || strings.Contains(id, "#") {
		return ""
	}
	return id
}

func documentBytes(kind, id string, data []byte) ([]byte, error) {
	if kind == (Terrain{}).TypeName() {
		return data, terrain.ValidateSource(data)
	}
	if kind == (Animation{}).TypeName() {
		return data, validateAnimation(data)
	}
	if kind == (Motion{}).TypeName() {
		return data, validateMotion(data)
	}
	if kind == (RVT{}).TypeName() {
		return data, validateRVT(data)
	}
	key := documentKey(kind)
	if key == "" {
		return data, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, fmt.Errorf("expected a %s object", kind)
	}
	fields[key], _ = json.Marshal(id)
	return json.MarshalIndent(fields, "", "  ")
}

func (cc *CachedContent) documentSource(data []byte) ([]byte, error) {
	if cc.Config.Type == (SVG{}).TypeName() {
		cc.svgMetadata, cc.conversionErr = inspectSVG(data, nil)
		return data, cc.conversionErr
	}
	return documentBytes(cc.Config.Type, cc.Id(), data)
}

func (c *Cache) WriteDocument(root *pfs.FileSystem, id string, data []byte) error {
	cc, err := c.Read(id)
	if err != nil {
		return err
	}
	if cc.Virtual || cc.Missing || cc.Product != "" {
		return fmt.Errorf("cannot overwrite %s", cc.Path)
	}
	if !root.FileExists(cc.Path) {
		return fmt.Errorf("source moved or deleted: %s", cc.Path)
	}
	raw, err := cc.documentSource(data)
	if err != nil {
		return err
	}
	if err := atomicWrite(root, cc.Path, raw); err != nil {
		return err
	}
	if cc.svgMetadata != nil {
		c.IndexCachedContent(cc)
	}
	return nil
}
