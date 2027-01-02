-- Preview an existing Stage object without moving it or saving the clip.
local owner = kaiju.params().owner or "Display"
local a = kaiju.animation
local d = a.new{name="Rise", duration=1.5, fps=60}
d = a.patch{revision=d.revision, operations={
    {op="key", channel={property="position", axis="y"},
        key={time=0, value=0, interpolation="smooth"}},
    {op="key", track=0, key={time=1, value=2}},
    {op="marker", marker={time=1, name="Top"}}
}}
assert(a.evaluate{frame=30}.values[1].value == 1)
return a.preview{owner=owner, revision=d.revision, frame=30, isolated=true}
