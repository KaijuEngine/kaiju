package document

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/windowing"
)

func TestFragmentKeyboardNavigation(t *testing.T) {
	host := engine.NewHost("fragment navigation", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	host.UILateUpdater = engine.NewUpdater()
	man := &ui.Manager{Host: host}
	man.Group.Attach(host)
	doc := DocumentFromHTMLStringWithMode(man, `<a id="link" href="#chapter%202">Read</a>
		<button>Before</button><section id="chapter 2"><button id="next">After</button></section>
		<a href="#focusable" id="jump">Jump</a><button tabindex="-1" id="focusable">Target</button>`, "", nil, nil, true)
	link, _ := doc.GetElementById("link")
	next, _ := doc.GetElementById("next")
	jump, _ := doc.GetElementById("jump")
	target, _ := doc.GetElementById("focusable")
	press := func(key string, want *ui.UI) {
		t.Helper()
		if err := doc.HandleKey(key); err != nil {
			t.Fatal(err)
		}
		if doc.FocusedUI() != want {
			t.Fatalf("%s did not move focus to the expected element", key)
		}
	}
	press("Tab", link.UI)
	press("Space", link.UI)
	press("Enter", nil)
	press("Tab", next.UI)
	press("Tab", jump.UI)
	press("Enter", target.UI)
	press("Tab", link.UI)
}

func TestDocumentNavigationDelegatesSameWindowLinks(t *testing.T) {
	host := engine.NewHost("HTML navigation", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	man := &ui.Manager{Host: host}
	doc := DocumentFromHTMLStringWithMode(man, `<a href="catalog.html">Catalog</a>
		<a href="other.html" target="_blank">Other window</a><a href="file.html" download>Save</a>`, "", nil, nil, true)
	var targets []string
	doc.OnNavigate = func(href string) { targets = append(targets, href) }
	for _, link := range doc.GetElementsByTagName("a") {
		doc.followLink(link)
	}
	if len(targets) != 1 || targets[0] != "catalog.html" {
		t.Fatalf("unexpected document navigation: %v", targets)
	}
}
