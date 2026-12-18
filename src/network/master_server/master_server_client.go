/******************************************************************************/
/* master_server_client.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package master_server

import (
	"log/slog"
	"os"
	"sync"

	"kaijuengine.com/debug"
	"kaijuengine.com/engine"
	"kaijuengine.com/klib"
	"kaijuengine.com/network"
)

const (
	pingIntervalSeconds = 3.0
)

type MasterServerClient struct {
	heartbeat    sync.Mutex
	client       network.NetworkClient
	pingTime     float64
	updater      *engine.Updater
	updateId     engine.UpdateId
	isServer     bool
	playerCount  uint16
	gamePort     uint16
	OnServerList func([]ResponseServerList, uint32)
	OnServerJoin func(string)
	OnClientJoin func(string)
	OnError      func(uint8)
}

func (c *MasterServerClient) Connect(updater *engine.Updater) error {
	if err := c.ConnectManual(updater); err != nil {
		return err
	}
	c.updateId = updater.AddUpdate(c.update)
	return nil
}

// ConnectManual leaves heartbeat and callback dispatch to Poll. The updater
// still drives UDP retries.
func (c *MasterServerClient) ConnectManual(updater *engine.Updater) error {
	if c.client.IsLive() {
		c.Disconnect(updater)
	}
	if c.OnServerList == nil {
		c.OnServerList = func([]ResponseServerList, uint32) {}
	}
	if c.OnServerJoin == nil {
		c.OnServerJoin = func(s string) {}
	}
	if c.OnClientJoin == nil {
		c.OnClientJoin = func(s string) {}
	}
	if c.OnError == nil {
		c.OnError = func(u uint8) {}
	}
	addr, port := resolveMasterTarget(os.Getenv("KAIJU_MASTER_ADDR"))
	err := c.client.Connect(updater, addr, port)
	if err != nil {
		slog.Error("failed to setup connection for master server", "address", addr, "port", port)
	} else {
		c.updater = updater
		debug.Log("Successfully bound master server client")
	}
	return err
}

func (c *MasterServerClient) Disconnect(updater *engine.Updater) {
	debug.Log("Disconnecting the master server client")
	if c.updater != nil {
		c.updater.RemoveUpdate(&c.updateId)
		c.updater = nil
	}
	c.client.Close(updater)
	c.heartbeat.Lock()
	c.isServer, c.pingTime = false, 0
	c.heartbeat.Unlock()
}

// RegisterServer lists a session using the port on which it accepts players.
func (c *MasterServerClient) RegisterServer(game, name string, gamePort, maxPlayers, currentPlayers uint16) error {
	debug.Log("Registering server with master server")
	req := Request{
		Type:           RequestTypeRegisterServer,
		Port:           gamePort,
		MaxPlayers:     maxPlayers,
		CurrentPlayers: currentPlayers,
	}
	copy(req.Game[:], game)
	copy(req.Name[:], name)
	c.heartbeat.Lock()
	c.isServer = true
	c.pingTime = pingIntervalSeconds
	c.gamePort = gamePort
	c.playerCount = currentPlayers
	c.heartbeat.Unlock()
	return c.sendRequest(req)
}

// SetPlayerCount updates the count included in subsequent heartbeats.
func (c *MasterServerClient) SetPlayerCount(n uint16) {
	c.heartbeat.Lock()
	c.playerCount = n
	c.heartbeat.Unlock()
}

// UnregisterServer stops heartbeats and requests removal of the listing.
func (c *MasterServerClient) UnregisterServer() {
	c.heartbeat.Lock()
	c.isServer = false
	c.heartbeat.Unlock()
	c.sendRequest(Request{Type: RequestTypeUnregisterServer})
}

func (c *MasterServerClient) nextPing(dt float64) (Request, bool) {
	c.heartbeat.Lock()
	defer c.heartbeat.Unlock()
	if !c.isServer {
		return Request{}, false
	}
	c.pingTime -= dt
	if c.pingTime >= 0 {
		return Request{}, false
	}
	c.pingTime = pingIntervalSeconds
	return Request{Type: RequestTypePing, CurrentPlayers: c.playerCount, Port: c.gamePort}, true
}

func (c *MasterServerClient) ListServers(game string) error {
	req := Request{Type: RequestTypeServerList}
	copy(req.Game[:], game)
	return c.sendRequest(req)
}

func (c *MasterServerClient) JoinServer(id uint64) error {
	return c.sendRequest(Request{Type: RequestTypeJoinServer, ServerId: id})
}

// Poll advances the heartbeat timer in seconds and dispatches queued
// responses for a client started with ConnectManual.
func (c *MasterServerClient) Poll(dt float64) { c.update(dt) }

func (c *MasterServerClient) update(deltaTime float64) {
	if ping, ok := c.nextPing(deltaTime); ok {
		c.sendRequest(ping)
	}
	messages := c.client.ServerMessageQueue.Flush()
	for i := range messages {
		c.processMessage(messages[i])
	}
}

func (c *MasterServerClient) processMessage(msg network.ClientMessage) {
	buff := msg.Message()
	if len(buff) != responseSize {
		return
	}
	res := DeserializeResponse(buff)
	switch res.Type {
	case ResponseTypeConfirmRegister:
		debug.Log("<- Confirm register")
	case ResponseTypeServerList:
		debug.Log("<- Server list")
		c.OnServerList(res.List[:], res.TotalList)
	case ResponseTypeJoinServerInfo:
		debug.Log("<- Join server")
		c.OnServerJoin(klib.ByteArrayToString(res.Address[:]))
	case ResponseTypeClientJoinInfo:
		debug.Log("<- Client join")
		c.OnClientJoin(klib.ByteArrayToString(res.Address[:]))
	case ResponseTypeError:
		debug.Log("<- Error", "error", res.Error)
		c.OnError(res.Error)
	}
}

func (c *MasterServerClient) sendRequest(req Request) error {
	switch req.Type {
	case RequestTypeRegisterServer:
		debug.Log("-> Register")
	case RequestTypeUnregisterServer:
		debug.Log("-> Unregister")
	case RequestTypePing:
		debug.Log("-> Ping")
	case RequestTypeServerList:
		debug.Log("-> Server list")
	case RequestTypeJoinServer:
		debug.Log("-> Connect to server")
	}
	buff := [requestSize]byte{}
	req.Serialize(buff[:])
	err := c.client.SendMessageReliable(buff[:])
	if err != nil {
		slog.Error("failed to send the message to the master server", "error", err)
	}
	return err
}
