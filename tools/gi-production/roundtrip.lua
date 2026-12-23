-- Run only on a disposable, freshly authored Gallery. Use a new editor
-- process for each check so every assertion reads saved content from disk.
local p=kaiju.params()
local stage=kaiju.stage.current()
local m=kaiju.material
local path="Content/Finishes/Plaster.material"
local stroke,roughness,offset,key,filter=1.25,.86,-.95,"Space","Inherit"
if p.changed then
    stroke,roughness,offset,key,filter=.35,.38,-1.3,"M","Nearest"
end
if p.edit=="material" then
    local d=m.open{path=path}
    local patch=m.patch{revision=d.revision,edits={{op="set",id="roughness",value=roughness}}}
    assert(m.validate{}.valid)
    m.save{revision=patch.revision}
elseif p.edit=="texture" then
    kaiju.assets.set_texture_filter{id=kaiju.assets.get("Stone.png").id,mode=filter}
elseif p.edit=="input" then
    local map=kaiju.input.current()
    assert(map.actions[1].name=="manual")
    map.actions[1].bindings[1].key=key
    assert(kaiju.input.validate{actions=map.actions}.valid)
    kaiju.input.save{actions=map.actions,revision=map.revision}
elseif p.edit=="stage" then
    stage:get("Track lamp").components={["gallery-lamp"]={stroke=stroke}}
    stage:get("Plinth").position={offset,.45,-.4}
    stage:save()
else
    local plinth=stage:get("Plinth"):describe()
    local lamp=stage:get("Track lamp"):describe()
    local d=m.open{path=path}
    assert(plinth.material==d.id)
    assert(math.abs(plinth.position[1]-offset)<.0001)
    assert(math.abs(lamp.components["gallery-lamp"].stroke-stroke)<.0001)
    assert(lamp.components["gallery-lamp"].period==360)
    local found=false
    for _,prop in ipairs(d.source.document.parameters) do
        if prop.id=="roughness" then
            found=math.abs(prop.default[1]-roughness)<.0001
        end
    end
    assert(found)
    assert(kaiju.input.current().actions[1].bindings[1].key==key)
    assert(kaiju.assets.get("Stone.png").filterMode==filter)
    local valid=kaiju.project.validate()
    assert(valid.valid)
    return {stroke=stroke,roughness=roughness,offset=offset,key=key,filter=filter,validation=valid}
end
