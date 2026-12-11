package nescase

import (
	"encoding/json"
	"os"
	"testing"
)

func TestNESGalleryCaseExists(t *testing.T) {
	b, e := os.ReadFile("../html/nes/manifest.json")
	if e != nil {
		t.Fatal("missing executable local gallery:", e)
	}
	var m Manifest
	if e = json.Unmarshal(b, &m); e != nil {
		t.Fatal(e)
	}
	if e = m.Validate(); e != nil {
		t.Fatal(e)
	}
	required := os.Getenv("NES_REQUIRED_CASE")
	if required == "" {
		required = "buttons-default"
	}
	found := false
	for _, c := range m.Cases {
		if c.ID == required {
			found = true
		}
		if _, e = os.Stat("../../" + c.HTML); e != nil {
			t.Fatal(e)
		}
	}
	if !found {
		t.Fatalf("required case %s missing", required)
	}
}
