/******************************************************************************/
/* network_packet_udp.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package network

import (
	"encoding/binary"
	"errors"
	"log/slog"
	"time"
	"unsafe"
)

const maxPacketSize = 1024
const packetOverhead = 8 + 8 + 2 + 4 // ID, order, message length and flags

// MaxMessageSize is the largest UDP message payload in bytes.
const MaxMessageSize = maxPacketSize - packetOverhead

var errMessageSize = errors.New("UDP message exceeds the datagram payload limit")

// decodeDatagram validates the complete datagram before exposing it to the
// reliable channel. The low-level codec also serves binary layout tests.
func decodeDatagram(data []byte) (NetworkPacketUDP, bool) {
	if len(data) < packetOverhead || len(data) > maxPacketSize ||
		int(binary.LittleEndian.Uint16(data[16:])) != len(data)-packetOverhead {
		return NetworkPacketUDP{}, false
	}
	p := packetFromMessage(data)
	switch p.typeFlags {
	case 0:
		return p, p.order == 0
	case udpPacketTypeReliable:
		return p, true
	case udpPacketTypeAck:
		return p, p.order == 0 && p.messageLen == 8
	default:
		return NetworkPacketUDP{}, false
	}
}

type udpPacketTypeFlags = uint32

const (
	udpPacketTypeReliable = udpPacketTypeFlags(1 << 0)
	udpPacketTypeAck      = udpPacketTypeFlags(1 << 1)
)

type NetworkPacketUDP struct {
	timestamp  int64
	order      uint64
	messageLen uint16
	message    [maxPacketSize]byte
	typeFlags  udpPacketTypeFlags
	nextRetry  time.Time
}

func (p *NetworkPacketUDP) isReliable() bool {
	return p.typeFlags&udpPacketTypeReliable != 0
}

func (p *NetworkPacketUDP) isAck() bool {
	return p.typeFlags&udpPacketTypeAck != 0
}

func (p *NetworkPacketUDP) clone() NetworkPacketUDP {
	c := NetworkPacketUDP{
		timestamp:  p.timestamp,
		order:      p.order,
		messageLen: p.messageLen,
		typeFlags:  p.typeFlags,
		nextRetry:  p.nextRetry,
	}
	copy(c.message[:], p.message[:])
	return c
}

func packetToMessage(packet NetworkPacketUDP, buffer []byte) (int, error) {
	totalSize := unsafe.Sizeof(packet.timestamp) +
		unsafe.Sizeof(packet.order) +
		unsafe.Sizeof(packet.messageLen) +
		uintptr(packet.messageLen) +
		unsafe.Sizeof(packet.typeFlags)
	if uintptr(len(buffer)) < totalSize {
		const err = "buffer is not large enough to hold the message"
		slog.Error(err, "bufferSize", len(buffer), "dataSize", totalSize)
		return 0, errors.New(err)
	}
	p := uintptr(0)
	binary.LittleEndian.PutUint64(buffer[p:], uint64(packet.timestamp))
	p += unsafe.Sizeof(packet.timestamp)
	binary.LittleEndian.PutUint64(buffer[p:], packet.order)
	p += unsafe.Sizeof(packet.order)
	binary.LittleEndian.PutUint16(buffer[p:], packet.messageLen)
	p += unsafe.Sizeof(packet.messageLen)
	p += uintptr(copy(buffer[p:], packet.message[:packet.messageLen]))
	binary.LittleEndian.PutUint32(buffer[p:], packet.typeFlags)
	return int(totalSize), nil
}

func packetFromMessage(message []byte) NetworkPacketUDP {
	packet := NetworkPacketUDP{}
	p := uintptr(0)
	packet.timestamp = int64(binary.LittleEndian.Uint64(message[p:]))
	p += unsafe.Sizeof(packet.timestamp)
	packet.order = binary.LittleEndian.Uint64(message[p:])
	p += unsafe.Sizeof(packet.order)
	packet.messageLen = binary.LittleEndian.Uint16(message[p:])
	p += unsafe.Sizeof(packet.messageLen)
	p += uintptr(copy(packet.message[:], message[p:p+uintptr(packet.messageLen)]))
	packet.typeFlags = binary.LittleEndian.Uint32(message[p:])
	return packet
}
