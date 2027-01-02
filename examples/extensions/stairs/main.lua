return kaiju.editor.tool{
    name = "Create Stairs",
    parameters = {
        steps = {type = "int", min = 1, max = 100, default = 8},
        rise = {type = "float", min = 0.01, max = 10, default = 0.2},
        depth = {type = "float", min = 0.01, max = 10, default = 0.4},
        width = {type = "float", min = 0.01, max = 100, default = 2},
        material = {type = "material"}
    },
    execute = function(p)
        local stage = kaiju.stage.current()
        for i = 1, p.steps do
            local height = i * p.rise
            stage:create("cube", {
                name = "Step " .. i,
                position = vec3(0, height / 2, -(i - 1) * p.depth),
                scale = vec3(p.width, height, p.depth),
                material = p.material ~= "" and p.material or nil
            })
        end
        return p.steps
    end
}
