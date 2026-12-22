package svg

import (
	"bytes"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
)

func TestDocumentSnapshot(t *testing.T) {
	const source = "\ufeff" + `<?xml version="1.0" encoding="UTF-8"?>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"
 width="2.5e1mm" height="100%" viewBox="-.5, +2  8.5,6e1">
  <title>Rock &amp; roll</title>
  <style><![CDATA[.item { fill: url("#paint"); }]]></style>
  <defs>
    <linearGradient id="paint"><stop offset="0" stop-color="red"/></linearGradient>
    <filter id="blur"><feGaussianBlur stdDeviation="2"/></filter>
    <g id="item"><path class="item" d="M0,0 Q20,20 40,0"/></g>
  </defs>
  <use xlink:href="#item" style="filter:URL(#blur);stroke:url( '#paint' )"/>
  <use href="#item" transform="translate(1 2)"/>
</svg>`
	data := []byte(source)
	doc, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	data[0] = 0
	doc.Source()[1] = 0
	if string(doc.Source()) != source {
		t.Fatal("source was mutated")
	}
	want := Metadata{
		Width: 25, WidthUnit: "mm", HasWidth: true,
		Height: 100, HeightUnit: "%", HasHeight: true,
		ViewBox: matrix.Vec4{-.5, 2, 8.5, 60}, HasViewBox: true,
	}
	if got := doc.Metadata(); got != want {
		t.Fatalf("metadata = %+v, want %+v", got, want)
	}
}

func TestInspectValidatesEntireDocument(t *testing.T) {
	const start = `<svg width="24" height="48">`
	if got, err := Inspect([]byte(start + `<g/></svg>`)); err != nil || got.Width != 24 || got.Height != 48 {
		t.Fatalf("Inspect() = %+v, %v", got, err)
	}
	if got, err := Inspect([]byte(start + `<use href="other.svg"/></svg>`)); err == nil || got != (Metadata{}) {
		t.Fatalf("expected no metadata for invalid source, got %+v, %v", got, err)
	}
}

func TestRootLengths(t *testing.T) {
	for input, want := range map[string]Metadata{
		`<svg/>`: {},
		`<svg width="auto"><svg width="12"/></svg>`: {},
		`<svg width="0" height="10px"/>`:            {HasWidth: true, HasHeight: true, Height: 10, HeightUnit: "px"},
		`<s:svg xmlns:s="http://www.w3.org/2000/svg" viewBox="0 0 24 24"/>`: {
			HasViewBox: true, ViewBox: matrix.Vec4{0, 0, 24, 24},
		},
	} {
		doc, err := Parse([]byte(input))
		if err != nil || doc.Metadata() != want {
			t.Errorf("Parse(%q) = %+v, %v, want %+v", input, doc, err, want)
		}
	}
}

func TestInvalidSource(t *testing.T) {
	for _, input := range []string{
		"", "<html/>", "<svg/><svg/>", "before<svg/>", "<svg/>after",
		`<svg xmlns="urn:other"/>`, "<svg><g></svg>", "<svg>", "<svg>&unknown;</svg>",
		`<svg width="10" width="20"/>`, `<svg height="-1"/>`, `<svg width="50unit"/>`,
		`<svg width="1e999"/>`, `<svg width="0x1p1"/>`, `<svg width="NaN"/>`,
		`<svg viewBox="0 0 10"/>`, `<svg viewBox="0 0 10 10 1"/>`, `<svg viewBox="0 0 -8 8"/>`,
		`<svg viewBox="0,,0,20,20"/>`, `<svg viewBox="0 0 10 10,"/>`, `<svg viewBox="0 0 10 Inf"/>`,
	} {
		if _, err := Parse([]byte(input)); err == nil || !strings.Contains(err.Error(), "SVG at ") {
			t.Errorf("expected location in error for %q, got %v", input, err)
		}
	}
}

func TestSelfContainedStaticOnly(t *testing.T) {
	for _, input := range []string{
		`<?xml-stylesheet href="theme.css"?><svg/>`,
		`<!DOCTYPE svg SYSTEM "file:///bad"><svg/>`,
		`<svg onload="alert(1)"/>`,
		`<svg><g oNcLick="run()"/></svg>`,
		`<svg><foreignObject/></svg>`,
		`<svg><script/></svg>`,
		`<svg><animateTransform/></svg>`,
		`<svg><set/></svg>`,
		`<svg xml:base="elsewhere.svg"><use href="#local"/></svg>`,
		`<svg><image href="sibling.png"/></svg>`,
		`<svg xmlns:xlink="http://www.w3.org/1999/xlink"><use xlink:href="elsewhere.svg#id"/></svg>`,
		`<svg><image href="data:image/png;base64,AAAA"/></svg>`,
		`<svg><a href="https://example.test"/></svg>`,
		`<svg><path fill="URL('http://example.test')"/></svg>`,
		`<svg><path fill="url(#a) url(elsewhere.svg)"/></svg>`,
		`<svg><g style="filter:u&#114;l(elsewhere.svg)"/></svg>`,
		`<svg><style>@import "theme.css";</style></svg>`,
		`<svg><style>g { fill: u<!-- comment -->rl("other.svg"); }</style></svg>`,
		`<svg><style>g { fill: u\72l("other.svg"); }</style></svg>`,
		`<svg><style>g { background: image-set("other.svg" 1x); }</style></svg>`,
		`<svg><style>g { animation: spin 1s infinite; }</style></svg>`,
	} {
		if _, err := Parse([]byte(input)); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
}

func TestDocumentLimits(t *testing.T) {
	if _, err := Parse(bytes.Repeat([]byte{' '}, MaxSourceBytes+1)); err == nil || !strings.Contains(err.Error(), "MiB") {
		t.Fatalf("oversized input: %v", err)
	}
	nested := "<svg>" + strings.Repeat("<g>", 256) + strings.Repeat("</g>", 256) + "</svg>"
	if _, err := Parse([]byte(nested)); err == nil || !strings.Contains(err.Error(), "limits") {
		t.Fatalf("excessive depth: %v", err)
	}
}
