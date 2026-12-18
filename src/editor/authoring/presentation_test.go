package authoring

import (
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine_entity_data/content_id"
)

func TestPresentationTrackTargetsUseExpandedStageDocument(t *testing.T) {
	d := open(t, fixture(t), "")
	s := studioFixture(t, d, `<kui version="1">
        <prop name="text" type="string"/>
        <prop name="visible" type="bool" default="false"/>
        <body key="root">
            <div key="hidden" if="visible" id="info">Details</div>
            <div key="line" id="actor"><span key="message">{text}</span></div>
            <div key="face" id="eyes"><div key="first"></div><div key="second"></div></div>
        </body></kui>`)
	id, err := s.Save(d, s.Revision())
	if err != nil {
		t.Fatal(err)
	}
	b, err := initialBinding(componentTypes["ui"])
	if err != nil {
		t.Fatal(err)
	}
	b.Fields["Document"] = content_id.Kui(id)
	b.Fields["Data"] = `{"text":"Bonjour"}`
	compiled, err := d.Presentation(b)
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"ui.actor.opacity", "ui.actor.reveal", "ui.eyes.opacity", "ui.eyes.portrait"}
	if got := PresentationProperties(compiled); !slices.Equal(got, expected) || !strings.Contains(compiled.HTML, "Bonjour") {
		t.Fatalf("track list %v, expanded %s", got, compiled.HTML)
	}
	for _, prop := range expected {
		if err := d.checkUITrack(b, prop); err != nil {
			t.Fatal(err)
		}
	}
	for _, prop := range []string{"ui.line.opacity", "ui.info.reveal", "ui.actor.portrait", "ui.eyes.reveal", "ui.none.opacity"} {
		if d.checkUITrack(b, prop) == nil {
			t.Fatalf("accepted unavailable %s", prop)
		}
	}
	for _, bad := range []string{"not-json", "null", `{"text":1}`, `{}`} {
		b.Fields["Data"] = bad
		if _, err := d.Presentation(b); err == nil {
			t.Fatalf("accepted invalid properties %q", bad)
		}
	}
}
