package main

import (
	"bufio"
	"context"
	"fmt"
	"os"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/multiformats/go-multiaddr"
)

const protocolID = "/simple-chat/1.0.0"

// SimpleP2PNode represents a simple P2P node
type SimpleP2PNode struct {
	host host.Host
	ctx  context.Context
}

// NewSimpleP2PNode creates a new simple P2P node
func NewSimpleP2PNode(ctx context.Context, port int) (*SimpleP2PNode, error) {
	// Create libp2p host with minimal configuration
	h, err := libp2p.New(
		libp2p.ListenAddrStrings(fmt.Sprintf("/ip4/0.0.0.0/tcp/%d", port)),
		libp2p.NATPortMap(),         // Enable NAT traversal
		libp2p.EnableRelay(),        // Enable relay support
		libp2p.EnableHolePunching(), // Enable hole punching
	)
	if err != nil {
		return nil, err
	}

	node := &SimpleP2PNode{
		host: h,
		ctx:  ctx,
	}

	// Set handler for incoming messages
	h.SetStreamHandler(protocol.ID(protocolID), node.handleStream)

	// Print connection info
	fmt.Printf("\n=== Node Info ===\n")
	fmt.Printf("Peer ID: %s\n", h.ID())
	fmt.Printf("Addresses:\n")
	for _, addr := range h.Addrs() {
		fmt.Printf("  %s/p2p/%s\n", addr, h.ID())
	}
	fmt.Println()

	return node, nil
}

// handleStream handles incoming streams
func (n *SimpleP2PNode) handleStream(s network.Stream) {
	defer s.Close()

	// Read message
	buf := bufio.NewReader(s)
	msg, err := buf.ReadString('\n')
	if err != nil {
		fmt.Printf("Error reading: %v\n", err)
		return
	}

	fmt.Printf("\n[%s]: %s", s.Conn().RemotePeer().ShortString(), msg)
	fmt.Print("> ")
}

// Connect connects to a peer using their multiaddress
func (n *SimpleP2PNode) Connect(peerAddr string) error {
	maddr, err := multiaddr.NewMultiaddr(peerAddr)
	if err != nil {
		return err
	}

	peerInfo, err := peer.AddrInfoFromP2pAddr(maddr)
	if err != nil {
		return err
	}

	if err := n.host.Connect(n.ctx, *peerInfo); err != nil {
		return err
	}

	fmt.Printf("Connected to: %s\n", peerInfo.ID.ShortString())
	return nil
}

// SendMessage sends a message to a peer
func (n *SimpleP2PNode) SendMessage(peerID peer.ID, message string) error {
	s, err := n.host.NewStream(n.ctx, peerID, protocol.ID(protocolID))
	if err != nil {
		return err
	}
	defer s.Close()

	_, err = s.Write([]byte(message + "\n"))
	return err
}

// Broadcast sends a message to all connected peers
func (n *SimpleP2PNode) Broadcast(message string) {
	for _, peerID := range n.host.Network().Peers() {
		if err := n.SendMessage(peerID, message); err != nil {
			fmt.Printf("Failed to send to %s: %v\n", peerID.ShortString(), err)
		}
	}
}

// ListPeers lists all connected peers
func (n *SimpleP2PNode) ListPeers() {
	peers := n.host.Network().Peers()
	fmt.Printf("\nConnected peers: %d\n", len(peers))
	for i, p := range peers {
		fmt.Printf("  %d. %s\n", i+1, p.ShortString())
	}
}

func main() {
	ctx := context.Background()

	// Get port from command line (default: random)
	port := 0
	if len(os.Args) > 1 {
		fmt.Sscanf(os.Args[1], "%d", &port)
	}

	// Create node
	node, err := NewSimpleP2PNode(ctx, port)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Commands:")
	fmt.Println("  /connect <multiaddr> - Connect to peer")
	fmt.Println("  /peers              - List peers")
	fmt.Println("  /quit               - Exit")
	fmt.Println("  <message>           - Broadcast to all\n")

	// Read user input
	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}

		input := scanner.Text()
		switch {
		case input == "/quit":
			return
		case input == "/peers":
			node.ListPeers()
		case len(input) > 9 && input[:9] == "/connect ":
			if err := node.Connect(input[9:]); err != nil {
				fmt.Printf("Error: %v\n", err)
			}
		default:
			node.Broadcast(input)
		}
	}
}
