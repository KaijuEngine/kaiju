local sp=kaiju.sprite
local path="Content/Puppet.sprite"
local background="Content/Harbor.sprite"
if kaiju.params().op=="layers" then
    return sp.save{path=background,texture="Content/Harbor.png",
        regions={{id="sky",name="Sky",source={0,0,1920,1080},size={1920,1080},pivot={960,540},trim={0,0}}},
        layers={{id="sea",name="Sea",region="sky",offset={960,540},pivot={960,540},visible=true,opacity=1,tint={1,1,1,1}}},
        variations={{id="sunset",name="Sunset",layers={"sea"}}}}
end
if kaiju.params().op=="camera" then
    local r=kaiju.render
    r.configure{post={enabled=true,passes={{id="palette",effect="grade",params={saturation=1.12,contrast=1.08}}}}}
    return r.save{}
end
if kaiju.params().op=="rig" then
    local function grid(id,layer,w,h,n,m)
        local mesh={id=id,layer=layer,vertices={},triangles={}}
        for y=0,m do
            for x=0,n do
                table.insert(mesh.vertices,{x*w/n,y*h/m})
                if x<n and y<m then
                    local i=y*(n+1)+x
                    local j=i+n+1
                    for _,k in ipairs({i,i+1,j,j,i+1,j+1}) do
                        table.insert(mesh.triangles,k)
                    end
                end
            end
        end
        return mesh
    end
    local face=grid("face","body",320,320,16,16)
    local arm=grid("sleeve","arm",128,64,8,4)
    arm.weights={}
    for i,v in ipairs(arm.vertices) do
        local x=v[1]
        if x==64 then
            arm.weights[i]={{bone="upper",weight=.5},{bone="lower",weight=.5}}
        else
            arm.weights[i]={{bone=x<64 and "upper" or "lower",weight=1}}
        end
    end
    local function bone(id,angle)
        return {bone=id,keys={{time=0},{time=1,rotation=angle}}}
    end
    local smile={}
    for i,dy in ipairs({-8,-6,9,-6,-8}) do
        table.insert(smile,{mesh="face",vertex=107+i,keys={{time=0},{time=1,offset={0,dy}}}})
    end
    local rig={
        meshes={face,arm},
        bones={{id="upper",name="Shoulder",pivot={210,200},["end"]={251,200}},
            {id="lower",name="Elbow",parent="upper",pivot={251,200},["end"]={289,200},limits={-95,15}}},
        attachments={{id="hand",name="Hand",bone="lower",position={289,200}}},
        clips={{id="wave",name="Wave",duration=1,bones={bone("upper",-32),bone("lower",-59)},vertices=smile}},
        poses={{id="tilt",name="Tilt",bones={{bone="upper",rotation=-4}}}},
        parameters={{id="lift",pose="tilt"}}
    }
    return sp.save{path=path,texture="Content/Puppet.png",pixelsPerUnit=40,rig=rig,
        regions={{id="shell",name="Shell",source={0,0,320,320},size={320,320},trim={0,0},pivot={160,160}},
            {id="glove",name="Glove",source={320,0,128,64},size={128,64},trim={0,0},pivot={23,32}}},
        layers={{id="body",name="Body",region="shell",offset={160,160},pivot={160,160},visible=true,opacity=1,tint={1,1,1,1}},
            {id="arm",name="Arm",region="glove",offset={210,200},pivot={23,32},visible=true,opacity=1,tint={1,1,1,1},order=1}},
        variations={{id="full",name="Full",layers={"body","arm"}}}}
end
local asset=sp.open{id=path}
local q=sp.rig{id=asset.id,options={clip="wave",time=.5}}
assert(q.meshes.face[111][2]==124.5 and q.attachments.hand[2]<170)
local s=kaiju.stage.current()
s:create("camera",{name="Frame",position=vec3(0,0,12),fields={Type=1,IsMainCamera=true,Width=16,Height=9}})
s:create("sprite",{name="Harbor",position=vec3(0,0,-3),fields={Sprite=sp.open{id=background}.id,Variation="sunset",Size={16,9},SortingLayer=-1}})
local hero=s:create("sprite",{name="Hero",position=vec3(-1.25,0,0),fields={
    Sprite=asset.id,Variation="full",Size={8,8},RigClip="wave",RigSpeed=0,RigParameters={lift=.25}}})
local director=s:create("entity",{name="Director"})
kaiju.animation.save_sequence{id=director.id,document={root="greet",autoplay=false,clips={{
    id="greet",name="Greeting",speed=1,duration=1,mode="once",
    tracks={{target=hero.id,property="sprite.rigTime",keys={{time=0,value=0},{time=1,value=1}}}}
}}}}
s:save("Puppet")
