package editor_stage_manager

func (*objectSpawnHistory) HistoryLabel() string    { return "Create Entity" }
func (*objectDeleteHistory) HistoryLabel() string   { return "Delete Entity" }
func (*changeParentHistory) HistoryLabel() string   { return "Reparent Entity" }
func (*selectHistory) SecondaryHistoryChange()      {}
func (*selectHistory) HistoryLabel() string         { return "Selection" }
func (*attachMaterialHistory) HistoryLabel() string { return "Assign Material" }
func (*descriptionChange) HistoryLabel() string     { return "Edit Entity" }
