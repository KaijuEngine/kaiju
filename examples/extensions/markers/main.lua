local function place(point, height)
    return kaiju.stage.current():create("cube", {
        name = "Marker",
        position = vec3(point[1], point[2] + height / 2, point[3]),
        scale = vec3(0.15, height, 0.15)
    }).id
end

local function cross(point)
    local x, y, z = point[1], point[2], point[3]
    return {
        {from=vec3(x-1,y,z), to=vec3(x+1,y,z), color={1,0.65,0.1}},
        {from=vec3(x,y,z-1), to=vec3(x,y,z+1), color={1,0.65,0.1}}
    }
end

return kaiju.editor.tool{
    name = "Place Marker",
    parameters = {height={type="float", min=0.1, max=20, default=2}},
    ui = {
        menu="Level Design", contextMenu=true, inspector=true,
        events={"selectionChanged"}, viewport=true,
        workspace="Markers",
        html=[[
            <div class="card">
                <div class="heading">Level markers</div>
                <p>Set the marker height in world units.</p>
                <input type="text" id="height" />
                <div class="actions">
                    <button onclick="save">Save height</button>
                    <button id="place" onclick="place">Place at origin</button>
                </div>
                <p>In Stage, open the command palette and choose Viewport / Place Marker.</p>
                <p>Click a surface to place a marker. Press Esc to finish.</p>
            </div>
        ]],
        css=[[
            .card { width: 520px; padding: 20px; border-radius: 6px; background-color: #302D2C; }
            .heading { font-size: 20px; height: 32px; }
            p { color: #DFDAD7; margin: 8px 0px; }
            .actions { display: flex; gap: 8px; margin: 16px 0px; }
        ]]
    },
    execute = function(p)
        if kaiju.supports("viewport") then
            local ids = kaiju.viewport.selection()
            if #ids > 0 then
                local stage = kaiju.stage.current()
                for _, id in ipairs(ids) do
                    place(stage:get(id).worldPosition, p.height)
                end
                return #ids
            end
        end
        place(vec3(), p.height)
        return 1
    end,
    onEvent = function(e)
        if e.kind == "panel" then
            if e.action == "save" then
                return {preferences=e.values, message="Height saved for viewport placement"}
            end
            place(vec3(), e.values.height)
            return {message="Placed a marker at the origin"}
        elseif e.kind == "draw" then
            return {overlay=cross(vec3())}
        elseif e.kind == "viewport" and e.position then
            place(e.position, e.preferences.height or 2)
            return {overlay=cross(e.position)}
        elseif e.kind == "selectionChanged" then
            return {message=string.format("%d selected", #e.ids)}
        end
    end
}
