package vulkan

import (
	"errors"

	"kaijuengine.com/platform/dynlib"
)

func openLoader() (dynlib.Library, error) { return 0, errors.ErrUnsupported }
