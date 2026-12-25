//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import _ "embed"

//go:embed gi/firsthit/opaque_relay.frag.spv
var relayFragment []byte

func opaqueRelayCode() []byte { return relayFragment }

//go:embed gi/firsthit/opaque_tile.frag.spv
var tileFragment []byte

func opaqueTileCode() []byte { return tileFragment }
