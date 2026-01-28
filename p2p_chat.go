package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/libp2p/go-libp2p"
	dht "github.com/libp2p/go-libp2p-kad-dht"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	drouting "github.com/libp2p/go-libp2p/p2p/discovery/routing"
	dutil "github.com/libp2p/go-libp2p/p2p/discovery/util"
	"github.com/libp2p/go-libp2p/p2p/net/connmgr"
	"github.com/multiformats/go-multiaddr"
)

const (
	protocolID = "/chat/1.0.0"
	rendezvous = "p2p-chat-example"
)

type P2PChat struct {
	host      host.Host
	dht       *dht.IpfsDHT
	ctx       context.Context
	discovery *drouting.RoutingDiscovery
	mu        sync.Mutex
}

// NewP2PChat creates a new P2P chat node with NAT traversal capabilities
func NewP2PChat(ctx context.Context, port int) (*P2PChat, error) {
	// Connection manager to manage peer connections
	connMgr, err := connmgr.NewConnManager(
		100, // Low water mark
		400, // High water mark
		connmgr.WithGracePeriod(0),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection manager: %w", err)
	}

	// Create a libp2p host with NAT traversal enabled
	h, err := libp2p.New(
		// Listen on all interfaces on the specified port
		libp2p.ListenAddrStrings(
			fmt.Sprintf("/ip4/0.0.0.0/tcp/%d", port),
			fmt.Sprintf("/ip6/::/tcp/%d", port),
		),
		// Enable NAT port mapping (UPnP, NAT-PMP)
		libp2p.NATPortMap(),
		// Enable relay (both as client and server)
		libp2p.EnableRelay(),
		// Enable auto relay to use relay nodes when direct connection fails
		libp2p.EnableAutoRelayWithStaticRelays([]peer.AddrInfo{}),
		// Enable hole punching for NAT traversal
		libp2p.EnableHolePunching(),
		// Connection manager
		libp2p.ConnectionManager(connMgr),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create libp2p host: %w", err)
	}

	// Print host information
	fmt.Printf("Host created. Peer ID: %s\n", h.ID())
	fmt.Println("Listening addresses:")
	for _, addr := range h.Addrs() {
		fmt.Printf("  %s/p2p/%s\n", addr, h.ID())
	}

	// Create a DHT for peer discovery
	kdht, err := dht.New(ctx, h, dht.Mode(dht.ModeAutoServer))
	if err != nil {
		return nil, fmt.Errorf("failed to create DHT: %w", err)
	}

	// Bootstrap the DHT
	if err = kdht.Bootstrap(ctx); err != nil {
		return nil, fmt.Errorf("failed to bootstrap DHT: %w", err)
	}

	// Connect to bootstrap nodes (IPFS public bootstrap nodes)
	bootstrapPeers := dht.DefaultBootstrapPeers
	var wg sync.WaitGroup
	for _, peerAddr := range bootstrapPeers {
		peerinfo, err := peer.AddrInfoFromP2pAddr(peerAddr)
		if err != nil {
			continue
		}
		wg.Add(1)
		go func(pi peer.AddrInfo) {
			defer wg.Done()
			if err := h.Connect(ctx, pi); err != nil {
				fmt.Printf("Warning: failed to connect to bootstrap node: %v\n", err)
			} else {
				fmt.Printf("Connected to bootstrap node: %s\n", pi.ID)
			}
		}(*peerinfo)
	}
	wg.Wait()

	// Create routing discovery
	routingDiscovery := drouting.NewRoutingDiscovery(kdht)

	chat := &P2PChat{
		host:      h,
		dht:       kdht,
		ctx:       ctx,
		discovery: routingDiscovery,
	}

	// Set stream handler for incoming messages
	h.SetStreamHandler(protocol.ID(protocolID), chat.handleStream)

	return chat, nil
}

// handleStream handles incoming streams from other peers
func (p *P2PChat) handleStream(s network.Stream) {
	defer s.Close()

	// Read from stream
	buf := bufio.NewReader(s)
	str, err := buf.ReadString('\n')
	if err != nil {
		fmt.Printf("Error reading from stream: %v\n", err)
		return
	}

	remotePeer := s.Conn().RemotePeer()
	fmt.Printf("\n[%s]: %s", remotePeer.ShortString(), str)
	fmt.Print("> ")
}

// DiscoverPeers finds peers using the rendezvous point
func (p *P2PChat) DiscoverPeers() error {
	fmt.Println("Announcing ourselves...")
	dutil.Advertise(p.ctx, p.discovery, rendezvous)

	fmt.Println("Searching for peers...")
	peerChan, err := p.discovery.FindPeers(p.ctx, rendezvous)
	if err != nil {
		return fmt.Errorf("failed to find peers: %w", err)
	}

	go func() {
		for peer := range peerChan {
			if peer.ID == p.host.ID() {
				continue // Skip self
			}

			// Check if already connected
			if p.host.Network().Connectedness(peer.ID) == network.Connected {
				continue
			}

			fmt.Printf("Found peer: %s, connecting...\n", peer.ID.ShortString())

			if err := p.host.Connect(p.ctx, peer); err != nil {
				fmt.Printf("Failed to connect to %s: %v\n", peer.ID.ShortString(), err)
			} else {
				fmt.Printf("Connected to peer: %s\n", peer.ID.ShortString())
			}
		}
	}()

	return nil
}

// SendMessage sends a message to a specific peer
func (p *P2PChat) SendMessage(peerID peer.ID, message string) error {
	s, err := p.host.NewStream(p.ctx, peerID, protocol.ID(protocolID))
	if err != nil {
		return fmt.Errorf("failed to open stream: %w", err)
	}
	defer s.Close()

	_, err = s.Write([]byte(message + "\n"))
	if err != nil {
		return fmt.Errorf("failed to write to stream: %w", err)
	}

	return nil
}

// BroadcastMessage sends a message to all connected peers
func (p *P2PChat) BroadcastMessage(message string) {
	peers := p.host.Network().Peers()
	fmt.Printf("Broadcasting to %d peers...\n", len(peers))

	for _, peerID := range peers {
		if err := p.SendMessage(peerID, message); err != nil {
			fmt.Printf("Failed to send to %s: %v\n", peerID.ShortString(), err)
		}
	}
}

// ConnectToPeer connects to a peer using their multiaddr
func (p *P2PChat) ConnectToPeer(addr string) error {
	maddr, err := multiaddr.NewMultiaddr(addr)
	if err != nil {
		return fmt.Errorf("invalid multiaddr: %w", err)
	}

	peerInfo, err := peer.AddrInfoFromP2pAddr(maddr)
	if err != nil {
		return fmt.Errorf("failed to get peer info: %w", err)
	}

	if err := p.host.Connect(p.ctx, *peerInfo); err != nil {
		return fmt.Errorf("failed to connect: %w", err)
	}

	fmt.Printf("Connected to peer: %s\n", peerInfo.ID.ShortString())
	return nil
}

// ListPeers lists all connected peers
func (p *P2PChat) ListPeers() {
	peers := p.host.Network().Peers()
	fmt.Printf("\nConnected peers (%d):\n", len(peers))
	for i, peerID := range peers {
		fmt.Printf("  %d. %s\n", i+1, peerID.ShortString())
	}
	fmt.Println()
}

func main() {
	ctx := context.Background()

	// Get port from args or use default
	port := 0
	if len(os.Args) > 1 {
		fmt.Sscanf(os.Args[1], "%d", &port)
	}
	if port == 0 {
		port = 0 // Random port
	}

	// Create P2P chat
	chat, err := NewP2PChat(ctx, port)
	if err != nil {
		fmt.Printf("Error creating P2P chat: %v\n", err)
		os.Exit(1)
	}

	// Start peer discovery
	if err := chat.DiscoverPeers(); err != nil {
		fmt.Printf("Error discovering peers: %v\n", err)
		os.Exit(1)
	}

	// Interactive CLI
	fmt.Println("\n=== P2P Chat ===")
	fmt.Println("Commands:")
	fmt.Println("  /connect <multiaddr> - Connect to a peer")
	fmt.Println("  /peers               - List connected peers")
	fmt.Println("  /quit                - Exit")
	fmt.Println("  <message>            - Broadcast message to all peers")
	fmt.Println()

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}

		input := scanner.Text()
		if input == "" {
			continue
		}

		switch {
		case input == "/quit":
			fmt.Println("Goodbye!")
			return
		case input == "/peers":
			chat.ListPeers()
		case len(input) > 9 && input[:9] == "/connect ":
			addr := input[9:]
			if err := chat.ConnectToPeer(addr); err != nil {
				fmt.Printf("Error: %v\n", err)
			}
		default:
			chat.BroadcastMessage(input)
		}
	}
}
