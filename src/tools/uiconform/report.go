package main

import (
	"bytes"
	"fmt"
	"html/template"
)

type result struct {
	Details  string `json:"details,omitempty"`
	ID       string `json:"id"`
	Status   string `json:"status"`
	Error    string `json:"error,omitempty"`
	Mismatch int    `json:"mismatchPixels"`
}

func renderReport(rows []result) string {
	const page = `<!doctype html><meta charset="utf-8"><title>Kaiju HTML/CSS conformance</title><style>body{background:#171a20;color:#eee;font:15px monospace}article{margin:24px 0}img{image-rendering:pixelated;width:100%}.panes{display:grid;grid-template-columns:repeat(3,1fr);gap:12px}.overlay{position:relative;overflow:auto;max-height:700px}.overlay img{width:auto;max-width:none}.overlay img+img{position:absolute;left:0;top:0;opacity:.5}</style><h1>HTML/CSS conformance gallery</h1><p>Compare the browser reference with the captured GPU frame. Magenta marks differing pixels. A matching candidate awaits review until its hash is approved.</p>{{range .}}<article><h2>{{.ID}} — {{.Status}}</h2><pre>{{.Details}}</pre><p>{{.Error}} Mismatched pixels: {{.Mismatch}}</p><div class="panes"><div>Browser reference<img loading="lazy" src="cases/{{.ID}}/reference.png"></div><div>Kaiju engine<img loading="lazy" src="cases/{{.ID}}/engine.png"></div><div>Difference<img loading="lazy" src="cases/{{.ID}}/diff.png"></div></div><p><a href="cases/{{.ID}}/reference.json">reference metrics</a> · <a href="cases/{{.ID}}/engine.json">engine metrics</a> · <a href="cases/{{.ID}}/metrics-diff.json">comparison</a></p><label>Engine opacity <input type="range" min="0" max="1" step=".01" value=".5" oninput="this.parentNode.nextElementSibling.lastElementChild.style.opacity=this.value"></label><div class="overlay"><img loading="lazy" src="cases/{{.ID}}/reference.png"><img loading="lazy" src="cases/{{.ID}}/engine.png"></div><label>Zoom <input type="range" min="1" max="4" step=".25" value="1" oninput="this.parentNode.previousElementSibling.style.zoom=this.value"></label></article>{{end}}`
	t := template.Must(template.New("report").Parse(page))
	var b bytes.Buffer
	if e := t.Execute(&b, rows); e != nil {
		return "report error"
	}
	return b.String()
}
func isBrowserReference(meta map[string]any) bool {
	return meta["kind"] == "browser-reference" && (meta["backend"] == "edge" || meta["backend"] == "chromium")
}

func validateApproval(meta map[string]any, got, want string) error {
	if !isBrowserReference(meta) {
		return fmt.Errorf("only actual browser references can be approved")
	}
	if len(got) != 64 || got != want || meta["pngSHA256"] != got {
		return fmt.Errorf("candidate hash mismatch")
	}
	return nil
}
