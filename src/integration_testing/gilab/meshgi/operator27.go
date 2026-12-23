package meshgi

// Operator27 evaluates diffuse transport on a fixed scene. Implementations
// compile their dependencies during the first update. A revision change
// invalidates the fixed layer. The independent reference never feeds it.
type Operator27 interface {
	Update(Camera, Light, Screen) Stats
	Lookup(Hit) (vec, bool)
}

// NewOperator27 selects a research solver. Baselines retain their native
// schedules. No candidate is selected implicitly by the renderer.
func NewOperator27(mode string, scene *Scene, cfg Config) Operator27 {
	d := DefaultConfig()
	if cfg.Pages <= 0 {
		cfg.Pages = d.Pages
	}
	if cfg.Spacing <= 0 {
		cfg.Spacing = d.Spacing
	}
	if cfg.Width <= 0 {
		cfg.Width = d.Width
	}
	if cfg.Height <= 0 {
		cfg.Height = d.Height
	}
	if cfg.Rays <= 0 {
		cfg.Rays = d.Rays
	}
	switch mode {
	case "solo", "solohq", "swap", "swaphq", "knot", "knothq", "bridge", "bridgehq":
		return newPathSolver(scene, mode)
	case "exchange", "exchangehq":
		return newExchange(scene, cfg, mode == "exchangehq")
	case "factor", "factorhq":
		return newFactored(scene, cfg, mode == "factorhq")
	case "directional", "directionalhq":
		return newDirectional(scene, cfg, mode == "directionalhq")
	case "strata":
		return newStratified(scene, cfg)
	case "world", "worldhq":
		return newWorldSplit(scene, cfg, mode == "worldhq")
	case "mesh", "meshhq":
		return newConnected(scene, cfg, mode == "meshhq")
	case "indexed", "energy", "differential", "selective":
		cfg.Indexed, cfg.Energy, cfg.Differential, cfg.Selective = mode == "indexed", mode == "energy", mode == "differential", mode == "selective"
		return &control27{NewSolver(scene, cfg)}
	case "geometry", "geometryhq", "flux", "fluxhq", "wide", "surface", "lifted":
		return &fixedTransport{scene: scene, cfg: cfg, mode: mode, wide: mode == "wide" || mode == "surface"}
	case "residual":
		return &residual27{sparse27: newSparse27(scene, cfg).(*sparse27)}
	case "cascade":
		return newCascade27(scene, cfg)
	case "sparse":
		return newSparse27(scene, cfg)
	case "sparsefull":
		return newSparseFull27(scene, cfg)
	case "compressed":
		return newCompressed27(scene, cfg)
	case "hybrid", "full", "preview", "fine":
		return hybridVariant27(scene, cfg, mode)
	default:
		panic("unknown GI transport operator: " + mode)
	}
}

// Keep ablations explicit so measurements cannot inherit a renderer default.
func hybridVariant27(w *Scene, c Config, mode string) Operator27 {
	op := newHybrid27(w, c).(*hybrid27)
	op.full = mode == "full"
	op.preview = mode == "preview"
	op.fine = mode == "fine"
	if op.fine {
		op.pitch = c.Spacing * .50
	}
	return op
}

type control27 struct{ *Solver }

func (c *control27) Update(v Camera, l Light, screen Screen) Stats {
	c.Screen = screen
	return c.Solver.Update(v, l)
}
