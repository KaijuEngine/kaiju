-- Run one project screen, or pass name to split a long suite across CI jobs.
local ui, p = kaiju.ui, kaiju.params()
assert(kaiju.supports("ui.scenarios"), "UI scenario support required")
assert(p.path, "supply the saved .kui path")
local draft = ui.open{path=p.path}
local result = ui.check{
    revision=draft.revision, suiteRevision=p.suiteRevision or draft.suiteRevision,
    name=p.name, requireBaseline=p.requireBaseline
}
local failed = {}
for i,report in ipairs(result.reports) do
    if not report.passed then
        for _,f in ipairs(report.failures) do
            local at = f.path and (" " .. f.path) or ""
            table.insert(failed, report.name .. at .. " [" .. f.kind .. "] " .. f.message)
        end
    end
end
assert(result.passed and result.unverified == 0, table.concat(failed, "\n"))
return result
