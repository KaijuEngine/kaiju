package document

// DispatchQueuedMotionForTest runs the host's after-UI phase without a GPU.
func (d *Document) DispatchQueuedMotionForTest() { d.dispatchMotionEvents() }
