//go:build !surfacegi

package gameplay

import "kaijuengine.com/engine"

func configure(*engine.Host) {}

func Prepare(*engine.Host) {}

func trialState(*engine.Host) string { return "original" }
