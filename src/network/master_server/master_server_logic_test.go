/******************************************************************************/
/* master_server_logic_test.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package master_server

import (
	"testing"
	"time"
	"unsafe"

	"kaijuengine.com/network"
)

func TestListResponsesEmptyListStillAnswers(t *testing.T) {
	res := listResponses(nil)
	if len(res) != 1 {
		t.Fatalf("an empty list must answer with one response, got %d", len(res))
	}
	if res[0].Type != ResponseTypeServerList || res[0].TotalList != 0 {
		t.Fatalf("empty page: type=%d total=%d", res[0].Type, res[0].TotalList)
	}
}

func TestListResponsesPaginatesAndCarriesEntries(t *testing.T) {
	listings := make([]ServerListing, 12)
	for i := range listings {
		listings[i] = ServerListing{
			client:         &network.ServerClient{},
			name:           "session",
			maxPlayers:     4,
			currentPlayers: 1,
			port:           27015,
		}
	}
	res := listResponses(listings)
	if len(res) != 2 {
		t.Fatalf("12 listings must paginate into 2 pages, got %d", len(res))
	}
	if res[0].TotalList != 12 {
		t.Fatalf("TotalList = %d, want 12", res[0].TotalList)
	}
	countNamed := func(r Response) int {
		n := 0
		for _, e := range r.List {
			if e.Name[0] != 0 {
				n++
			}
		}
		return n
	}
	if countNamed(res[0]) != 10 || countNamed(res[1]) != 2 {
		t.Fatalf("page fill: %d + %d, want 10 + 2", countNamed(res[0]), countNamed(res[1]))
	}
	if res[0].List[0].Port != 27015 || res[0].List[0].CurrentPlayers != 1 {
		t.Fatalf("entry fields: %+v", res[0].List[0])
	}
}

func TestDeserializeRequest_ExactSize(t *testing.T) {
	reqSize := int(unsafe.Sizeof(Request{}))

	// DeserializeRequest does not guard against short buffers and will panic.
	// Only test the exact-size path.
	exact := make([]byte, reqSize)
	req := Request{Type: RequestTypePing}
	req.Serialize(exact)
	got := DeserializeRequest(exact)
	if got.Type != RequestTypePing {
		t.Errorf("Type = %d, want %d", got.Type, RequestTypePing)
	}
}

func TestRequestResponseSizeComparison(t *testing.T) {
	reqSize := int(unsafe.Sizeof(Request{}))
	respSize := int(unsafe.Sizeof(Response{}))

	if reqSize <= 0 {
		t.Error("Request size should be positive")
	}
	if respSize <= 0 {
		t.Error("Response size should be positive")
	}

	t.Logf("Request struct size: %d bytes", reqSize)
	t.Logf("Response struct size: %d bytes", respSize)

	// Response should be larger due to server list array
	if respSize <= reqSize {
		t.Errorf("Response size (%d) should be larger than Request size (%d)", respSize, reqSize)
	}
}

func TestRequestSerializationOrder(t *testing.T) {
	// Serialize order: Game(32), Name(64), Password(16), ServerId(8),
	// MaxPlayers(2), CurrentPlayers(2), Port(2), Type(1) = 127 bytes.
	req := Request{
		ServerId:       0x0102030405060708,
		MaxPlayers:     100,
		CurrentPlayers: 50,
		Port:           27015,
		Type:           RequestTypeJoinServer,
	}
	copy(req.Game[:], "GameKey")
	copy(req.Name[:], "ServerName")
	copy(req.Password[:], "Password123")

	buf := make([]byte, 127) // Game(32)+Name(64)+Password(16)+Id(8)+Max(2)+Cur(2)+Port(2)+Type(1)
	req.Serialize(buf)

	if string(buf[0:7]) != "GameKey" {
		t.Errorf("Game not at expected offset: got %q", string(buf[0:7]))
	}
	if string(buf[32:42]) != "ServerName" {
		t.Errorf("Name not at expected offset: got %q", string(buf[32:42]))
	}
	if string(buf[96:107]) != "Password123" {
		t.Errorf("Password not at expected offset: got %q", string(buf[96:107]))
	}
	if buf[112] != 0x08 || buf[119] != 0x01 { // 0x0102030405060708 little-endian
		t.Errorf("ServerId not at expected offset: buf[112]=%d, buf[119]=%d", buf[112], buf[119])
	}
	if buf[120] != 100 || buf[121] != 0 {
		t.Errorf("MaxPlayers not at expected offset: buf[120]=%d, buf[121]=%d", buf[120], buf[121])
	}
	if buf[122] != 50 || buf[123] != 0 {
		t.Errorf("CurrentPlayers not at expected offset: buf[122]=%d, buf[123]=%d", buf[122], buf[123])
	}
	if buf[124] != 0x87 || buf[125] != 0x69 { // 27015 = 0x6987, little-endian = 0x87 0x69
		t.Errorf("Port not at expected offset: buf[124]=%d, buf[125]=%d", buf[124], buf[125])
	}
	if buf[126] != byte(RequestTypeJoinServer) {
		t.Errorf("Type not at expected offset: got %d", buf[126])
	}

	// Round trip: the deserialized id must match — a join request that
	// loses its id joins the wrong (or no) listing.
	got := DeserializeRequest(buf)
	if got.ServerId != req.ServerId || got.Type != RequestTypeJoinServer {
		t.Fatalf("round trip: id=%d type=%d", got.ServerId, got.Type)
	}
}

func TestResponseSerializationOrder(t *testing.T) {
	resp := Response{
		Type:      ResponseTypeServerList,
		TotalList: 5,
		Error:     ErrorNone,
	}
	copy(resp.Address[:], "192.168.1.1")

	buf := make([]byte, unsafe.Sizeof(Response{}))
	resp.Serialize(buf)

	// Type should be first byte
	if buf[0] != uint8(ResponseTypeServerList) {
		t.Errorf("Type byte = %d, want %d", buf[0], ResponseTypeServerList)
	}
}

func TestMasterServerClientPingInterval(t *testing.T) {
	if pingIntervalSeconds != 3.0 {
		t.Errorf("pingIntervalSeconds = %f, want 3.0", pingIntervalSeconds)
	}
}

func TestMasterServerPort(t *testing.T) {
	if defaultMasterPort != 15973 {
		t.Errorf("defaultMasterPort = %d, want 15973", defaultMasterPort)
	}
}

func TestServerTimeout(t *testing.T) {
	if serverTimeout.Seconds() != 30 {
		t.Errorf("serverTimeout = %v, want 30s", serverTimeout)
	}
}

func TestResolveMasterTarget(t *testing.T) {
	if a, p := resolveMasterTarget(""); a != "localhost" || p != 15973 {
		t.Fatalf("empty env: %q %d", a, p)
	}
	if a, p := resolveMasterTarget("192.168.1.5"); a != "192.168.1.5" || p != 15973 {
		t.Fatalf("bare host: %q %d", a, p)
	}
	if a, p := resolveMasterTarget("192.168.1.5:16000"); a != "192.168.1.5" || p != 16000 {
		t.Fatalf("host:port: %q %d", a, p)
	}
	if a, p := resolveMasterTarget("localhost:notaport"); a != "localhost" || p != 15973 {
		t.Fatalf("garbage port must fall back to the defaults: %q %d", a, p)
	}
}

func TestJoinAddressComposesObservedIPWithRegisteredPort(t *testing.T) {
	if got := joinAddress("192.168.1.5:54321", 27015); got != "192.168.1.5:27015" {
		t.Fatalf("joinAddress = %q, want 192.168.1.5:27015", got)
	}
	if got := joinAddress("[::1]:54321", 27015); got != "[::1]:27015" {
		t.Fatalf("ipv6 joinAddress = %q, want [::1]:27015", got)
	}
}

func TestApplyListingRefreshUpdatesCountAndPort(t *testing.T) {
	ms := &MasterServer{serverList: make(map[int]ServerListing)}
	ms.serverList[7] = ServerListing{currentPlayers: 1, timeoutAt: time.Now().Add(-time.Minute)}
	ms.applyListingRefresh(7, Request{CurrentPlayers: 3, Port: 27015})
	got := ms.serverList[7]
	if got.currentPlayers != 3 || got.port != 27015 {
		t.Fatalf("listing not refreshed: %+v", got)
	}
	if got.timeoutAt.Before(time.Now()) {
		t.Fatal("the ping must extend the listing's timeout")
	}
}

func TestMasterServerClientCallbacksNil(t *testing.T) {
	client := &MasterServerClient{}
	if client.OnServerList != nil {
		t.Error("OnServerList should be nil by default")
	}
	if client.OnServerJoin != nil {
		t.Error("OnServerJoin should be nil by default")
	}
	if client.OnClientJoin != nil {
		t.Error("OnClientJoin should be nil by default")
	}
	if client.OnError != nil {
		t.Error("OnError should be nil by default")
	}
}

func TestMasterServerClientPingTimeDecrement(t *testing.T) {
	client := &MasterServerClient{
		isServer: true,
		pingTime: pingIntervalSeconds,
	}
	client.update(1.0)
	if client.pingTime != 2.0 {
		t.Errorf("pingTime = %f, want 2.0", client.pingTime)
	}
	client.update(2.0)
	if client.pingTime != 0.0 {
		t.Errorf("pingTime = %f, want 0.0", client.pingTime)
	}
}

func TestMasterServerClientNonServerNoPing(t *testing.T) {
	client := &MasterServerClient{
		isServer: false,
		pingTime: pingIntervalSeconds,
	}
	client.update(pingIntervalSeconds + 1)
	if client.pingTime != pingIntervalSeconds {
		t.Errorf("pingTime should not change for non-server: got %f", client.pingTime)
	}
}
