-- Five private Studio drafts. Pass screen="inventory", "hud", "settings",
-- "menu" or "log" to focus on one and keep its editable draft in ui.resume().
local ui = kaiju.ui
local selected = kaiju.params().screen
local results = {}

local function check(screen, d, scene, paths)
    local run = ui.check{revision=d.revision, scenario=scene, measure=paths}
    local report = run.reports[1]
    if not run.passed then
        local first = report.failures[1]
        error(screen .. " / " .. scene.name .. " / " .. first.kind .. " / " .. first.message)
    end
    results[#results+1] = {screen=screen, name=scene.name, focus=report.focus,
        actions=report.actions, profile=report.profile, warnings=report.warnings}
    return report
end

local function preview(d, scene)
    if selected then
        ui.preview{revision=d.revision, data=scene.data}
    end
end

if not selected or selected == "inventory" then
    local d = ui.create{path="Content/UI/Caravan.kui", source=[[
<kui version="1">
  <prop name="goods" type="list"/>
  <action name="inspectItem"/>
  <style>
    :root { --brass:#edc78b }
    body { margin:0; background-color:#191825; color:#fff2da }
    .pack { margin:24px; padding:20px; background-color:#302836; border:1px solid #745141; border-radius:12px }
    .caption { font-size:13px; color:var(--brass) }
    .heading { margin:6px 0 16px; font-size:28px }
    .stock { display:flex; gap:12px }
    .item { box-sizing:border-box; width:152px; height:116px; padding:12px; border-radius:8px;
      background-color:#4b3941; color:#fff2da; border:1px solid #976a4f; text-align:left }
    .item[data-variant="rare"] { background-color:#363b58; border-color:#94a7ed }
    .item:focus { border-color:#ffe2a1; background-color:#73543f }
    .quantity { display:block; font-size:24px; color:var(--brass); margin-bottom:12px }
    .label { display:block; font-size:16px }
  </style>
  <body key="root">
    <section key="pack" class="pack">
      <div key="caption" class="caption">CARAVAN   /   SUPPLIES</div>
      <div key="heading" class="heading">Field satchel</div>
      <div key="stock" class="stock">
        <button key="item" class="item" repeat="goods" by="id" variant="{item.rarity}" onclick="inspectItem">
          <span key="count" class="quantity">{item.count}</span>
          <span key="label" class="label">{item.name}</span>
        </button>
      </div>
    </section>
  </body>
</kui>]]}
    local amber = "root/pack/stock/item[amber]"
    local moss = "root/pack/stock/item[moss]"
    local scene = {
        name="Inspect rare material", view={width=576,height=300,dpr=1.5},
        data={goods={{id="moss",name="Ember moss",count=12,rarity="common"},
                     {id="amber",name="Ice amber",count=3,rarity="rare"},
                     {id="silk",name="Dawn silk",count=18,rarity="common"}}},
        steps={{op="click",x=280,y=168}},
        requirements={{kind="separate",path=moss,other=amber},
                      {kind="inside",path=amber,other="root/pack"},
                      {kind="action",path=amber,value="inspectItem"},
                      {kind="focus",path=amber}}
    }
    check("inventory", d, scene)
    preview(d, scene)
end

if not selected or selected == "hud" then
    local d = ui.create{path="Content/UI/Orbital.kui", source=[[
<kui version="1">
  <prop name="pressure" type="integer"/>
  <style>
    body { margin:0; background-color:#0b1a29; color:#c9f9ff }
    .module { position:absolute; left:24px; bottom:24px; width:280px; height:110px;
      background-color:#123046; border-left:4px solid #61eadb; animation:arrive 240ms linear both }
    .caption { margin:14px 16px 6px; font-size:13px; color:#6eeade }
    .value { margin:0 16px; font-size:27px }
    .track { margin:10px 16px; width:248px; height:5px; background-color:#2e5268 }
    .fill { width:75%; height:5px; background-color:#6eeade }
    @keyframes arrive { from {transform:translateX(-24px)} to {transform:translateX(0px)} }
  </style>
  <body key="root">
    <div key="module" class="module">
      <div key="caption" class="caption">AIRLOCK   /   07</div>
      <div key="value" class="value">{pressure} kPa</div>
      <div key="track" class="track"><div key="fill" class="fill"></div></div>
    </div>
  </body>
</kui>]]}
    local scene = {name="Entry midpoint", view={width=640,height=360,dpr=1,seconds=.12},
        data={pressure=75}, requirements={{kind="metric",path="root/module",property="x",min=11.9,max=12.1}}}
    check("hud", d, scene)
    scene.name = "Entry complete"
    scene.view.seconds = .24
    scene.safe = {left=8,bottom=8}
    scene.requirements = {{kind="safe",path="root/module",min=16},
                          {kind="inside",path="root/module/track/fill",other="root/module/track"}}
    check("hud", d, scene)
    preview(d, scene)
end

if not selected or selected == "settings" then
    local d = ui.create{path="Content/UI/Accessibility.kui", source=[[
<kui version="1">
  <prop name="caption" type="string"/>
  <action name="applySettings"/>
  <style>
    body { margin:0; background-color:#1e1a30; color:#f1ecff }
    .panel { margin:24px; padding:24px; background-color:#342d4e; border-radius:14px }
    .heading { font-size:26px; margin-bottom:20px }
    .row { display:flex; gap:16px; align-items:center; margin-bottom:24px }
    input { width:28px; height:28px; margin:0 }
    label { font-size:17px }
    button { width:200px; height:46px; border:0; background-color:#ceb8ff; color:#271d43; border-radius:8px }
    button:focus { background-color:#efdcff }
  </style>
  <body key="root">
    <div key="panel" class="panel">
      <div key="heading" class="heading">Accessibility</div>
      <div key="row" class="row">
        <input key="caption" type="checkbox" id="captions"/>
        <label key="label" for="captions">{caption}</label>
      </div>
      <button key="apply" onclick="applySettings">Apply settings</button>
    </div>
  </body>
</kui>]]}
    local box = "root/panel/row/caption"
    local scene = {name="Enable captions",view={width=480,height=296,dpr=1},
        data={caption="Show speaker captions"},
        steps={{op="Tab"},{op="Space"},{op="Tab"},{op="Enter"}},
        requirements={{kind="reachable",path=box},{kind="focus",path="root/panel/apply"},
                      {kind="action",path="root/panel/apply",value="applySettings"}}}
    local report = check("settings", d, scene, {box})
    assert(report.metrics[box].checked, "Space did not enable captions")
    preview(d, scene)
end

if not selected or selected == "menu" then
    local d = ui.create{path="Content/UI/Archipelago.kui", source=[[
<kui version="1">
  <prop name="continueText" type="string"/>
  <prop name="newText" type="string"/>
  <action name="continueVoyage"/>
  <style>
    body { margin:0; background-color:#082e31; color:#effaf0 }
    .menu { margin:32px; padding:20px; border-left:2px solid #75e2b4 }
    .season { color:#88cebc; font-size:13px }
    .title { margin:10px 0 28px; font-size:32px }
    button { display:block; box-sizing:border-box; width:300px; height:50px; border:0; margin:0 0 12px;
      font-size:16px; background-color:#17524f; color:#effaf0; border-radius:6px }
    button:focus { background-color:#b4f6cb; color:#0c382c }
    @media (max-width:440px) { button { width:228px } }
  </style>
  <body key="root">
    <nav key="menu" class="menu">
      <div key="season" class="season">TIDAL ARCHIVE   /   03</div>
      <div key="title" class="title">Archipelago</div>
      <button key="resume" onclick="continueVoyage">{continueText}</button>
      <button key="new">{newText}</button>
    </nav>
  </body>
</kui>]]}
    local resume = "root/menu/resume"
    for _,locale in ipairs({
        {name="English", width=441, button=300, resume="Continue voyage", fresh="New voyage"},
        {name="Deutsch", width=440, button=228, resume="Reise fortsetzen", fresh="Neue Reise beginnen"}
    }) do
        local scene = {name=locale.name,view={width=locale.width,height=380,dpr=1},
            data={continueText=locale.resume,newText=locale.fresh},
            steps={{op="Tab"},{op="Enter"}},
            requirements={{kind="metric",path=resume,property="width",min=locale.button,max=locale.button},
                          {kind="action",path=resume,value="continueVoyage"},
                          {kind="safe",path=resume,min=24},
                          {kind="accessible"}}}
        check("menu", d, scene)
        if locale.width == 440 then preview(d, scene) end
    end
end

if not selected or selected == "log" then
    local d = ui.create{path="Content/UI/Telemetry.kui", source=[[
<kui version="1">
  <prop name="events" type="string"/>
  <style>
    body { margin:0; background-color:#141e27; color:#f4fbfd }
    .stream { margin:24px; padding:16px; background-color:#203440; border-radius:10px }
    .caption { font-size:13px; color:#76ddd0; margin-bottom:10px }
    textarea { display:block; box-sizing:border-box; width:470px; height:240px;
      padding:8px; font-size:15px; color:#e2f2f6; background-color:#0b1823; border:0 }
  </style>
  <body key="root">
    <div key="stream" class="stream">
      <label key="heading" class="caption" for="events">RELAY   /   EVENT HISTORY</label>
      <textarea key="log" id="events">{events}</textarea>
    </div>
  </body>
</kui>]]}
    local lines = {}
    for i=1,4096 do
        lines[i] = string.format("%04d    Station %02d    Signal %d%%", i, i%24+1, 60+i%41)
    end
    local path = "root/stream/log"
    local scene = {name="Scroll 4096 events",view={width=560,height=360,dpr=1},
        data={events=table.concat(lines,"\n")},
        steps={{op="scroll",x=160,y=156,delta=-60}},
        requirements={{kind="metric",path=path,property="lineCount",min=4096,max=4096},
                      {kind="metric",path=path,property="scrollY",min=100},
                      {kind="metric",path=path,property="firstLine",min=1},
                      {kind="metric",path=path,property="realizedLines",min=1,max=64}}}
    local report = check("log", d, scene, {path})
    local log = report.metrics[path]
    results[#results].lines = {count=log.lineCount, first=log.firstLine, last=log.lastLine,
        realized=log.realizedLines, scrollY=log.scrollY}
    preview(d, scene)
end

assert(#results > 0, "Choose inventory, hud, settings, menu or log")
return results
