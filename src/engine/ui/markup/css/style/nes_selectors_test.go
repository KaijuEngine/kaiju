package style

import "testing"

func TestNESOriginAndSourceOrder(t *testing.T) {
	s := StyleSheet{}
	s.Add(`button{color:blue}`, OriginUserAgent, "")
	s.Add(`button{color:red;color:green}`, OriginAuthor, "")
	if len(s.Groups) != 2 {
		t.Fatalf("groups=%d", len(s.Groups))
	}
	a, b, c := s.Groups[0].Rules[0], s.Groups[1].Rules[0], s.Groups[1].Rules[1]
	if a.Origin != OriginUserAgent || b.Origin != OriginAuthor || !(a.SourceOrder < b.SourceOrder && b.SourceOrder < c.SourceOrder) {
		t.Fatalf("origin/order lost: %#v %#v %#v", a, b, c)
	}
	if clone := a.Clone(); clone.Origin != a.Origin || clone.SourceOrder != a.SourceOrder {
		t.Fatal("clone lost cascade metadata")
	}
}

func TestNESPseudoTargets(t *testing.T) {
	s := StyleSheet{}
	s.Add(`button:hover::after{content:""}*{box-sizing:border-box}::before{content:""}.x::unknown,.safe{color:red}`, OriginAuthor, "")
	if got := s.Groups[0].Selectors[0].Target; got != "after" {
		t.Fatalf("after targets %q, not a generated box", got)
	}
	if got := s.Groups[1].Selectors[0]; got.Target != "" || len(got.Parts) != 1 || got.Parts[0].Name != "*" {
		t.Fatalf("universal lost: %#v", got)
	}
	if got := s.Groups[2].Selectors[0].Target; got != "before" {
		t.Fatalf("before targets %q", got)
	}
	if !s.Groups[3].Selectors[0].Invalid || !s.Groups[4].Selectors[0].Invalid {
		t.Fatal("unsupported pseudo-element must invalidate unforgiving list")
	}
}

func TestNESCommaSelectorIsolation(t *testing.T) {
	s := StyleSheet{}
	s.Add(`#id1, #id2, #id3 { display:none }`, OriginAuthor, "")
	if len(s.Groups) != 3 {
		t.Fatalf("got %d groups: %#v", len(s.Groups), s.Groups)
	}
	for i, g := range s.Groups {
		if len(g.Selectors) != 1 || len(g.Rules) != 1 {
			t.Fatalf("group %d has %d selectors, %d rules: %#v", i, len(g.Selectors), len(g.Rules), g)
		}
		if got := g.Selectors[0].Parts[0].Name; got != []string{"id1", "id2", "id3"}[i] {
			t.Fatalf("group %d selector %q", i, got)
		}
	}
}
