/******************************************************************************/
/* discovery_loopback_test.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package master_server

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	"kaijuengine.com/engine"
)

func TestDiscoveryLoopback(t *testing.T) {
	t.Setenv("KAIJU_NET_DROP_PCT", "0")
	updater := engine.NewUpdater()
	defer updater.Destroy()
	master, err := newMasterServer(&updater, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	t.Setenv("KAIJU_MASTER_ADDR", fmt.Sprintf("127.0.0.1:%d", master.server.LocalAddr().Port))

	// Query first so the listing gets a nonzero ID. Omitting the ID from
	// the join request would otherwise go unnoticed with a single host.
	var browser, host MasterServerClient
	var listing ResponseServerList
	var serverAddr, clientAddr string
	var pages int
	var total uint32
	browser.OnServerList = func(entries []ResponseServerList, count uint32) {
		pages++
		total = count
		if count > 0 {
			listing = entries[0]
		}
	}
	browser.OnServerJoin = func(addr string) { serverAddr = addr }
	host.OnClientJoin = func(addr string) { clientAddr = addr }
	browser.OnError = func(code uint8) { t.Fatalf("discovery error %d", code) }
	if err := browser.ConnectManual(&updater); err != nil {
		t.Fatal(err)
	}
	defer browser.Disconnect(&updater)
	waitFor := func(step string, ready func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !ready() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", step)
			}
			updater.Update(0.001)
			browser.Poll(0.001)
			time.Sleep(time.Millisecond)
		}
	}
	query := func(want uint32) {
		t.Helper()
		before := pages
		if err := browser.ListServers("test"); err != nil {
			t.Fatal(err)
		}
		waitFor("list response", func() bool { return pages > before })
		if total != want {
			t.Fatalf("got %d listings, want %d", total, want)
		}
	}
	query(0)
	if err := host.Connect(&updater); err != nil {
		t.Fatal(err)
	}
	defer host.Disconnect(&updater)
	if err := host.RegisterServer("test", "session", 27015, 8, 2); err != nil {
		t.Fatal(err)
	}
	waitFor("registration", func() bool { return len(master.serverList) == 1 })
	query(1)
	if listing.Id == 0 || listing.Port != 27015 || listing.MaxPlayers != 8 || listing.CurrentPlayers != 2 {
		t.Fatalf("unexpected listing %+v", listing)
	}
	host.SetPlayerCount(3)
	updater.Update(pingIntervalSeconds + 1)
	waitFor("heartbeat", func() bool { return master.serverList[int(listing.Id)].currentPlayers == 3 })
	query(1)
	if listing.CurrentPlayers != 3 {
		t.Fatalf("got %d players after heartbeat, want 3", listing.CurrentPlayers)
	}
	if err := browser.JoinServer(listing.Id); err != nil {
		t.Fatal(err)
	}
	waitFor("join callbacks", func() bool { return serverAddr != "" && clientAddr != "" })
	if serverAddr != "127.0.0.1:27015" {
		t.Fatalf("unexpected server endpoint %q", serverAddr)
	}
	client, err := netip.ParseAddrPort(clientAddr)
	if err != nil || !client.Addr().IsLoopback() || client.Port() == 0 {
		t.Fatalf("unexpected client endpoint %q", clientAddr)
	}
	host.UnregisterServer()
	waitFor("unregistration", func() bool { return len(master.serverList) == 0 })
	query(0)
}
