// Package visibility tests points and samples visible boundaries against
// immutable snapshots of 2D segments or 3D triangles and axis-aligned boxes.
//
// BuildInto uses caller-owned tree storage. Query functions write to the
// supplied slices and never grow them. Scene queries are safe for concurrent
// readers with separate outputs. Build and Refit require exclusive access.
// Use Test2D and Test3D for decisions, and Query2D and Query3D for drawing.
// Sampled boundaries alone cannot determine visibility through small gaps.
package visibility
