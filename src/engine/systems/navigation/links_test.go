package navigation

import "testing"

func TestOneWayLinkLandingTileFirst(t *testing.T) {
	l := Link{Position{20, 0, 2}, Position{4, 0, 2}, .5, false}
	src := Source{Faces: append(floorRect(0, 0, 5, 5, 0), floorRect(19, 0, 25, 5, 0)...), Links: []Link{l}}
	m, w := testWorld(t, src)
	graph, err := CookRegionGraph(m, 16)
	if err != nil {
		t.Fatal(err)
	}
	a, b := Position{23, 0, 2}, Position{2, 0, 2}
	if path, ok := graph.Corridor(walker.Name, a, b); !ok || len(path) != 1 || path[0].Approach != l.Start {
		t.Fatalf("bad sector transition: %v", path)
	}
	if _, ok := graph.Corridor(walker.Name, b, a); ok {
		t.Fatal("reverse crossing allowed")
	}
	id, _ := w.Request(a, b, walker.Name)
	if got := settle(t, w, id); got.Status != Ready || len(got.Links) != 1 {
		t.Fatalf("link not followed: %+v", got)
	}
}

func TestLinkTraversal(t *testing.T) {
	for _, bidir := range []bool{false, true} {
		for _, end := range []float32{10, 20} {
			l := Link{Position{4, 0, 2}, Position{end, 0, 2}, .5, bidir}
			src := Source{Faces: append(floorRect(0, 0, 5, 5, 0), floorRect(end-1, 0, end+4, 5, 0)...), Links: []Link{l}}
			_, w := testWorld(t, src)
			if err := w.ValidateLinks(src.Links); err != nil {
				t.Fatal(err)
			}
			a, b := Position{1, 0, 2}, Position{end + 2, 0, 2}
			check := func() {
				id, _ := w.Request(a, b, walker.Name)
				got := settle(t, w, id)
				if got.Status != Ready || len(got.Links) != 1 {
					t.Errorf("link not followed: %+v", got)
				}
				back, _ := w.Request(b, a, walker.Name)
				if r := settle(t, w, back); (r.Status == Ready) != bidir {
					t.Errorf("bidirectional %t reverse %+v", bidir, r)
				}
			}
			check()
			if err := w.SetSilhouette("box", Box{Center: Position{3, .5, 4}, Half: Position{.3, 1, .3}}, true); err != nil {
				t.Fatal(err)
			}
			if err := w.ApplyChanges(); err != nil {
				t.Fatal(err)
			}
			check()
		}
	}
}
