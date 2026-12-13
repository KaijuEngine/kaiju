package session

import (
	"strings"
	"testing"
)

func TestExtensionPanel(t *testing.T) {
	const body = `<div class="row"><span>Count</span><input id="count" type="text"/><button onclick="make">Create</button></div>`
	const css = `.row { display: flex; gap: 8px; } button:hover { background-color: #FFAA33; }`
	panel, err := ParseExtensionPanel(body, css)
	if err != nil || len(panel.Actions) != 1 || panel.Actions[0] != "make" ||
		!strings.Contains(panel.HTML, `<input id="count"`) || strings.Count(panel.CSS, "#_panelFields ") != 2 {
		t.Fatalf("panel=%+v, err=%v", panel, err)
	}
	if err := ValidateExtensionPanel("", ""); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{
		"", `<script>print(1)</script>`, `<div>{{.}}</div>`, `<div>&#123;{.}}</div>`,
		`<div onclick="foo">Click</div>`, `<input id="foo" onload="foo">`,
		`<button onclick="foo()">Click</button>`, `<button onclick="x" onblur="y">Button</button>`,
		`<input id="foo"><input id="foo">`, `<input id="_panelStatus">`, `<input type="file">`,
		`<img src="x">`, `<link href="bad">`, `<svg></svg>`, `<div style="color:red">x</div>`,
		`<div>`, `</div><div>`, `<p><span></p></span>`, strings.Repeat("<div></div>", 129),
		strings.Repeat("<div>", 13) + strings.Repeat("</div>", 13), strings.Repeat("x", 16<<10) + "<div></div>",
	} {
		if err := ValidateExtensionPanel(source, css); err == nil {
			t.Errorf("accepted invalid markup %.60q", source)
		}
	}
	for _, styles := range []string{
		`button { color: url(image); }`, `button { position: absolute; }`, `@import "path";`,
		`.row, body { display: none }`, `button { color: red; } </style><script>`,
		`button { color: red`, `button { color: {{.}}; }`, `body { display: none; }`,
	} {
		if err := ValidateExtensionPanel(body, styles); err == nil {
			t.Errorf("accepted invalid styles %q", styles)
		}
	}
}

func TestExtensionPanelValues(t *testing.T) {
	info := ToolInfo{Parameters: map[string]Args{
		"count":  {"type": "int", "min": int64(1), "max": int64(3), "default": int64(2)},
		"radius": {"type": "float", "default": 1.0},
		"toggle": {"type": "bool", "default": true},
	}}
	inputs := Args{"count": "3", "toggle": false, "note": "text"}
	got, err := info.PanelValues(inputs)
	if err != nil || got["count"] != int64(3) || got["toggle"] != false || got["note"] != "text" || len(got) != 3 || inputs["count"] != "3" {
		t.Fatalf("inputs=%v result=%v err=%v", inputs, got, err)
	}
	for _, invalid := range []Args{{"count": "4"}, {"radius": "Inf"}, {"count": "2.1"}, {"toggle": "false"}} {
		if _, err := info.PanelValues(invalid); err == nil {
			t.Errorf("accepted invalid inputs %v", invalid)
		}
	}
}
