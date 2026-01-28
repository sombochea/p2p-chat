# P2P Communication Without Public IP

A peer-to-peer communication in Go using libp2p, which work **without requiring a public IP address**.

## How It Works Without Public IP

### Key Technologies:

1. **NAT Traversal (UPnP/NAT-PMP)**: Automatically configures your router to forward ports
2. **Hole Punching**: Establishes direct connections through NAT by coordinating timing
3. **Relay Nodes**: Uses intermediate nodes when direct connection isn't possible
4. **DHT (Distributed Hash Table)**: For peer discovery without central servers
5. **Bootstrap Nodes**: Public IPFS nodes help you connect to the network

### Connection Flow:

```
Private Peer A (192.168.1.10)
       ↓
   NAT Router
       ↓
Bootstrap/Relay Nodes (Public)
       ↑
   NAT Router
       ↑
Private Peer B (10.0.0.5)
```

## Examples

1. **simple_p2p.go** - Basic P2P chat (manual peer connection)
2. **p2p_chat.go** - Advanced P2P chat with automatic peer discovery via DHT

## Usage

### Simple P2P (Manual Connection)

**Terminal 1 - Start first peer:**

```bash
go run simple_p2p.go 4001
```

This will print something like:

```
=== Node Info ===
Peer ID: 12D3KooWABC123...
Addresses:
  /ip4/127.0.0.1/tcp/4001/p2p/12D3KooWABC123...
  /ip4/192.168.1.10/tcp/4001/p2p/12D3KooWABC123...
```

**Terminal 2 - Start second peer and connect:**

```bash
go run simple_p2p.go 4002

# In the prompt, connect to peer 1:
> /connect /ip4/127.0.0.1/tcp/4001/p2p/12D3KooWABC123...
```

**Send messages:**

```bash
> Hello from peer 2!
```

### Advanced P2P (Automatic Discovery)

**Terminal 1:**

```bash
go run p2p_chat.go 4001
```

**Terminal 2:**

```bash
go run p2p_chat.go 4002
```

The peers will automatically:

1. Connect to IPFS bootstrap nodes
2. Advertise themselves on the DHT
3. Discover each other via the rendezvous point
4. Establish direct connections (or use relay if needed)

**Commands:**

- `/peers` - List connected peers
- `/connect <multiaddr>` - Manually connect to a peer
- `/quit` - Exit
- Any other text - Broadcast to all peers

## NAT Traversal Techniques Explained

### 1. UPnP/NAT-PMP

```go
libp2p.NATPortMap()
```

Automatically asks your router to forward a port to your local IP.

### 2. Hole Punching

```go
libp2p.EnableHolePunching()
```

Both peers send packets simultaneously to "punch" through their NATs.

### 3. Circuit Relay

```go
libp2p.EnableRelay()
libp2p.EnableAutoRelayWithStaticRelays()
```

Uses a third peer as a relay when direct connection fails.

### 4. DHT for Discovery

```go
dht.New(ctx, h, dht.Mode(dht.ModeAutoServer))
```

Distributed peer discovery without central server.

## Testing Behind NAT

To test with real NAT:

1. Run one peer on your local machine
2. Run another on a different network (phone hotspot, VPS, friend's network)
3. They should discover each other via DHT and establish connection

## Network Types and Solutions

| NAT Type        | Direct Connection | Relay Needed | Hole Punching |
| --------------- | ----------------- | ------------ | ------------- |
| Full Cone       | ✅ Yes            | ❌ No        | ✅ Works      |
| Restricted      | ✅ Yes            | ❌ No        | ✅ Works      |
| Port Restricted | ⚠️ Maybe          | ⚠️ Maybe     | ✅ Works      |
| Symmetric       | ❌ No             | ✅ Yes       | ⚠️ Difficult  |

## Architecture Benefits

✅ **No central server required**  
✅ **Works behind NAT/firewalls**  
✅ **Resilient to network changes**  
✅ **Decentralized peer discovery**  
✅ **Automatic failover to relay**  
✅ **End-to-end encrypted by default**

## Troubleshooting

**Peers not discovering each other:**

- Ensure both can connect to bootstrap nodes
- Check firewall isn't blocking all UDP/TCP
- Try manual connection with `/connect` command

**Connection failures:**

- Some corporate/mobile networks block P2P
- Symmetric NAT requires relay nodes
- Enable more verbose logging: `GOLOG_LOG_LEVEL=debug`

**Relay needed:**

```go
// Add public relay nodes
relays := []peer.AddrInfo{
    // Add relay addresses here
}
libp2p.EnableAutoRelayWithStaticRelays(relays)
```

## Advanced Features

The full `p2p_chat.go` includes:

- Automatic peer discovery via DHT
- Connection to IPFS bootstrap nodes
- Connection management
- Graceful degradation to relay
- IPv4 and IPv6 support

## Further Reading

- [libp2p documentation](https://docs.libp2p.io/)
- [NAT traversal techniques](https://docs.libp2p.io/concepts/nat/)
- [IPFS DHT](https://docs.ipfs.tech/concepts/dht/)

### Contributors

- Sambo Chea <sombochea100@gmail.com>
