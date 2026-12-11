package style

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

var shippedStylesheets = []string{"../default.css", "../testdata/nes.min.css", "../../../../../editor/editor_embedded_content/editor_content/editor/ui/workspace/stage_workspace_panels.css"}

func shippedSource(t testing.TB, asset string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.FromSlash(asset))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestShippedSourcesAndOrdinals(t *testing.T) {
	for _, asset := range shippedStylesheets {
		t.Run(filepath.Base(asset), func(t *testing.T) {
			source := shippedSource(t, asset)
			var sheet StyleSheet
			sheet.Add(source, OriginAuthor, asset)
			if len(sheet.Diagnostics) != 0 {
				t.Fatalf("diagnostics: %v", sheet.Diagnostics)
			}
			seen := map[uint64]bool{}
			check := func(r Rule) {
				if seen[r.Declaration] {
					return
				}
				seen[r.Declaration] = true
				if r.SourceAsset != asset || r.SourceOrder != r.Declaration || r.Span.Start < 0 || r.Span.End > len(source) {
					t.Fatal(r.Property, r.Declaration, r.Span)
				}
				raw := source[r.Span.Start:r.Span.End]
				ds, diag := syntax.ParseDeclarations(raw)
				if len(diag) != 0 || len(ds) != 1 || !strings.EqualFold(ds[0].Name, r.Property) || syntax.Text(ds[0].Value) != r.RawValue || ds[0].Important != r.Important {
					t.Fatalf("declaration %d: %s", r.Declaration, raw)
				}
			}
			for _, group := range sheet.Groups {
				for _, r := range group.Rules {
					check(r)
				}
			}
			for _, k := range sheet.Keyframes {
				for _, f := range k.Frames {
					for _, r := range f.Rules {
						check(r)
					}
				}
			}
			for _, skip := range sheet.Skipped {
				check(skip.Rule)
			}
			for i := 1; i <= len(seen); i++ {
				if !seen[uint64(i)] {
					t.Fatalf("missing source declaration %d", i)
				}
			}
			if len(seen) == 0 {
				t.Fatal("no declarations")
			}
		})
	}
}

func BenchmarkNESStylesheet(b *testing.B) {
	source := shippedSource(b, "../testdata/nes.min.css")
	b.Run("syntax", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(source)))
		for b.Loop() {
			syntax.ParseStylesheet(source)
		}
	})
	tree, _ := syntax.ParseStylesheet(source)
	b.Run("compile", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(source)))
		for b.Loop() {
			Compile(tree)
		}
	})
}

func FuzzCompileStylesheet(f *testing.F) {
	for _, seed := range []string{"*{--x:red;color:var(--x)}", "@media (min-width:1px){a:not(.x){ margin:calc(2px + 5%) }}", "b{color:'\x00'", ".x::before{content:'a;b'}"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		var sheet StyleSheet
		sheet.Add(s, OriginAuthor, "")
		for _, g := range sheet.Groups {
			for _, r := range g.Rules {
				r.Resolve(nil)
			}
		}
	})
}
