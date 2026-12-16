package authoring

import "testing"

func TestStageAudioReload(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{"Score.ogg":{"id":"score"},"Ruby.wav":{"id":"ruby"}}}`)
	write(t, root, "Content/Score.ogg", "music")
	write(t, root, "Content/Ruby.wav", "sound")
	d := open(t, root, "")
	score := call(t, d, "stage.create", args{"kind": "music", "fields": args{"MusicId": "Content/Score.ogg", "Loop": true}}).(args)
	cue := call(t, d, "stage.create", args{"kind": "sound", "fields": args{"SoundId": "Content/Ruby.wav", "DelaySeconds": .25, "Trigger": "ruby", "Radius": 8}}).(args)
	call(t, d, "stage.set", args{"id": cue["id"], "fields": args{"Volume": 0}})
	if _, err := d.Call("stage.set", args{"id": cue["id"], "fields": args{"SoundId": "Content/Score.ogg"}}); err == nil {
		t.Fatal("assigned music to a sound slot")
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	loaded := open(t, root, d.Name)
	fields := func(id any) args { return call(t, loaded, "stage.get", args{"id": id}).(args)["fields"].(args) }
	if m := fields(score["id"]); m["MusicId"] != "score" || m["Loop"] != true || m["Volume"] != 1.0 || m["Trigger"] != "" {
		t.Fatal(m)
	}
	if s := fields(cue["id"]); s["SoundId"] != "ruby" || s["DelaySeconds"] != .25 || s["Trigger"] != "ruby" || s["Radius"] != 8.0 || s["Volume"] != 0.0 {
		t.Fatal(s)
	}
}
