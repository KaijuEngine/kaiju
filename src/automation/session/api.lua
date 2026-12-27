local call, meta = __call, setmetatable
local function id(v)
    if type(v) == "table" then return v.id end
    return v
end
local function params(t)
    local p = {}
    for k,v in pairs(t or {}) do
        if k == "parent" or k == "material" or k == "mesh" then v = id(v) end
        p[k] = v
    end
    return p
end
local axis = {x=1, y=2, z=3}
local vec = {
    __index=function(t,k) return rawget(t,axis[k] or k) end,
    __newindex=function(t,k,v) rawset(t,axis[k] or k,v) end
}
function vec3(x,y,z) return meta({x or 0,y or 0,z or 0},vec) end
local methods = {}
local function vectors(t)
    for _,k in ipairs({"position","rotation","scale","worldPosition","worldRotation","worldScale"}) do
        local v=t[k]
        if type(v)=="table" then t[k]=meta(v,vec) end
    end
    return t
end
local function wrap(t,described)
    if not t then return nil end
    vectors(t)
    local function set(self,opts)
        local p=params(opts)
        p.id=t.id
        local updated=vectors(call("stage.set",p))
        described=false
        for k in pairs(t) do if updated[k]==nil then t[k]=nil end end
        for k,v in pairs(updated) do t[k]=v end
        return self
    end
    return meta({},{
        __data=t,
        __index=function(_,k)
            if k=="set" then return set end
            -- Query and edit results skip material I/O. Resolve defaults and
            -- visibility on first use, including after a material change.
            if not described and (k=="shaderProperties" or k=="shader") and t.material and t.material~="" then
                local details=call("stage.get",{id=t.id})
                t.shader,t.shaderProperties=details.shader,details.shaderProperties
                described=true
            end
            return methods[k] or t[k]
        end,
        __newindex=function(_,k,v)
            if k=="id" then error("entity IDs are immutable") end
            local p=params({[k]=v})
            if k=="parent" and not v then p.parent="" end
            set(_,p)
        end
    })
end
function methods:describe() return call("stage.get",{id=self.id}) end
function methods:duplicate() return wrap(call("stage.duplicate",{id=self.id})) end
function methods:delete() return call("stage.delete",{id=self.id}) end
local stage={}
function stage:create(kind,opts)
    local p=params(opts)
    p.kind=kind
    return wrap(call("stage.create",p))
end
function stage:get(key)
    return wrap(call("stage.get",type(key)=="table" and key or {id=key}),true)
end
function stage:query(t)
    local result=call("stage.list",t or {})
    for i,e in ipairs(result) do result[i]=wrap(e) end
    return result
end
function stage:find(q) return self:query({query=q}) end
function stage:find_in_radius(center,radius) return self:query({center=center,radius=radius}) end
function stage:summary() return call("stage.summary") end
function stage:save(name) return call("stage.save",{name=name}) end
local function op(name) return function(a) return call(name,a or {}) end end
local function action(name)
    return function(key,p) return call("actions."..name,{id=key,params=p}) end
end
actions={
    list=function(q) return call("actions.list",{query=q}) end,
    status=action("status"),
    definitions=op("actions.definitions"), run=action("run"),can_run=action("can_run")
}
local function help(q) return call("help",{query=q}) end
local function key(k,n) return call("game.input",{actions={{type="key_press",key=k,hold_frames=n}}}) end
kaiju={
    supports=function(k) return call("supports",{name=k}) end,
    session=op("session"),
    params=op("params"),
    help={search=help,describe=help},
    describe=function(name) return call("operations.describe",{name=name}) end,
    stage={current=function() return stage end,components=op("stage.components")},
    assets={get=function(k) return call("assets.get",{id=k,name=k}) end,
            list=function(q) return call("assets.list",type(q)=="table" and q or {query=q}) end},
    history={transaction=function(label,fn)
        call("history.label",{label=label})
        local result=table.pack(pcall(fn))
        if not result[1] then
            call("history.abort")
            error(result[2])
        end
        return table.unpack(result,2,result.n)
    end,undo=op("history.undo"),redo=op("history.redo"),
    preview=function(name) return call("history.preview",{name=name}) end,
    accept=function(name,ids,version) return call("history.accept",{name=name,ids=ids,version=version}) end,
    discard=function(name,version) return call("history.discard",{name=name,version=version}) end,
    list=op("history.list")},
    viewport={camera=op("viewport.camera"),mode=function(mode) return call("viewport.mode",{mode=mode}) end,
        preset=function(name) return call("viewport.preset",{name=name}) end,
        pick=function(x,y) return call("viewport.pick",{x=x,y=y}) end,
        pick_all=function(x,y) return call("viewport.pick_all",{x=x,y=y}) end,
        selection=op("selection"),frame_all=op("viewport.frame_all")},
    game={state=op("game.state"),input=op("game.input"),press=key,hold=key,
          find=function(k)
              local e=call("game.entity",{id=k})
              for _,field in ipairs({"position","rotation","scale","velocity"}) do
                  if e[field] then e[field]=meta(e[field],vec) end
              end
              return e
          end,
          list=op("game.list"),pause=op("game.pause"),resume=op("game.resume"),
          record=function(fn)
              call("game.record")
              fn()
              return call("game.stop_recording")
          end,
          replay=function(tape)
              for _,event in ipairs(tape) do
                  assert(event.name=="game.input" or event.name=="game.step" or event.name=="game.checkpoint" or event.name=="game.check_resolutions"
                      or event.name=="game.move_to" or event.name=="game.cancel_move" or event.name=="game.follow_route"
                      or event.name=="game.set_silhouette" or event.name=="game.nav_stream","invalid recording")
                  call(event.name,event.args)
              end
              return #tape
          end,
          resize=op("game.resize"),quit=op("game.quit"),
          step=function(n) return call("game.step",{frames=n or 1}) end},
    render={capture=op("render.capture")},
    test={assert=assert,capture=op("render.capture")},
    editor={
        actions=actions,
        tool=function(t)
            assert(type(t.execute)=="function", "tool requires execute(params)")
            local request=call("tools.define",{name=t.name,parameters=t.parameters or {},
                ui=t.ui,hasHandler=type(t.onEvent)=="function"})
            if request then
                if request.event then return t.onEvent(request.event) end
                return t.execute(request.params)
            end
            return t.name
        end,
        run_tool=function(name,args) return call("tools.run",{name=name,args=args or {}}) end
    }
}
