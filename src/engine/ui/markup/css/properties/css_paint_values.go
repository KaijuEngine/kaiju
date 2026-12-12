package properties

import (
	"fmt"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
)

func paintColor(v style.Value, current matrix.Color) (matrix.Color, error) {
	c, err := v.Color()
	return matrix.Color(c.Resolve(current)), err
}
func paintShadows(values style.Values, ctx style.LengthContext, current matrix.Color) ([]paint.Shadow, error) {
	shadows, err := values.Shadows()
	if err != nil {
		return nil, err
	}
	return resolveShadows(shadows, ctx, current, make([]paint.Shadow, 0, len(shadows)))
}
func resolveShadows(shadows []style.Shadow, ctx style.LengthContext, current matrix.Color, out []paint.Shadow) ([]paint.Shadow, error) {
	for _, s := range shadows {
		x, err := s.X.ResolveLength(ctx)
		if err != nil {
			return nil, err
		}
		y, err := s.Y.ResolveLength(ctx)
		if err != nil {
			return nil, err
		}
		shadow := paint.Shadow{X: x, Y: y, Color: matrix.Color(s.Color.Resolve(current)), CurrentColor: s.Color.Current, Inset: s.Inset}
		if s.Blur.Str != "" {
			blur, err := s.Blur.ResolveLength(ctx)
			if err != nil {
				return nil, err
			}
			if blur != 0 {
				return nil, fmt.Errorf("nonzero shadow blur unsupported")
			}
		}
		if s.Spread.Str != "" {
			shadow.Spread, err = s.Spread.ResolveLength(ctx)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, shadow)
	}
	return out, nil
}
