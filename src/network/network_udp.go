/******************************************************************************/
/* network_udp.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package network

import (
	"errors"
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/klib"
)

const reliableRetryDelay = time.Millisecond * 15

type PendingNetworkPacketUDP struct {
	target *ServerClient
	packet NetworkPacketUDP
}

type NetworkUDP struct {
	lifecycle      sync.RWMutex // excludes socket replacement while a public send is in flight
	conn           atomic.Pointer[net.UDPConn]
	pendingPackets []PendingNetworkPacketUDP
	pendingMutex   sync.RWMutex
	updateId       engine.UpdateId
	updater        *engine.Updater
	readDone       chan struct{}
	loss           packetLoss
	// The timestamp field doubles as the ID echoed in acknowledgments.
	// Clock timestamps can collide on consecutive sends and clear the
	// wrong retry, leaving a permanent gap in the ordered channel.
	nextPacketId atomic.Int64
}

func (n *NetworkUDP) newPacketId() int64 {
	return n.nextPacketId.Add(1)
}

func (n *NetworkUDP) IsLive() bool { return n.conn.Load() != nil }

// start runs under the lifecycle lock. Only one reader owns the connection
// and its packet loss generator until Close waits for it to finish.
func (n *NetworkUDP) start(conn *net.UDPConn, updater *engine.Updater, update func(float64), read func(*net.UDPConn)) {
	n.loss.configure()
	n.readDone = make(chan struct{})
	n.updater = updater
	n.updateId = updater.AddUpdate(update)
	n.conn.Store(conn)
	go func() {
		defer close(n.readDone)
		read(conn)
	}()
}

// Close stops the reader and unregisters retries from the original updater.
// The argument is retained for compatibility with existing callers.
func (n *NetworkUDP) Close(_ *engine.Updater) {
	n.lifecycle.Lock()
	defer n.lifecycle.Unlock()
	n.pendingMutex.Lock()
	if conn := n.conn.Swap(nil); conn != nil {
		conn.Close()
	}
	n.pendingPackets = nil
	n.pendingMutex.Unlock()
	// The reader may need pendingMutex to process a final acknowledgment.
	if n.readDone != nil {
		<-n.readDone
		n.readDone = nil
	}
	if n.updater != nil {
		n.updater.RemoveUpdate(&n.updateId)
		n.updater = nil
	}
}

func (n *NetworkUDP) removePendingPacket(target *ServerClient, id int64) {
	n.pendingMutex.Lock()
	defer n.pendingMutex.Unlock()
	for i := range n.pendingPackets {
		if n.pendingPackets[i].target == target && n.pendingPackets[i].packet.timestamp == id {
			n.pendingPackets = klib.RemoveUnordered(n.pendingPackets, i)
			break
		}
	}
}

func (n *NetworkUDP) createUnreliable(message []byte) NetworkPacketUDP {
	packet := NetworkPacketUDP{
		timestamp:  n.newPacketId(),
		messageLen: uint16(len(message)),
	}
	copy(packet.message[:], message)
	return packet
}

func (n *NetworkUDP) queueReliable(message []byte, target *ServerClient) (NetworkPacketUDP, error) {
	n.pendingMutex.Lock()
	defer n.pendingMutex.Unlock()
	if len(message) > MaxMessageSize {
		return NetworkPacketUDP{}, errMessageSize
	}
	if !n.IsLive() || target == nil {
		return NetworkPacketUDP{}, errors.New("UDP peer is disconnected")
	}
	return n.createReliable(message, target), nil
}

func (n *NetworkUDP) forget(target *ServerClient) {
	n.pendingMutex.Lock()
	defer n.pendingMutex.Unlock()
	n.pendingPackets = slices.DeleteFunc(n.pendingPackets, func(p PendingNetworkPacketUDP) bool { return p.target == target })
}

// createReliable runs under pendingMutex on a live transport.
func (n *NetworkUDP) createReliable(message []byte, target *ServerClient) NetworkPacketUDP {
	packet := NetworkPacketUDP{
		timestamp:  n.newPacketId(),
		order:      target.sendOrder,
		messageLen: uint16(len(message)),
		typeFlags:  udpPacketTypeReliable,
		nextRetry:  time.Now().Add(reliableRetryDelay),
	}
	target.sendOrder++
	copy(packet.message[:], message)
	n.pendingPackets = append(n.pendingPackets, PendingNetworkPacketUDP{
		target: target,
		packet: packet,
	})
	return packet
}

func (n *NetworkUDP) createAck(fromTimestamp []byte) NetworkPacketUDP {
	packet := NetworkPacketUDP{
		timestamp:  n.newPacketId(),
		messageLen: uint16(len(fromTimestamp)),
		typeFlags:  udpPacketTypeAck,
	}
	copy(packet.message[:], fromTimestamp)
	return packet
}
