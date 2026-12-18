/******************************************************************************/
/* network_server.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package network

import (
	"encoding/binary"
	"errors"
	"log/slog"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/platform/concurrent"
)

type ClientMessage struct {
	reliable   bool
	message    [maxPacketSize]byte
	messageLen uint16
	Client     *ServerClient
}

func (c *ClientMessage) IsFromServer() bool {
	return c.Client == nil || c.Client.addr == nil
}

func clientMessageFromPacket(packet NetworkPacketUDP, client *ServerClient) ClientMessage {
	cm := ClientMessage{
		Client:     client,
		reliable:   packet.isReliable(),
		messageLen: packet.messageLen,
	}
	copy(cm.message[:], packet.message[:packet.messageLen])
	return cm
}

// Reliable reports whether this message came through the ordered channel.
func (c *ClientMessage) Reliable() bool { return c.reliable }

func (c *ClientMessage) Message() []byte { return c.message[:c.messageLen] }

type ServerClient struct {
	id             int
	addr           *net.UDPAddr
	writeBuffer    []byte
	reliableBuffer []NetworkPacketUDP
	reliableOrder  uint64 // next expected order, owned by the reader
	sendOrder      uint64 // next outgoing order, guarded by NetworkUDP.pendingMutex
	writeMutex     sync.Mutex
}

type NetworkServer struct {
	NetworkUDP
	ClientMessageQueue concurrent.MessageQueue[ClientMessage]
	clients            map[string]*ServerClient
	clientsMutex       sync.RWMutex
	nextClientId       int
}

func NewServerUDP() NetworkServer {
	return NetworkServer{
		clients: make(map[string]*ServerClient),
	}
}

// LocalAddr returns a copy of the listening address, or nil when closed.
// When Serve requests port zero, this reports the port assigned by the OS.
func (s *NetworkServer) LocalAddr() *net.UDPAddr {
	conn := s.conn.Load()
	if conn == nil {
		return nil
	}
	return net.UDPAddrFromAddrPort(conn.LocalAddr().(*net.UDPAddr).AddrPort())
}

func (c *ServerClient) Id() int         { return c.id }
func (c *ServerClient) Address() string { return c.addr.String() }

func (c *ServerClient) PortlessAddress() string {
	return c.addr.AddrPort().Addr().Unmap().String()
}

func (s *NetworkServer) addClient(addr *net.UDPAddr) *ServerClient {
	s.clientsMutex.Lock()
	defer s.clientsMutex.Unlock()
	key := addr.String()
	if existing := s.clients[key]; existing != nil {
		return existing
	}
	if s.clients == nil {
		s.clients = make(map[string]*ServerClient)
	}
	client := &ServerClient{
		id:          s.nextClientId,
		addr:        addr,
		writeBuffer: make([]byte, maxPacketSize),
	}
	s.clients[key] = client
	s.nextClientId++
	return client
}

func (s *NetworkServer) RemoveClient(client *ServerClient) {
	if client == nil || client.addr == nil {
		return
	}
	s.clientsMutex.Lock()
	defer s.clientsMutex.Unlock()
	if s.clients[client.addr.String()] == client {
		delete(s.clients, client.addr.String())
		s.forget(client)
	}
}

// PendingReliable counts the outstanding ordered packets for this receiver.
func (s *NetworkServer) PendingReliable(client *ServerClient) int {
	s.pendingMutex.RLock()
	defer s.pendingMutex.RUnlock()
	count := 0
	for _, p := range s.pendingPackets {
		if p.target == client {
			count++
		}
	}
	return count
}

func (s *NetworkServer) HolePunchClient(address string, port uint16) (*ServerClient, error) {
	portStr := strconv.Itoa(int(port))
	addr, err := net.ResolveUDPAddr("udp", net.JoinHostPort(address, portStr))
	if err != nil {
		return nil, err
	}
	// Incoming acknowledgments must resolve to the same peer that sent
	// the first packet, even before a client has sent us a message.
	s.lifecycle.RLock()
	defer s.lifecycle.RUnlock()
	return s.addClient(addr), nil
}

func (s *NetworkServer) Serve(updater *engine.Updater, port uint16) error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if s.IsLive() {
		return errors.New("UDP server is already listening")
	}
	if updater == nil {
		return errors.New("UDP server requires an updater")
	}
	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: int(port)})
	if err != nil {
		slog.Error("failed to listen on the UDP server", "error", err, "port", port)
		return err
	}
	s.ClientMessageQueue.Flush()
	s.start(conn, updater, s.update, s.readMessages)
	slog.Info("UDP server started listening", "address", conn.LocalAddr())
	return nil
}

func (s *NetworkServer) sendPacket(packet NetworkPacketUDP, client *ServerClient) error {
	conn := s.conn.Load()
	if conn == nil {
		return errors.New("the network server is not listening")
	}
	client.writeMutex.Lock()
	defer client.writeMutex.Unlock()
	n, err := packetToMessage(packet, client.writeBuffer)
	if err != nil {
		return err
	}
	_, err = conn.WriteToUDP(client.writeBuffer[:n], client.addr)
	if err != nil {
		slog.Error("failed to write message to client", "error", err, "client", client.Address())
		return err
	}
	return nil
}

func (s *NetworkServer) SendMessageUnreliable(message []byte, client *ServerClient) error {
	return s.sendMessage(message, client, false)
}

func (s *NetworkServer) SendMessageReliable(message []byte, client *ServerClient) error {
	return s.sendMessage(message, client, true)
}

func (s *NetworkServer) sendMessage(message []byte, client *ServerClient, reliable bool) error {
	s.lifecycle.RLock()
	defer s.lifecycle.RUnlock()
	// RemoveClient must not discard a peer between this check and
	// queueing its retry. Reject stale peers even if the address is reused.
	s.clientsMutex.RLock()
	defer s.clientsMutex.RUnlock()
	if client == nil || client.addr == nil || s.clients[client.addr.String()] != client {
		return errors.New("UDP peer is disconnected")
	}
	if reliable {
		p, err := s.queueReliable(message, client)
		if err != nil {
			return err
		}
		return s.sendPacket(p, client)
	}
	if len(message) > MaxMessageSize {
		return errMessageSize
	}
	return s.sendPacket(s.createUnreliable(message), client)
}

func (s *NetworkServer) readMessages(conn *net.UDPConn) {
	readBuffer := make([]byte, maxPacketSize+1)
	for {
		n, remoteAddr, err := conn.ReadFromUDP(readBuffer)
		if s.conn.Load() != conn {
			break
		}
		if err != nil && n >= len(readBuffer) {
			continue
		}
		if err != nil {
			slog.Error("failed reading client message", "error", err)
			continue
		}
		packet, valid := decodeDatagram(readBuffer[:n])
		if !valid || s.loss.drop() {
			continue
		}
		s.clientsMutex.RLock()
		client, ok := s.clients[remoteAddr.String()]
		s.clientsMutex.RUnlock()
		if !ok {
			if packet.isAck() || (packet.isReliable() && packet.order >= reliableWindow) {
				continue
			}
			client = s.addClient(remoteAddr)
		}
		if packet.isAck() {
			s.removePendingPacket(client, int64(binary.LittleEndian.Uint64(packet.message[:])))
		} else if packet.isReliable() {
			if !client.acceptsOrder(packet.order) {
				continue
			}
			s.sendPacket(s.createAck(readBuffer[:8]), client)
			client.flushPending(packet, &s.ClientMessageQueue)
		} else {
			s.ClientMessageQueue.Enqueue(clientMessageFromPacket(packet, client))
		}
	}
	s.clientsMutex.Lock()
	clear(s.clients)
	s.clientsMutex.Unlock()
	slog.Info("UDP network server stopped reading messages")
}

// Do not acknowledge packets beyond the reorder window. The sender
// will retry them once the receiver has caught up.
const reliableWindow = 1024

func (client *ServerClient) acceptsOrder(order uint64) bool {
	return order < client.reliableOrder || order-client.reliableOrder < reliableWindow
}

func (client *ServerClient) flushPending(p NetworkPacketUDP, messageQueue *concurrent.MessageQueue[ClientMessage]) {
	if p.order < client.reliableOrder {
		// We already have processed this packet
		return
	}
	if p.order == client.reliableOrder {
		client.reliableBuffer = append(client.reliableBuffer, p)
		// Reverse the list so that the lowest id (the one we're on) is at the end
		sort.Slice(client.reliableBuffer, func(i, j int) bool {
			return client.reliableBuffer[i].order > client.reliableBuffer[j].order
		})
		// Go backwards through the list until we hit an id we're not ready for
		end := len(client.reliableBuffer) - 1
		for ; end >= 0; end-- {
			if client.reliableBuffer[end].order == client.reliableOrder {
				messageQueue.Enqueue(clientMessageFromPacket(client.reliableBuffer[end], client))
				// Go to the next reliable message id
				client.reliableOrder++
			} else {
				break
			}
		}
		// Remove all of the processed messages from the end
		client.reliableBuffer = client.reliableBuffer[:end+1]
	} else {
		for i := range client.reliableBuffer {
			if p.order == client.reliableBuffer[i].order {
				// We've already added this reliable packet to the list
				return
			}
		}
		client.reliableBuffer = append(client.reliableBuffer, p.clone())
	}
}

func (s *NetworkServer) update(deltaTime float64) {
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
			s.sendPacket(pp.packet, pp.target)
		}
	}
}
