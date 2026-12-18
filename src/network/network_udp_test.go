/******************************************************************************/
/* network_udp_test.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package network

import (
	"net"
	"testing"
	"time"

	"kaijuengine.com/engine"
)

func TestCreateUnreliablePacket(t *testing.T) {
	n := NetworkUDP{}
	msg := []byte("hello world")

	packet := n.createUnreliable(msg)

	if packet.messageLen != uint16(len(msg)) {
		t.Errorf("messageLen = %d, want %d", packet.messageLen, len(msg))
	}
	if string(packet.message[:packet.messageLen]) != string(msg) {
		t.Errorf("message content mismatch: got %q, want %q",
			string(packet.message[:packet.messageLen]), string(msg))
	}
	if packet.isReliable() {
		t.Error("unreliable packet should not have reliable flag")
	}
	if packet.isAck() {
		t.Error("unreliable packet should not have ack flag")
	}
	if packet.order != 0 {
		t.Errorf("order = %d, want 0", packet.order)
	}
	if packet.timestamp == 0 {
		t.Error("timestamp should be non-zero")
	}
	// Unreliable packets have zero nextRetry (no retry logic)
	if !packet.nextRetry.IsZero() {
		t.Error("nextRetry should be zero for unreliable packets (no retry)")
	}
}

func TestCreateReliablePacket_IncrementsOrder(t *testing.T) {
	n := NetworkUDP{}
	client := &ServerClient{sendOrder: 0}
	msg := []byte("reliable msg")

	_ = n.createReliable(msg, client)
	_ = n.createReliable(msg, client)
	_ = n.createReliable(msg, client)

	if client.sendOrder != 3 {
		t.Errorf("sendOrder = %d, want 3", client.sendOrder)
	}
	if len(n.pendingPackets) != 3 {
		t.Errorf("pendingPackets count = %d, want 3", len(n.pendingPackets))
	}
}

func TestCreateReliablePacket_HasReliableFlag(t *testing.T) {
	n := NetworkUDP{}
	client := &ServerClient{reliableOrder: 0}
	msg := []byte("test")

	packet := n.createReliable(msg, client)

	if !packet.isReliable() {
		t.Error("reliable packet should have reliable flag")
	}
	if packet.isAck() {
		t.Error("reliable packet should not have ack flag")
	}
	if packet.order != 0 {
		t.Errorf("order = %d, want 0", packet.order)
	}
	if packet.timestamp == 0 {
		t.Error("timestamp should be non-zero")
	}
	if packet.nextRetry.IsZero() {
		t.Error("nextRetry should be set for reliable packets")
	}
	if !packet.nextRetry.After(time.Now().Add(-time.Second)) {
		t.Error("nextRetry should be in the future")
	}
}

func TestCreateReliablePacket_StartingOrder(t *testing.T) {
	n := NetworkUDP{}
	client := &ServerClient{sendOrder: 10}
	msg := []byte("test")

	packet := n.createReliable(msg, client)

	if packet.order != 10 {
		t.Errorf("packet order = %d, want 10", packet.order)
	}
	if client.sendOrder != 11 {
		t.Errorf("client sendOrder = %d, want 11", client.sendOrder)
	}
}

func TestCreateAckPacket(t *testing.T) {
	n := NetworkUDP{}
	timestampBytes := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08}

	packet := n.createAck(timestampBytes)

	if !packet.isAck() {
		t.Error("ack packet should have ack flag")
	}
	if packet.isReliable() {
		t.Error("ack packet should not have reliable flag")
	}
	if packet.messageLen != uint16(len(timestampBytes)) {
		t.Errorf("messageLen = %d, want %d", packet.messageLen, len(timestampBytes))
	}
	for i, b := range timestampBytes {
		if packet.message[i] != b {
			t.Errorf("message[%d] = 0x%02x, want 0x%02x", i, packet.message[i], b)
			break
		}
	}
}

func TestRemovePendingPacket(t *testing.T) {
	n := NetworkUDP{}
	client := &ServerClient{reliableOrder: 0}

	_ = n.createReliable([]byte("a"), client)
	_ = n.createReliable([]byte("b"), client)
	_ = n.createReliable([]byte("c"), client)

	if len(n.pendingPackets) != 3 {
		t.Fatalf("expected 3 pending, got %d", len(n.pendingPackets))
	}

	// Remove the middle one
	targetTimestamp := n.pendingPackets[1].packet.timestamp
	n.removePendingPacket(client, targetTimestamp)

	if len(n.pendingPackets) != 2 {
		t.Errorf("expected 2 pending after removal, got %d", len(n.pendingPackets))
	}

	// Verify the correct one was removed
	for _, pp := range n.pendingPackets {
		if pp.packet.timestamp == targetTimestamp {
			t.Error("removed packet still exists in pending")
		}
	}
}

func TestRemovePendingPacket_EmptyList(t *testing.T) {
	n := NetworkUDP{}
	n.removePendingPacket(nil, 12345)
	if len(n.pendingPackets) != 0 {
		t.Error("should not panic on empty list")
	}
}

func TestRemovePendingPacket_NonExistentTimestamp(t *testing.T) {
	n := NetworkUDP{}
	client := &ServerClient{reliableOrder: 0}
	_ = n.createReliable([]byte("a"), client)

	n.removePendingPacket(client, 999999)
	if len(n.pendingPackets) != 1 {
		t.Errorf("expected 1 pending after removing non-existent, got %d", len(n.pendingPackets))
	}
}

// A burst of reliable sends must never share an acknowledgment ID.
func TestPacketIdsAreUnique(t *testing.T) {
	n := NetworkUDP{}
	client := &ServerClient{reliableOrder: 0}
	seen := make(map[int64]bool, 512)
	for i := 0; i < 512; i++ {
		p := n.createReliable([]byte("x"), client)
		if p.timestamp == 0 {
			t.Fatal("packet id must be non-zero")
		}
		if seen[p.timestamp] {
			t.Fatalf("duplicate packet id %d after %d packets — an ack would clear the wrong pending entry", p.timestamp, i)
		}
		seen[p.timestamp] = true
	}
}

func TestRemovePendingPacket_FirstElement(t *testing.T) {
	n := NetworkUDP{}
	client := &ServerClient{reliableOrder: 0}

	p1 := n.createReliable([]byte("a"), client)
	p2 := n.createReliable([]byte("b"), client)

	n.removePendingPacket(client, p1.timestamp)

	if len(n.pendingPackets) != 1 {
		t.Errorf("expected 1 pending, got %d", len(n.pendingPackets))
	}
	if n.pendingPackets[0].packet.timestamp != p2.timestamp {
		t.Error("wrong packet remained after removing first")
	}
}

func TestRemovePendingPacket_LastElement(t *testing.T) {
	n := NetworkUDP{}
	client := &ServerClient{reliableOrder: 0}

	p1 := n.createReliable([]byte("a"), client)
	p2 := n.createReliable([]byte("b"), client)

	n.removePendingPacket(client, p2.timestamp)

	if len(n.pendingPackets) != 1 {
		t.Errorf("expected 1 pending, got %d", len(n.pendingPackets))
	}
	if n.pendingPackets[0].packet.timestamp != p1.timestamp {
		t.Error("wrong packet remained after removing last")
	}
}

func TestUDPReconnect(t *testing.T) {
	// Keep retries in flight until shutdown, regardless of reader timing.
	t.Setenv("KAIJU_NET_DROP_PCT", "100")
	updater := engine.NewUpdater()
	var server NetworkServer
	var client NetworkClient
	defer server.Close(&updater)
	defer client.Close(&updater)
	for range 2 {
		if err := server.Serve(&updater, 0); err != nil {
			t.Fatal(err)
		}
		addr := server.LocalAddr()
		port := addr.AddrPort().Port()
		addr.Port = 0
		if port == 0 || server.LocalAddr().Port != int(port) {
			t.Fatal("LocalAddr must return a copy of the assigned address")
		}
		if err := client.Connect(&updater, "127.0.0.1", port); err != nil {
			t.Fatal(err)
		}
		if client.sendOrder != 0 || client.DroppedPackets() != 0 || len(client.ServerMessageQueue.Flush()) != 0 {
			t.Fatal("client retained state from previous connection")
		}
		if err := client.SendMessageReliable(make([]byte, MaxMessageSize+1)); err != errMessageSize {
			t.Fatalf("oversized send returned %v", err)
		}
		if err := client.SendMessageReliable(make([]byte, MaxMessageSize)); err != nil {
			t.Fatal(err)
		}
		if client.sendOrder != 1 {
			t.Fatal("oversized send consumed an order number")
		}
		client.ServerMessageQueue.Enqueue(ClientMessage{})
		local := client.conn.Load().LocalAddr().(*net.UDPAddr)
		peer, err := server.HolePunchClient("127.0.0.1", local.AddrPort().Port())
		if err != nil || peer.Address() != local.String() {
			t.Fatalf("failed to register peer %s: %v", local, err)
		}
		if err := server.SendMessageReliable([]byte("retry"), peer); err != nil {
			t.Fatal(err)
		}
		server.RemoveClient(peer)
		if server.PendingReliable(peer) != 0 || server.SendMessageReliable(nil, peer) == nil || server.SendMessageUnreliable(nil, peer) == nil {
			t.Fatal("removed peer still accepts messages or retries")
		}
		updater.Update(0)
		client.Close(nil)
		server.Close(nil)
		if client.updateId.IsValid() || server.updateId.IsValid() || len(client.pendingPackets) != 0 || server.LocalAddr() != nil {
			t.Fatal("shutdown retained an updater, pending packets or a socket")
		}
	}
}

func TestIsLive(t *testing.T) {
	n := NetworkUDP{}
	if n.IsLive() {
		t.Error("expected IsLive() = false for closed connection")
	}
}

func TestReliableRetryDelay(t *testing.T) {
	if reliableRetryDelay <= 0 {
		t.Error("reliableRetryDelay should be positive")
	}
	if reliableRetryDelay != time.Millisecond*15 {
		t.Errorf("reliableRetryDelay = %v, want %v", reliableRetryDelay, time.Millisecond*15)
	}
}

func TestPendingPacketTargetReference(t *testing.T) {
	n := NetworkUDP{}
	client := &ServerClient{reliableOrder: 0}

	_ = n.createReliable([]byte("test"), client)

	if len(n.pendingPackets) != 1 {
		t.Fatalf("expected 1 pending, got %d", len(n.pendingPackets))
	}
	if n.pendingPackets[0].target != client {
		t.Error("pending packet target should reference the same client")
	}
}

func TestCreateUnreliable_EmptyMessage(t *testing.T) {
	n := NetworkUDP{}
	packet := n.createUnreliable([]byte{})

	if packet.messageLen != 0 {
		t.Errorf("messageLen = %d, want 0", packet.messageLen)
	}
	if packet.timestamp == 0 {
		t.Error("timestamp should still be set even for empty message")
	}
}

func TestCreateReliable_MultipleClients(t *testing.T) {
	n := NetworkUDP{}
	client1 := &ServerClient{sendOrder: 0}
	client2 := &ServerClient{sendOrder: 5}

	p1 := n.createReliable([]byte("for client1"), client1)
	p2 := n.createReliable([]byte("for client2"), client2)

	if p1.order != 0 {
		t.Errorf("p1 order = %d, want 0", p1.order)
	}
	if p2.order != 5 {
		t.Errorf("p2 order = %d, want 5", p2.order)
	}
	if client1.sendOrder != 1 {
		t.Errorf("client1 sendOrder = %d, want 1", client1.sendOrder)
	}
	if client2.sendOrder != 6 {
		t.Errorf("client2 sendOrder = %d, want 6", client2.sendOrder)
	}
	if len(n.pendingPackets) != 2 {
		t.Errorf("pendingPackets = %d, want 2", len(n.pendingPackets))
	}
	if n.pendingPackets[0].target != client1 || n.pendingPackets[1].target != client2 {
		t.Error("pending packet targets mismatch")
	}
}
