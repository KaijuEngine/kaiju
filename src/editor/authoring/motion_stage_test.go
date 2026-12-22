package authoring

import "testing"

func TestMotionStageRoundTrip(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{"Banner.kmotion":{"id":"banner"}}}`)
	write(t, root, "Content/Banner.kmotion", `{"version":1,"duration":2,"width":640,"height":360,"shapes":[]}`)
	d := open(t, root, "")
	obj := call(t, d, "stage.create", args{"kind": "motion", "fields": args{"Id": "banner", "StartTime": .25}}).(args)
	id := args{"id": obj["id"]}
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
		report, err := d.ValidateProject(t.Context())
		if err != nil || !report.Valid {
			t.Fatal(report, err)
		}
	}
	call(t, d, "stage.set", args{"id": obj["id"], "fields": args{"Mode": "invalid"}})
	report, err := d.ValidateProject(t.Context())
	if err != nil || len(report.Issues) != 1 || report.Issues[0].Code != "motion.binding" {
		t.Fatal(report, err)
	}
}
