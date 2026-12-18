/******************************************************************************/
/* master_server_constants_test.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package master_server

import "testing"

func TestConstants(t *testing.T) {
	if MaxPasswordSize != 16 {
		t.Errorf("MaxPasswordSize = %d, want 16", MaxPasswordSize)
	}
	if gameKeySize != 32 {
		t.Errorf("gameKeySize = %d, want 32", gameKeySize)
	}
	if gameNameSize != 64 {
		t.Errorf("gameNameSize = %d, want 64", gameNameSize)
	}
	if serversPerResponse != 10 {
		t.Errorf("serversPerResponse = %d, want 10", serversPerResponse)
	}
	if addressMaxLen != 64 {
		t.Errorf("addressMaxLen = %d, want 64", addressMaxLen)
	}
}

func TestErrorConstants(t *testing.T) {
	if ErrorNone != 0 {
		t.Errorf("ErrorNone = %d, want 0", ErrorNone)
	}
	if ErrorIncorrectPassword != 1 {
		t.Errorf("ErrorIncorrectPassword = %d, want 1", ErrorIncorrectPassword)
	}
	if ErrorServerDoesntExist != 2 {
		t.Errorf("ErrorServerDoesntExist = %d, want 2", ErrorServerDoesntExist)
	}
}

func TestRequestTypeConstants(t *testing.T) {
	if RequestTypeRegisterServer != 0 {
		t.Errorf("RequestTypeRegisterServer = %d, want 0", RequestTypeRegisterServer)
	}
	if RequestTypeUnregisterServer != 1 {
		t.Errorf("RequestTypeUnregisterServer = %d, want 1", RequestTypeUnregisterServer)
	}
	if RequestTypePing != 2 {
		t.Errorf("RequestTypePing = %d, want 2", RequestTypePing)
	}
	if RequestTypeServerList != 3 {
		t.Errorf("RequestTypeServerList = %d, want 3", RequestTypeServerList)
	}
	if RequestTypeJoinServer != 4 {
		t.Errorf("RequestTypeJoinServer = %d, want 4", RequestTypeJoinServer)
	}
}

func TestResponseTypeConstants(t *testing.T) {
	if ResponseTypeConfirmRegister != 0 {
		t.Errorf("ResponseTypeConfirmRegister = %d, want 0", ResponseTypeConfirmRegister)
	}
	if ResponseTypeServerList != 1 {
		t.Errorf("ResponseTypeServerList = %d, want 1", ResponseTypeServerList)
	}
	if ResponseTypeJoinServerInfo != 2 {
		t.Errorf("ResponseTypeJoinServerInfo = %d, want 2", ResponseTypeJoinServerInfo)
	}
	if ResponseTypeClientJoinInfo != 3 {
		t.Errorf("ResponseTypeClientJoinInfo = %d, want 3", ResponseTypeClientJoinInfo)
	}
	if ResponseTypeError != 4 {
		t.Errorf("ResponseTypeError = %d, want 4", ResponseTypeError)
	}
}

func TestResponseSize(t *testing.T) {
	// The packed error code follows all entries, the address and total.
	const packedSize = 1 + serversPerResponse*(gameNameSize+8+2+2+2) + addressMaxLen + 4 + 1
	var packet [responseSize]byte
	Response{Error: ErrorIncorrectPassword}.Serialize(packet[:])
	if packet[packedSize-1] != ErrorIncorrectPassword {
		t.Errorf("missing error code at byte %d", packedSize-1)
	}
	if len(packet) != 880 || len(packet[packedSize:]) != 30 {
		t.Errorf("unexpected padded response size %d", len(packet))
	}
}
