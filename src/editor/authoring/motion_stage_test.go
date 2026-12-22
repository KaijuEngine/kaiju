package authoring

import (
	"fmt"
	"testing"
)

func TestMotionStageRoundTrip(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{"Banner.kmotion":{"id":"banner"}}}`)
	write(t, root, "Content/Banner.kmotion", `{"version":1,"duration":2,"width":640,"height":360,"parameters":{"size":1,"label":{"type":"text","default":"Default"}},"shapes":[]}`)
	d := open(t, root, "")
	obj := call(t, d, "stage.create", args{"kind": "motion", "fields": args{"Id": "banner", "StartTime": .25, "Parameters": args{"label": "Example"}}}).(args)
	id := args{"id": obj["id"]}
	surface := call(t, d, "stage.create", args{"kind": "cube", "components": args{"motion": args{
		"Id": "banner", "Output": "texture", "Width": 640, "Height": 360, "Slot": 1, "Parameters": args{"size": 2},
	}}}).(args)
	if _, err := d.Call("stage.set", args{"id": obj["id"], "fields": args{"Parameters": args{"size": "bad"}}}); err == nil {
		t.Fatal("accepted a text override for a number")
	}
	for _, speed := range []float64{2, 1} {
		call(t, d, "stage.set", args{"id": obj["id"], "fields": args{"Speed": speed}})
		if err := d.Save(); err != nil {
			t.Fatal(err)
		}
		d = open(t, root, d.Name)
		got := call(t, d, "stage.get", id).(args)["fields"].(args)
		if got["Id"] != "banner" || got["Speed"] != speed || got["Mode"] != "inherit" || got["Autoplay"] != true || got["StartTime"] != .25 {
			t.Fatal(got)
		}
		if values, ok := got["Parameters"].(args); !ok || len(values) != 1 || values["label"] != "Example" || got["Output"] != "screen" {
			t.Fatal("sparse overrides were not preserved", got)
		}
		display := call(t, d, "stage.get", args{"id": surface["id"]}).(args)["components"].(args)["motion"].(args)
		if display["Output"] != "texture" || fmt.Sprint(display["Width"], display["Height"], display["Slot"]) != "640 360 1" || display["Parameters"].(args)["size"] != float64(2) {
			t.Fatal("surface binding did not round-trip", display)
		}
		report, err := d.ValidateProject(t.Context())
		if err != nil || !report.Valid {
			t.Fatal(report, err)
		}
	}
	call(t, d, "stage.set", args{"id": obj["id"], "fields": args{"Output": "texture", "Parameters": args{}}})
	if report, err := d.ValidateProject(t.Context()); err != nil || len(report.Issues) != 1 || report.Issues[0].Field != "Slot" {
		t.Fatal("expected missing surface issue", report, err)
	}
	if params := call(t, d, "stage.get", id).(args)["fields"].(args)["Parameters"].(args); len(params) != 0 {
		t.Fatal(params)
	}
	call(t, d, "stage.set", args{"id": obj["id"], "fields": args{"Mode": "invalid"}})
	report, err := d.ValidateProject(t.Context())
	if err != nil || len(report.Issues) != 1 || report.Issues[0].Code != "motion.binding" {
		t.Fatal(report, err)
	}
}
