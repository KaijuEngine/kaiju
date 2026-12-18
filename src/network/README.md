# Kaiju UDP networking

Start a server with `NewServerUDP` and `Serve`, or a client with
`NewClientUDP` and `Connect`. Pass an engine updater and keep it running
for reliable retries. Port zero asks the OS to select a server port.
Read it from `server.LocalAddr().Port` after `Serve` succeeds. Call `Close`
when finished.

Each direction has an independent reliable stream per peer. Reliable
messages are delivered in order. Unreliable messages can arrive between
them. Both send methods accept at most `MaxMessageSize` bytes (1,002 bytes
in a 1,024-byte datagram). Split larger transfers in the calling code.
Drain `ClientMessageQueue` on the server and `ServerMessageQueue` on the
client with `Flush()`. Process the results before the next flush, which
reuses the buffer. Use `ClientMessage.Reliable()` to identify the channel.
Call `RemoveClient` when a peer leaves to discard its pending retries.

## Server discovery

Upgrade hosts, clients and the master server together. Requests now encode
the selected server ID and game port, and list entries include the port.
The previous message format is incompatible.

The registration call now takes a listening port before the player counts.

```go
err := client.RegisterServer(game, name, gamePort, maxPlayers, currentPlayers)
```

Use the port players can reach. The master combines it with the IP it
observes and returns a `host:port` endpoint to `OnServerJoin`. Use
`net.SplitHostPort` to handle both IPv4 and IPv6. Call `SetPlayerCount`
when the count changes and `UnregisterServer` when the session ends.

The master client defaults to `localhost:15973`. Set `KAIJU_MASTER_ADDR`
to a host or `host:port` before connecting to override it. `Connect` runs
heartbeats and callbacks through the updater. To dispatch callbacks on a
specific thread, use `ConnectManual` and call `Poll(deltaSeconds)` there.
The updater still runs transport retries in manual mode.

## Testing packet loss

Set `KAIJU_NET_DROP_PCT` before connecting or listening to discard a
percentage of incoming datagrams, including acknowledgments. The default
is zero. An integer `KAIJU_NET_DROP_SEED` repeats the random sequence for
each reader. Actual packet arrival order can vary. `DroppedPackets()`
counts simulated drops since the last start.

Run `go test -count=1 ./network/...` from `src` for the unit and loopback
tests. Use `go test -race -count=1 ./network/...` to check concurrent access.
