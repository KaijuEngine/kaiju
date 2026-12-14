package authoring

import (
	"testing"

	"kaijuengine.com/vfx"
)

func TestEffectParameterStageRoundTrip(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	src, err := vfx.PresetSource("arcane-charge")
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "charge.vfx", string(src))
	in := args{"source": "charge.vfx"}
	plan, err := d.PlanImport(in)
	if err != nil {
		t.Fatal(err)
	}
	in["revision"] = plan["revision"]
	item, err := d.ImportAsset(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	values := args{"charge": .75, "drift": []any{1, 0, -2}, "tint": []any{1, .2, 0, 1}}
	obj := call(t, d, "stage.create", args{"kind": "effect", "fields": args{"Id": item["id"], "Parameters": values}}).(args)
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d = open(t, root, d.Name)
	obj = call(t, d, "stage.get", args{"id": obj["id"]}).(args)
	got := obj["fields"].(args)["Parameters"].(args)
	if got["charge"] != .75 || got["drift"].([]any)[2] != -2.0 || got["tint"].([]any)[1] != .2 {
		t.Fatal(got)
	}
	for _, replacement := range []args{{"charge": 1.5}, {}} {
		call(t, d, "stage.set", args{"id": obj["id"], "fields": args{"Parameters": replacement}})
		obj = call(t, d, "stage.get", args{"id": obj["id"]}).(args)
		got = obj["fields"].(args)["Parameters"].(args)
		if len(got) != len(replacement) || got["charge"] != replacement["charge"] {
			t.Fatalf("expected replacement %v, got %v", replacement, got)
		}
	}
	for _, invalid := range []args{{"charge": 3}, {"tint": 0}, {"typo": 1}} {
		e, _ := newEntity("effect")
		if err := d.editComponents(&e, args{"fields": args{"Id": item["id"], "Parameters": invalid}}); err == nil {
			t.Fatalf("accepted invalid parameters %v", invalid)
		}
	}
}
