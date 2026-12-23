package meshgi

// All values are outgoing RGB radiance at an actual surface. The third
// field omits order five for reuse one segment earlier on a path.
type pathValue struct{ first, tail, four vec }

type pathKernel interface {
	Build(hits []Hit, screen Screen) Stats
	Relight(l Light, out []pathValue) Stats
}
