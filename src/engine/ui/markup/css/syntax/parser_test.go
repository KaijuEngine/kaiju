package syntax

import (
	"strings"
	"testing"
)

func TestTokenKindsAndSpans(t *testing.T) {
	tests := []struct {
		src    string
		kind   Kind
		text   string
		number float64
	}{
		{"\r\n\f", Whitespace, "", 0}, {"/**/", Comment, "", 0},
		{"<!--", CDO, "", 0}, {"-->", CDC, "", 0},
		{".25e+2%", Percentage, "", 25}, {"-1e-2Q", Dimension, "Q", -.01}, {"3", Number, "", 3},
		{"#\\31 foo", Hash, "1foo", 0}, {"@\\6d edia", AtKeyword, "media", 0},
		{"mélange", Ident, "mélange", 0}, {"a\x00b", Ident, "a\ufffdb", 0},
		{"'a\\\r\nb\\26 c'", String, "ab&c", 0}, {"\\110000", Ident, "\ufffd", 0},
		{"url(a\\ b\\)c)", URL, "a b)c", 0}, {"url(foo bar)", BadURL, "", 0},
	}
	for _, tc := range tests {
		l := NewTokenizer(tc.src)
		tok := l.Next()
		if tok.Kind != tc.kind || tok.Text != tc.text || tok.Number != tc.number || tok.Raw != tc.src || tok.Span != (Span{0, len(tc.src)}) || l.Next().Kind != EOF {
			t.Errorf("%q: %+v", tc.src, tok)
		}
	}
	if l := NewTokenizer("#123 #-foo"); l.Next().ID {
		t.Fatal("unrestricted hash became an ID")
	}
}

func TestRulesDeclarationsRecovery(t *testing.T) {
	const source = "<!-- @import 'a'; @m x(y,[z]) { .a{ --v: {x;y} red; broken; COLOR: f('a;b', (1 + 2)) !/**/IMPORTANT;empty:; } } --> .ok{}"
	tree, diag := ParseStylesheet(source)
	if len(diag) != 0 || len(tree.Rules) != 3 {
		t.Fatalf("tree = %+v, diagnostics = %v", tree, diag)
	}
	at := tree.Rules[1]
	if at.Name != "m" || Text(at.Prelude) != "x(y,[z])" || tree.Rules[0].Block != nil {
		t.Fatal(at)
	}
	nested, _ := ParseBlock(at.Block.Children)
	items, diag := ParseBlock(nested[0].Rule.Block.Children)
	if len(items) != 4 || len(diag) != 1 {
		t.Fatalf("block = %+v, diagnostics = %v", items, diag)
	}
	d := items[2].Declaration
	if d.Name != "COLOR" || !d.Important || source[d.ValueSpan.Start:d.ValueSpan.End] != "f('a;b', (1 + 2))" || Text(d.Value) != d.Value[0].Raw {
		t.Fatalf("%+v", d)
	}
	if Text(items[0].Declaration.Value) != "{x;y} red" || len(items[3].Declaration.Value) != 0 {
		t.Fatal(items)
	}
	ds, diag := ParseDeclarations("bad;ok:{x;y};a:hover{a:b}z:1; open:f([x")
	if len(ds) != 3 || len(diag) < 2 || ds[0].Name != "ok" || ds[1].Name != "z" || ds[2].Name != "open" {
		t.Fatalf("declarations=%v diagnostics=%v", ds, diag)
	}
}

func TestInlineEditRetainsSource(t *testing.T) {
	source := "/*theme*/ --X: red; color : pink; color: cyan; --x:blue; image:url('a;b');"
	want := "/*theme*/ --X: red; COLOR: green; --x:blue; image:url('a;b');"
	if got := SetDeclaration(source, "COLOR", "green"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := SetDeclaration(want, "--x", "1px"); !strings.Contains(got, "--X: red;") || !strings.Contains(got, "--x: 1px;") {
		t.Fatal(got)
	}
}

func FuzzSourceSpans(f *testing.F) {
	for _, s := range []string{"", "a{color:red}", "@m{} \xff", "a{f:'\\\r\n';b:bad(})", "/*", "url('a(b)')", "\\0", "--nested:{[({})]};", "é\\1234 x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, source string) {
		tokens, diag := Tokenize(source)
		end := 0
		for _, tok := range tokens {
			if tok.Span.Start != end || tok.Span.End <= end || tok.Span.End > len(source) || tok.Raw != source[end:tok.Span.End] {
				t.Fatalf("invalid token %+v", tok)
			}
			end = tok.Span.End
		}
		if end != len(source) {
			t.Fatalf("stopped at %d", end)
		}
		parts, more := ParseComponentValues(source)
		if got := Text(parts); got != source {
			t.Fatalf("round trip %q", got)
		}
		for _, d := range append(diag, more...) {
			if d.Span.Start < 0 || d.Span.Start > d.Span.End || d.Span.End > len(source) {
				t.Fatal(d)
			}
		}
		s, _ := ParseStylesheet(source)
		for _, r := range s.Rules {
			if r.Block != nil {
				ParseBlock(r.Block.Children)
			}
		}
		ds, _ := ParseDeclarations(source)
		for _, d := range ds {
			if source[d.ValueSpan.Start:d.ValueSpan.End] != Text(d.Value) {
				t.Fatal(d)
			}
		}
	})
}

func TestUnicodeRangeDescriptorAndBOM(t *testing.T) {
	const css = "\ufeff@font-face{unicode-range:U+4??,u+00aa-ff,U+10FFFF;--x:U+4??}"
	tree, diag := ParseStylesheet(css)
	if len(diag) != 0 || len(tree.Rules) != 1 || tree.Rules[0].Span.Start != 3 {
		t.Fatal(tree, diag)
	}
	items, diag := ParseBlock(tree.Rules[0].Block.Children)
	if len(diag) != 0 || len(items) != 2 {
		t.Fatal(items, diag)
	}
	d := items[0].Declaration
	want := []CodepointRange{{0x400, 0x4ff}, {0xaa, 0xff}, {0x10ffff, 0x10ffff}}
	for i, r := range want {
		tok := d.Value[2*i]
		if tok.Kind != UnicodeRange || tok.Range == nil || *tok.Range != r || css[tok.Span.Start:tok.Span.End] != tok.Raw {
			t.Fatal(tok, r)
		}
	}
	if items[1].Declaration.Value[0].Kind == UnicodeRange {
		t.Fatal("descriptor mode leaked into a custom property")
	}
}
