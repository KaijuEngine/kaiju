package menu_bar

import (
	"html/template"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/localization"
)

type extensionMenuTestHandler struct {
	MenuBarHandler
	tools []session.ToolInfo
}

func (h *extensionMenuTestHandler) LuaExtensionTools() []session.ToolInfo { return h.tools }
func (h *extensionMenuTestHandler) Actions() *editor_action.Service       { return nil }

func TestExtensionMenuGroupsAndReload(t *testing.T) {
	handler := &extensionMenuTestHandler{tools: []session.ToolInfo{
		{ID: "org.a", Label: "A", UI: session.ExtensionUI{Menu: "Geometry"}},
		{ID: "org.b", Label: "B", UI: session.ExtensionUI{Menu: "Geometry"}},
		{ID: "org.c", Label: "C", UI: session.ExtensionUI{Inspector: true}},
		{ID: "org.d", Label: "D", UI: session.ExtensionUI{Menu: "Mesh & material"}},
	}}
	bar := MenuBar{handler: handler}
	source, err := os.ReadFile("../../editor_embedded_content/editor_content/editor/ui/global/menu_bar.go.html")
	if err != nil {
		t.Fatal(err)
	}
	tpl := template.Must(template.New("menu").Funcs((*localization.Messages)(nil).TemplateFuncs()).Parse(string(source)))
	render := func() string {
		var html strings.Builder
		if err := tpl.Execute(&html, menuBarTemplateData{ToolGroups: bar.toolGroups()}); err != nil {
			t.Fatal(err)
		}
		return html.String()
	}
	html := render()
	if strings.Count(html, ">Geometry<") != 1 || strings.Count(html, "data-extension=") != 3 ||
		strings.Contains(html, "org.c") || !strings.Contains(html, "Mesh &amp; material") {
		t.Fatalf("incorrect menu groups: %s", html)
	}
	handler.tools = nil
	if strings.Contains(render(), "data-target=\"toolsPopup\"") {
		t.Fatal("empty extension menu survived reload")
	}
}
