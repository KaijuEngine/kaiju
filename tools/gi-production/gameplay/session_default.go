//go:build !android || !afterlight_session

package gameplay

import "kaijuengine.com/engine"

func loadSession(*engine.Host) {}
