package paint

import "testing"

func TestNESDataSourceCacheSharesIdenticalBytes(t *testing.T) {
	const source = `data:image/svg+xml;utf8,<svg width="5" height="5"><path d="M2 1 h1 v1 h-1 z" fill="rgb(33,37,41)"/></svg>`
	a, err := DecodeCSSImage(source)
	if err != nil {
		t.Fatal(err)
	}
	b, err := DecodeCSSImage(source)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("identical inline source decoded twice")
	}
}
func TestNESSVGRejectsExternalResources(t *testing.T) {
	for _, source := range []string{
		`<!DOCTYPE svg SYSTEM "http://localhost/secret"><svg width="5" height="5"><path d="M0 0 h1 v1 h-1 z"/></svg>`,
		`<svg width="5" height="5"><script/></svg>`,
		`<svg width="5" height="5"><image href="file:///secret"/></svg>`,
		`<svg width="5" height="5"><path d="M0 0 Q1 1 2 2 z"/></svg>`,
	} {
		if _, err := DecodeCSSImage("data:image/svg+xml;utf8," + source); err == nil {
			t.Fatalf("unsafe/unsupported SVG accepted: %s", source)
		}
	}
}
