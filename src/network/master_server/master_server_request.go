/******************************************************************************/
/* master_server_request.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package master_server

import (
	"encoding/binary"
	"unsafe"
)

type MasterServerRequestType = uint8

const (
	RequestTypeRegisterServer = MasterServerRequestType(iota)
	RequestTypeUnregisterServer
	RequestTypePing
	RequestTypeServerList
	RequestTypeJoinServer
)

type Request struct {
	Game           [gameKeySize]byte
	Name           [gameNameSize]byte
	Password       [MaxPasswordSize]byte
	ServerId       uint64
	MaxPlayers     uint16
	CurrentPlayers uint16
	Port           uint16 // Port on which the session accepts players.
	Type           MasterServerRequestType
}

func (r *Request) Serialize(buffer []byte) {
	offset := copy(buffer, r.Game[:])
	offset += copy(buffer[offset:], r.Name[:])
	offset += copy(buffer[offset:], r.Password[:])
	binary.LittleEndian.PutUint64(buffer[offset:], r.ServerId)
	offset += int(unsafe.Sizeof(r.ServerId))
	binary.LittleEndian.PutUint16(buffer[offset:], r.MaxPlayers)
	offset += int(unsafe.Sizeof(r.MaxPlayers))
	binary.LittleEndian.PutUint16(buffer[offset:], r.CurrentPlayers)
	offset += int(unsafe.Sizeof(r.CurrentPlayers))
	binary.LittleEndian.PutUint16(buffer[offset:], r.Port)
	offset += int(unsafe.Sizeof(r.Port))
	buffer[offset] = r.Type
}

func DeserializeRequest(buffer []byte) Request {
	r := Request{}
	offset := copy(r.Game[:], buffer)
	offset += copy(r.Name[:], buffer[offset:])
	offset += copy(r.Password[:], buffer[offset:])
	r.ServerId = binary.LittleEndian.Uint64(buffer[offset:])
	offset += int(unsafe.Sizeof(r.ServerId))
	r.MaxPlayers = binary.LittleEndian.Uint16(buffer[offset:])
	offset += int(unsafe.Sizeof(r.MaxPlayers))
	r.CurrentPlayers = binary.LittleEndian.Uint16(buffer[offset:])
	offset += int(unsafe.Sizeof(r.CurrentPlayers))
	r.Port = binary.LittleEndian.Uint16(buffer[offset:])
	offset += int(unsafe.Sizeof(r.Port))
	r.Type = buffer[offset]
	return r
}
