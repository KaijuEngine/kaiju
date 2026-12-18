/******************************************************************************/
/* network_loopback_test.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package network

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"kaijuengine.com/engine"
)

func TestReliableLossLoopback(t *testing.T) {
	updater := engine.NewUpdater()
	server := startLossServer(t, &updater, "77")
	client, peer := connectLossClient(t, &updater, server)
	exchangeReliable(t, &updater, server, client, peer, 300, 4)
}

func TestLatePeerLossLoopback(t *testing.T) {
	updater := engine.NewUpdater()
	server := startLossServer(t, &updater, "931")
	first, peer := connectLossClient(t, &updater, server)
	exchangeReliable(t, &updater, server, first, peer, 120, 4)

	// Start an independent ordered stream on the same server. Send 200 KiB
	// in a burst, then verify both directions still make progress.
	late, latePeer := connectLossClient(t, &updater, server)
	exchangeReliable(t, &updater, server, late, latePeer, 256, 800)
	exchangeReliable(t, &updater, server, late, latePeer, 300, 4)
}

func startLossServer(t *testing.T, updater *engine.Updater, seed string) *NetworkServer {
	t.Helper()
	t.Setenv("KAIJU_NET_DROP_PCT", "20")
	t.Setenv("KAIJU_NET_DROP_SEED", seed)
	server := NewServerUDP()
	if err := server.Serve(updater, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close(updater) })
	return &server
}

func connectLossClient(t *testing.T, updater *engine.Updater, server *NetworkServer) (*NetworkClient, *ServerClient) {
	t.Helper()
	client := NewClientUDP()
	if err := client.Connect(updater, "127.0.0.1", server.LocalAddr().AddrPort().Port()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close(updater) })
	if err := client.SendMessageReliable([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		updater.Update(0.001)
		if msgs := server.ClientMessageQueue.Flush(); len(msgs) > 0 {
			if len(msgs) != 1 || !msgs[0].Reliable() || string(msgs[0].Message()) != "hello" {
				t.Fatal("unexpected initial delivery")
			}
			return &client, msgs[0].Client
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("timed out waiting for initial delivery")
	return nil, nil
}

// Queue both directions before pumping retries. Each packet has a unique
// payload so a duplicate, gap or change of order fails at the point of delivery.
func exchangeReliable(t *testing.T, updater *engine.Updater, server *NetworkServer, client *NetworkClient, peer *ServerClient, count, chunkSize int) {
	t.Helper()
	serverDrops, clientDrops := server.DroppedPackets(), client.DroppedPackets()
	payload := func(i, size int) []byte {
		data := bytes.Repeat([]byte{byte(i)}, size)
		binary.LittleEndian.PutUint32(data, uint32(i))
		return data
	}
	for i := range count {
		if err := server.SendMessageReliable(payload(i, chunkSize), peer); err != nil {
			t.Fatal(err)
		}
		if err := client.SendMessageReliable(payload(i, 4)); err != nil {
			t.Fatal(err)
		}
	}

	atServer, atClient := 0, 0
	deadline := time.Now().Add(5 * time.Second)
	for {
		updater.Update(0.001)
		for _, msg := range server.ClientMessageQueue.Flush() {
			if atServer >= count || msg.Client != peer || !msg.Reliable() ||
				!bytes.Equal(msg.Message(), payload(atServer, 4)) {
				t.Fatalf("unexpected delivery at server, packet %d", atServer)
			}
			atServer++
		}
		for _, msg := range client.ServerMessageQueue.Flush() {
			if atClient >= count || !msg.IsFromServer() || !msg.Reliable() ||
				!bytes.Equal(msg.Message(), payload(atClient, chunkSize)) {
				t.Fatalf("unexpected delivery at client, packet %d", atClient)
			}
			atClient++
		}
		client.pendingMutex.RLock()
		clientPending := len(client.pendingPackets)
		client.pendingMutex.RUnlock()
		serverPending := server.PendingReliable(peer)
		if atServer == count && atClient == count && clientPending == 0 && serverPending == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected %d each way, server received %d pending %d, client received %d pending %d",
				count, atServer, serverPending, atClient, clientPending)
		}
		time.Sleep(time.Millisecond)
	}
	if server.DroppedPackets() == serverDrops || client.DroppedPackets() == clientDrops {
		t.Fatal("expected packet loss in both directions")
	}
}
