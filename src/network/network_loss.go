/******************************************************************************/
/* network_loss.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package network

import (
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// KAIJU_NET_DROP_PCT simulates receive-side packet loss before processing
// acknowledgments. KAIJU_NET_DROP_SEED makes the drop sequence reproducible.
type packetLoss struct {
	pct     int
	random  *rand.Rand
	dropped atomic.Uint64
}

func (l *packetLoss) configure() {
	l.dropped.Store(0)
	l.pct = parseDropPct(os.Getenv("KAIJU_NET_DROP_PCT"))
	if l.pct == 0 {
		l.random = nil
		return
	}
	seed, err := strconv.ParseInt(os.Getenv("KAIJU_NET_DROP_SEED"), 10, 64)
	if err != nil {
		seed = time.Now().UnixNano()
	}
	l.random = rand.New(rand.NewSource(seed))
}

// DroppedPackets counts packets discarded by simulated loss since Connect or Serve.
func (n *NetworkUDP) DroppedPackets() uint64 { return n.loss.dropped.Load() }

// parseDropPct maps the env value to a drop percentage. Empty, zero,
// out-of-range, or garbage disables the hook.
func parseDropPct(env string) int {
	env = strings.TrimSpace(env)
	if env == "" {
		return 0
	}
	n, err := strconv.Atoi(env)
	if err != nil || n < 0 || n > 100 {
		return 0
	}
	return n
}

func (l *packetLoss) drop() bool {
	if l.pct == 0 || l.random.Intn(100) >= l.pct {
		return false
	}
	l.dropped.Add(1)
	return true
}
