package exercise

import (
	"sync/atomic"
)

type Config struct {
	current atomic.Pointer[map[string]string]
}

func (c *Config) Store(m map[string]string) { c.current.Store(&m) }
func (c *Config) Load() map[string]string {
	p := c.current.Load()
	if p == nil {
		return nil
	}
	return *p
}
