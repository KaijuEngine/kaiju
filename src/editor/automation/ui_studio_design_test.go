package automation

import "testing"

func TestUIStudioDesignSession(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, studioCreate+`local next=ui.patch{revision=d.revision,edits={
	{op="rule",key="title",state="hover",maxWidth=720,name="color",value="gold"},
	{op="rule",timeline="fade",selector="0%",name="opacity",value="0"},
	{op="rule",selector=".heading",name="gap",value="1px"}}}
	assert(ui.source():find(":hover"))
	assert(ui.source():find("@media"))
	assert(ui.source():find("@keyframes fade"))
	ui.patch{revision=next.revision,edits={{op="erase",selector=".heading",name="gap"}}}
	assert(not ui.source():find("gap"))
	ui.validate{data={label="Sample"}}`)
}
