/******************************************************************************/
/* master_server.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package master_server

import (
	"log/slog"
	"net"
	"slices"
	"sort"
	"strconv"
	"time"

	"kaijuengine.com/debug"
	"kaijuengine.com/engine"
	"kaijuengine.com/klib"
	"kaijuengine.com/network"
)

const (
	MaxPasswordSize = 16
	// MaxGameNameSize is the maximum session name length in bytes.
	MaxGameNameSize = gameNameSize

	defaultMasterAddress = "localhost"
	defaultMasterPort    = 15973

	serverTimeout = time.Second * 30
	gameKeySize   = 32
	gameNameSize  = 64

	// The protocol includes trailing padding after the packed fields.
	// Keep packet lengths independent of local struct alignment.
	requestSize  = 128 // 127 bytes of data
	responseSize = 880 // 850 bytes of data
)

// resolveMasterTarget accepts a host or host:port from KAIJU_MASTER_ADDR.
func resolveMasterTarget(env string) (string, uint16) {
	if env == "" {
		return defaultMasterAddress, defaultMasterPort
	}
	host, portStr, err := net.SplitHostPort(env)
	if err != nil {
		return env, defaultMasterPort
	}
	p, err := strconv.ParseUint(portStr, 10, 16)
	if err != nil || p == 0 {
		return defaultMasterAddress, defaultMasterPort
	}
	return host, uint16(p)
}

type MasterServer struct {
	server     network.NetworkServer
	serverList map[int]ServerListing
	updater    *engine.Updater
	updateId   engine.UpdateId
}

type ServerListing struct {
	game           string
	name           string
	password       string
	client         *network.ServerClient
	maxPlayers     uint16
	currentPlayers uint16
	port           uint16
	timeoutAt      time.Time
}

func New(updater *engine.Updater) (*MasterServer, error) {
	return newMasterServer(updater, defaultMasterPort)
}

func newMasterServer(updater *engine.Updater, port uint16) (*MasterServer, error) {
	ms := &MasterServer{
		server:     network.NewServerUDP(),
		serverList: make(map[int]ServerListing),
		updater:    updater,
	}
	if err := ms.server.Serve(updater, port); err != nil {
		return nil, err
	}
	ms.updateId = updater.AddUpdate(ms.update)
	return ms, nil
}

// Close stops processing discovery requests and releases the UDP socket.
func (m *MasterServer) Close() {
	m.updater.RemoveUpdate(&m.updateId)
	m.server.Close(m.updater)
}

func (m *MasterServer) update(float64) {
	messages := m.server.ClientMessageQueue.Flush()
	for i := range messages {
		m.processMessage(messages[i])
	}
	m.evictUnresponsiveServers()
}

func (m *MasterServer) evictUnresponsiveServers() {
	now := time.Now()
	for k, serv := range m.serverList {
		if serv.timeoutAt.Before(now) {
			slog.Info("Game server has timed out", "address", serv.client.Address())
			m.server.RemoveClient(serv.client)
			delete(m.serverList, k)
		}
	}
}

func (m *MasterServer) processMessage(msg network.ClientMessage) {
	buffer := msg.Message()
	if len(buffer) != requestSize {
		return
	}
	req := DeserializeRequest(buffer)
	if _, exists := m.serverList[msg.Client.Id()]; exists {
		m.processClientMessage(req, msg)
	} else if req.Type == RequestTypeRegisterServer {
		debug.Log("<- Register")
		m.processNewServer(req, msg)
	} else {
		m.processClientRequestMessage(req, msg)
	}
}

func (m *MasterServer) processClientMessage(req Request, msg network.ClientMessage) {
	id := msg.Client.Id()
	switch req.Type {
	case RequestTypeUnregisterServer:
		debug.Log("<- Unregister")
		delete(m.serverList, id)
	case RequestTypeRegisterServer, RequestTypePing:
		debug.Log("<- Ping")
		m.applyListingRefresh(id, req)
	}
}

func (m *MasterServer) processNewServer(req Request, msg network.ClientMessage) {
	if req.Type != RequestTypeRegisterServer {
		return
	}
	err := m.sendResponse(Response{Type: ResponseTypeConfirmRegister}, msg.Client)
	if err == nil {
		listing := ServerListing{
			game:           klib.ByteArrayToString(req.Game[:]),
			name:           klib.ByteArrayToString(req.Name[:]),
			password:       klib.ByteArrayToString(req.Password[:]),
			client:         msg.Client,
			maxPlayers:     req.MaxPlayers,
			currentPlayers: req.CurrentPlayers,
			port:           req.Port,
			timeoutAt:      time.Now().Add(serverTimeout),
		}
		m.serverList[msg.Client.Id()] = listing
	}
}

func (m *MasterServer) processClientRequestMessage(req Request, msg network.ClientMessage) {
	switch req.Type {
	case RequestTypeServerList:
		debug.Log("<- Server list")
		m.sendServerList(req, msg)
	case RequestTypeJoinServer:
		debug.Log("<- Join server")
		if serv, ok := m.serverList[int(req.ServerId)]; ok {
			if serv.password == klib.ByteArrayToString(req.Password[:]) {
				res := Response{Type: ResponseTypeJoinServerInfo}
				copy(res.Address[:], joinAddress(serv.client.Address(), serv.port))
				m.sendResponse(res, msg.Client)
				servRes := Response{Type: ResponseTypeClientJoinInfo}
				copy(servRes.Address[:], msg.Client.Address())
				m.sendResponse(servRes, serv.client)
			} else {
				m.sendResponse(Response{Type: ResponseTypeError, Error: ErrorIncorrectPassword}, msg.Client)
			}
		} else {
			m.sendResponse(Response{Type: ResponseTypeError, Error: ErrorServerDoesntExist}, msg.Client)
		}
	}
}

// listResponses sends one empty page when no sessions match so the
// client can distinguish an empty list from a timeout.
func listResponses(listings []ServerListing) []Response {
	if len(listings) == 0 {
		return []Response{{Type: ResponseTypeServerList}}
	}
	responses := make([]Response, 0, (len(listings)+serversPerResponse-1)/serversPerResponse)
	for page := range slices.Chunk(listings, serversPerResponse) {
		res := Response{Type: ResponseTypeServerList, TotalList: uint32(len(listings))}
		for i, serv := range page {
			res.List[i] = ResponseServerList{
				Id:             uint64(serv.client.Id()),
				MaxPlayers:     serv.maxPlayers,
				CurrentPlayers: serv.currentPlayers,
				Port:           serv.port,
			}
			copy(res.List[i].Name[:], serv.name)
		}
		responses = append(responses, res)
	}
	return responses
}

func (m *MasterServer) sendServerList(req Request, msg network.ClientMessage) {
	game := klib.ByteArrayToString(req.Game[:])
	listings := make([]ServerListing, 0, len(m.serverList))
	for _, serv := range m.serverList {
		if serv.game == game {
			listings = append(listings, serv)
		}
	}
	sort.Slice(listings, func(i, j int) bool {
		return listings[i].client.Id() < listings[j].client.Id()
	})
	for _, res := range listResponses(listings) {
		m.sendResponse(res, msg.Client)
	}
}

// joinAddress replaces the discovery socket's ephemeral port with the
// registered game port, retaining the IP observed by the master.
func joinAddress(observedAddress string, gamePort uint16) string {
	host, _, err := net.SplitHostPort(observedAddress)
	if err != nil {
		host = observedAddress
	}
	return net.JoinHostPort(host, strconv.FormatUint(uint64(gamePort), 10))
}

func (m *MasterServer) applyListingRefresh(id int, req Request) {
	serv := m.serverList[id]
	serv.currentPlayers = req.CurrentPlayers
	serv.port = req.Port
	serv.timeoutAt = time.Now().Add(serverTimeout)
	m.serverList[id] = serv
}

func (m *MasterServer) sendResponse(res Response, client *network.ServerClient) error {
	switch res.Type {
	case ResponseTypeConfirmRegister:
		debug.Log("-> Confirm register")
	case ResponseTypeServerList:
		debug.Log("-> Server list")
	case ResponseTypeJoinServerInfo:
		debug.Log("-> Join server info")
	case ResponseTypeClientJoinInfo:
		debug.Log("-> Client join info")
	case ResponseTypeError:
		debug.Log("-> Error", "error", res.Error)
	}
	buff := [responseSize]byte{}
	res.Serialize(buff[:])
	return m.server.SendMessageReliable(buff[:], client)
}
