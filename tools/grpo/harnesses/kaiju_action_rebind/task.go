package gameplay

import (
	"kaijuengine.com/platform/hid"
)

func Rebind(c hid.ActionConfig, name, key string) (hid.ActionConfig, error) {
	for i := range c {
		if c[i].Name == name {
			c[i].Bindings = []hid.Binding{{Key: key}}
		}
	}
	return c, nil
}
