/******************************************************************************/
/* network_loss_test.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package network

import "testing"

func TestParseDropPct(t *testing.T) {
	for env, want := range map[string]int{
		"": 0, "0": 0, "20": 20, "100": 100, " 35 ": 35,
		"abc": 0, "-5": 0, "101": 0,
	} {
		if got := parseDropPct(env); got != want {
			t.Errorf("parseDropPct(%q) = %d, want %d", env, got, want)
		}
	}
}
