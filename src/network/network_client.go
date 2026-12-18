/******************************************************************************/
/* network_client.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package network

import (
	"encoding/binary"
	"errors"
	"log/slog"
	"net"
	"strconv"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/platform/concurrent"
)

type NetworkClient struct {
	NetworkUDP
	ServerClient
	ServerMessageQueue concurrent.MessageQueue[ClientMessage]
	readBuffer         []byte
}

func NewClientUDP() NetworkClient {
	return NetworkClient{
		ServerClient: ServerClient{
			writeBuffer: make([]byte, maxPacketSize),
		},
		readBuffer: make([]byte, maxPacketSize+1),
	}
}

func (c *NetworkClient) Connect(updater *engine.Updater, address string, port uint16) error {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	if c.IsLive() {
		return errors.New("UDP client is already connected")
	}
	if updater == nil {
		return errors.New("UDP client requires an updater")
	}
	portStr := strconv.Itoa(int(port))
	serverAddr, err := net.ResolveUDPAddr("udp", net.JoinHostPort(address, portStr))
	if err != nil {
		slog.Error("failed to resolve the UDP host address", "error", err, "address", address, "port", port)
		return err
	}
	conn, err := net.DialUDP("udp", nil, serverAddr)
	if err != nil {
		slog.Error("failed to dial the UDP server", "error", err, "address", address, "port", port)
		return err
	}
	if c.writeBuffer == nil {
		c.writeBuffer = make([]byte, maxPacketSize)
		c.readBuffer = make([]byte, maxPacketSize+1)
	}
	c.sendOrder, c.reliableOrder = 0, 0
	c.reliableBuffer = nil
	c.ServerMessageQueue.Flush()
	c.start(conn, updater, c.update, c.readMessages)
	return nil
}

func (c *NetworkClient) sendPacket(packet NetworkPacketUDP) error {
	conn := c.conn.Load()
	if conn == nil {
		return errors.New("the network client is not connected")
	}
	c.writeMutex.Lock()
	defer c.writeMutex.Unlock()
	n, err := packetToMessage(packet, c.writeBuffer)
	if err != nil {
		return err
	}
	_, err = conn.Write(c.writeBuffer[:n])
	if err != nil {
		slog.Error("error writing message from client to server", "error", err, "packet", packet)
		return err
	}
	return nil
}

func (c *NetworkClient) SendMessageUnreliable(message []byte) error {
	c.lifecycle.RLock()
	defer c.lifecycle.RUnlock()
	if len(message) > MaxMessageSize {
		return errMessageSize
	}
	return c.sendPacket(c.createUnreliable(message))
}

func (c *NetworkClient) SendMessageReliable(message []byte) error {
	c.lifecycle.RLock()
	defer c.lifecycle.RUnlock()
	p, err := c.queueReliable(message, &c.ServerClient)
	if err != nil {
		return err
	}
	return c.sendPacket(p)
}

// ReadMessages waits for the reader started by Connect to finish.
func (c *NetworkClient) ReadMessages() {
	c.lifecycle.RLock()
	done := c.readDone
	c.lifecycle.RUnlock()
	if done != nil {
		<-done
	}
}

func (c *NetworkClient) readMessages(conn *net.UDPConn) {
	buffer := c.readBuffer
	for {
		n, err := conn.Read(buffer)
		if c.conn.Load() != conn {
			break
		}
		if err != nil && n >= len(buffer) {
			continue
		}
		if err != nil {
			slog.Debug("UDP client read failed", "error", err)
			break
		}
		p, valid := decodeDatagram(buffer[:n])
		if !valid || c.loss.drop() {
			continue
		}
		if p.isAck() {
			c.removePendingPacket(&c.ServerClient, int64(binary.LittleEndian.Uint64(p.message[:])))
		} else if p.isReliable() {
			if !c.acceptsOrder(p.order) {
				continue
			}
			c.sendPacket(c.createAck(buffer[:8]))
			c.flushPending(p, &c.ServerMessageQueue)
		} else {
			c.ServerMessageQueue.Enqueue(clientMessageFromPacket(p, nil))
		}
	}
	slog.Info("UDP network client stopped reading messages")
}

func (s *NetworkClient) update(deltaTime float64) {
	s.pendingMutex.Lock()
	defer s.pendingMutex.Unlock()
	if len(s.pendingPackets) == 0 {
		return
	}
	now := time.Now()
	for i := 0; i < len(s.pendingPackets); i++ {
		pp := &s.pendingPackets[i]
		if pp.packet.nextRetry.Before(now) {
			pp.packet.nextRetry = now.Add(reliableRetryDelay)
			s.sendPacket(pp.packet)
		}
	}
}
