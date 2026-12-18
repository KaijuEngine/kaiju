package project

import (
	"encoding/json"
	"testing"
)

func TestAtlasGUIDChange(t *testing.T) {
	p := guidProject(t)
	guidAsset(t, p, "Texture", "page", "pixels", "")
	guidAsset(t, p, "Sprite", "source", `{"ContentID":"source"}`, "")
	guidAsset(t, p, "Sprite", "sheet", `{"ContentID":"sheet","texture":"page"}`, "")
	atlas := guidAsset(t, p, "Atlas", "definition", `{"ContentID":"definition","kind":"atlas","version":1,
 "sprite":"sheet","texture":"page","inputs":[{"ContentID":"source","id":"source","baseline":{"id":"sheet","name":"page"}}]}`, "")
	for _, id := range []string{"source", "page", "sheet", "definition"} {
		if _, err := p.ChangeContentGuidChecked(id, id+"-moved", nil); err != nil {
			t.Fatal(id, err)
		}
	}
	var d struct {
		ContentID, Sprite, Texture string
		Inputs                     []struct {
			ContentID, ID string
			Baseline      struct{ ID, Name string }
		}
	}
	if err := json.Unmarshal([]byte(guidRead(t, p, atlas)), &d); err != nil {
		t.Fatal(err)
	}
	if d.ContentID != "definition-moved" || d.Texture != "page-moved" || d.Sprite != "sheet-moved" || len(d.Inputs) != 1 || d.Inputs[0].ContentID != "source-moved" || d.Inputs[0].ID != "source" || d.Inputs[0].Baseline.ID != "sheet" || d.Inputs[0].Baseline.Name != "page" {
		t.Fatal(d)
	}
}
