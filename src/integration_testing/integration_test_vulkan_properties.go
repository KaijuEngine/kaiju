//go:build editor

package integration_testing

import (
	"fmt"
	"image"
	"os"

	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
)

func init() { tests["vulkan-properties"] = testVulkanProperties }

func testVulkanProperties(host *engine.Host) {
	man := new(ui.Manager)
	man.Init(host)
	cache := content_database.New()
	mat := rendering.MaterialData{Shader: "pbr.shader", RenderPass: "opaque.renderpass", ShaderPipeline: "basic.shaderpipeline"}
	mat.Textures = []rendering.MaterialTextureData{
		{Label: "Diffuse", Texture: "2425163009-kaiju-texture", Filter: "Linear"},
		{Label: "Normal", Texture: "normal", Filter: "Linear"},
		{Label: "Metallic Roughness", Texture: "metallic", Filter: "Linear"},
		{Label: "Emissive", Texture: "Portable generator emissive texture with a long display name", Filter: "Linear"},
	}
	fields := common_workspace.ReflectUIStructure(&cache, &mat, "", map[string][]ui.SelectOption{
		"Shader":         {{Name: mat.Shader, Value: mat.Shader}},
		"RenderPass":     {{Name: mat.RenderPass, Value: mat.RenderPass}},
		"ShaderPipeline": {{Name: mat.ShaderPipeline, Value: mat.ShaderPipeline}},
	})
	fields.Name, fields.GroupName = "Material Editor", "portable_generator_4k"
	doc, err := markup.DocumentFromHTMLAsset(man, "editor/ui/workspace/vulkan_workspace_data_input.go.html", fields, nil)
	if err != nil {
		panic(err)
	}
	list := doc.GetElementsByClass("topFields")[0]
	footer, _ := doc.GetElementById("toolTip")
	pickers := doc.GetElementsByClass("edContentPickInput")
	save := doc.GetElementsByClass("inputButtonWide")[0]
	bounds := image.Rect(0, 0, host.Window.Width(), host.Window.Height())
	rect := func(e *document.Element) image.Rectangle { return elementBoundsRectangle(host, bounds, e.UI) }
	checkTexture := func(picker *document.Element) *image.RGBA {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		box := rect(picker)
		text := elementBoundsRectangle(host, bounds, picker.InnerLabel().Base())
		border := picker.UI.Layout().Border()
		if !box.In(rect(list)) || text.Min.Y < box.Min.Y+int(border.Top())-1 ||
			text.Max.Y > box.Max.Y-int(border.Bottom())+1 || !stageTrayHasInk(img, text.Intersect(box.Inset(int(border.Top())+1))) {
			_ = writeScreenshotImage(img, "integration_test_vulkan_properties.png")
			panic(fmt.Errorf("texture text %v clipped by field %v (border %v), list %v", text, box, border, rect(list)))
		}
		return img
	}
	var singleLineHeight int
	host.RunAfterFrames(12, func() {
		checkTexture(pickers[0])
		singleLineHeight = rect(pickers[0]).Dy()
		// Scroll the last texture and its static label into the middle of the list.
		_, top, _, _ := elementBoundsPixels(host, bounds, pickers[len(pickers)-1].UI)
		list.UIPanel.SetScrollY(top - float32(rect(list).Min.Y+rect(list).Dy()/2))
	})
	host.RunAfterFrames(20, func() {
		last := pickers[len(pickers)-1]
		img := checkTexture(last)
		if rect(last).Dy() <= singleLineHeight {
			panic("the texture field did not expand for its wrapped value")
		}
		for _, span := range doc.GetElementsByTagName("span") {
			if label := span.InnerLabel(); label != nil && label.Text() == "Emissive" {
				text := elementBoundsRectangle(host, bounds, label.Base())
				if !text.In(rect(span.Parent.Value()).Inset(-1)) || !text.In(rect(list)) || !stageTrayHasInk(img, text) {
					panic(fmt.Errorf("Emissive label is clipped at %v", text))
				}
			}
		}
		if err := writeScreenshotImage(img, "integration_test_vulkan_properties.png"); err != nil {
			panic(err)
		}
		list.UIPanel.SetScrollY(list.UIPanel.MaxScroll().Y())
	})
	host.RunAfterFrames(28, func() {
		if rect(save).Empty() || !rect(save).In(rect(list).Inset(-1)) || rect(list).Max.Y > rect(footer).Min.Y {
			panic(fmt.Errorf("Save %v is unreachable in list %v above tooltip %v", rect(save), rect(list), rect(footer)))
		}
		os.Exit(0)
	})
}
