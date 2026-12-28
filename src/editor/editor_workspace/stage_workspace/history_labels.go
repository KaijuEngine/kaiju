package stage_workspace

func (*detailSetNameHistory) HistoryLabel() string           { return "Rename" }
func (*detailsDataChangeHistory) HistoryLabel() string       { return "Edit Property" }
func (*hierarchyEntityChangeLock) HistoryLabel() string      { return "Toggle Lock" }
func (*hierarchyEntityChangeVisibilty) HistoryLabel() string { return "Toggle Visibility" }
func (*EntityDataAttachHistory) HistoryLabel() string        { return "Add Component" }
func (*EntityDataDetachHistory) HistoryLabel() string        { return "Remove Component" }
func (*constraintDataAttachHistory) HistoryLabel() string    { return "Add Constraint" }
func (*detailsMaterialChangeHistory) HistoryLabel() string   { return "Assign Material" }
func (*detailsMeshChangeHistory) HistoryLabel() string       { return "Assign Mesh" }

func (h *detailTransformHistory) HistoryLabel() string {
	switch h.transformType {
	case transformHistoryTypePosition:
		return "Move Entity"
	case transformHistoryTypeRotation:
		return "Rotate Entity"
	case transformHistoryTypeScale:
		return "Scale Entity"
	}
	return "Transform"
}
