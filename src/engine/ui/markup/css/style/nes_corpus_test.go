package style

import (
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
)

func TestNESGridHas401Shadows(t *testing.T) {
	b, err := os.ReadFile("../testdata/nes.min.css")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(b)); got != "566f9d53f7d651de7069d37ff056bd701752713054afa580a9bd9e9e9864e2d3" {
		t.Fatalf("source changed: %s", got)
	}
	s := StyleSheet{}
	s.Add(string(b), OriginAuthor, "")
	found := false
	for _, g := range s.Groups {
		for _, sel := range g.Selectors {
			for _, part := range sel.Parts {
				if part.Kind != SelectorClass || part.Name != "shadow-grid" {
					continue
				}
				for _, r := range g.Rules {
					if r.Property == "box-shadow" && len(g.Conditions) == 0 {
						found = true
						if got := len(r.ValueList()); got != 401 {
							t.Fatalf("shadow count=%d want 401", got)
						}
					}
				}
			}
		}
	}
	if !found {
		t.Fatal("grid shadows disappeared")
	}
	if len(s.Groups) != 427 || s.sourceOrder != 951 {
		t.Fatalf("NES stylesheet has %d branches and %d declarations", len(s.Groups), s.sourceOrder)
	}
	if len(s.Keyframes) != 2 {
		t.Fatalf("named timelines=%d want 2", len(s.Keyframes))
	}
	t.Logf("parsed %d selector groups, %d timelines from test stylesheet", len(s.Groups), len(s.Keyframes))
}

// Source spelling and the decoded string are both available to consumers.
func TestNESQuotedDataURL(t *testing.T) {
	const value = `url('data:image/svg+xml;utf8,<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><path d="M2 1 h1 v1 h-1 z" fill="rgb(33,37,41)" /></svg>')`
	s := StyleSheet{}
	s.Add(`.x{border-image-source:`+value+`;content:""}`, OriginAuthor, "")
	r := s.Groups[0].Rules[0]
	if r.RawValue != value || len(r.ValueList()) != 1 {
		t.Fatalf("URL syntax changed: %#v", r)
	}
	empty := s.Groups[0].Rules[1]
	if empty.RawValue != `""` || len(empty.Values) != 1 || empty.Values[0].Str != "" {
		t.Fatalf("empty string lost: %#v", empty)
	}
}
