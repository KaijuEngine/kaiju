// Copyright (c) 2015-present Brent Farris. MIT License.
package automation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/project/compression"
)

func TestCompressionSession(t *testing.T) {
	root, o := contentProject(t)
	const plan = `local c=kaiju.compression
 local p=c.plan{target="web",changes={{scope="project",target="web",set={priority="memory"}}}}
 assert(p.state=="complete" and p.revision)
 `
	const apply = `return c.apply{target="web",revision=p.revision,changes=p.changes}`
	for _, test := range []struct {
		save       bool
		edit, want string
	}{
		{false, "", "save permission"},
		{true, `p.changes[1].set.priority="performance" `, "plan changed"},
	} {
		h := Session("headless", o, Permissions{Save: test.save}).Handler()
		data, _ := json.Marshal(Args{"script": plan + test.edit + apply})
		if _, err := h(t.Context(), "execute", data); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("%s: %v", test.want, err)
		}
		if _, err := os.Stat(filepath.Join(root, compression.SettingsPath)); !os.IsNotExist(err) {
			t.Fatal("invalid request saved settings")
		}
	}
	s := Session("headless", o, Permissions{Save: true})
	defer s.Shutdown()
	h := s.Handler()
	run(t, h, plan+apply)
	p, err := compression.Load(o.Current.Files)
	if err != nil || p.Rules["project"]["web"]["priority"] != "memory" {
		t.Fatal(err, p)
	}
	run(t, h, `local c=kaiju.compression
 local j=c.analyze{target="web",async=true}
 assert(j.jobId)
 local s=c.status{jobId=j.jobId}
 assert(s.state=="running" or s.state=="complete")`)
}
