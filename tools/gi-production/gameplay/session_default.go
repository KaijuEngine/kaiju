//go:build (!android || !afterlight_session) && (!windows || !surfacegi)

package gameplay

import "kaijuengine.com/engine"

func loadSession(*engine.Host) {}
