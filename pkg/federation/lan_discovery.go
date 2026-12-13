package federation

import (
	"context"
	"encoding/json"
	"net"
	"sync"
	"time"
)

const DefaultMulticastAddr = "239.255.77.77:7778"

type PeerBeacon struct {
	NodeID       string `json:"node_id"`
	HTTPAddr     string `json:"http_addr"`
	MLKEMPubHex  string `json:"mlkem_pub_hex"`
	TimestampUTC int64  `json:"timestamp_utc"`
}

// LANDiscovery provides zero-config UDP multicast peer discovery for LAN WAL quorum formation.
type LANDiscovery struct {
	mu    sync.RWMutex
	Self  PeerBeacon
	Peers map[string]PeerBeacon
}

func NewLANDiscovery(nodeID, httpAddr, mlkemPubHex string) *LANDiscovery {
	return &LANDiscovery{
		Self: PeerBeacon{
			NodeID:      nodeID,
			HTTPAddr:    httpAddr,
			MLKEMPubHex: mlkemPubHex,
		},
		Peers: make(map[string]PeerBeacon),
	}
}

func (d *LANDiscovery) RecordBeacon(b PeerBeacon) {
	if b.NodeID == "" || b.NodeID == d.Self.NodeID {
		return
	}
	b.TimestampUTC = time.Now().UTC().Unix()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Peers[b.NodeID] = b
}

func (d *LANDiscovery) ActivePeers() []PeerBeacon {
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make([]PeerBeacon, 0, len(d.Peers))
	for _, p := range d.Peers {
		out = append(out, p)
	}
	return out
}

// BroadcastOnce sends a single UDP multicast presence packet on the LAN.
func (d *LANDiscovery) BroadcastOnce(mcastAddr string) error {
	if mcastAddr == "" {
		mcastAddr = DefaultMulticastAddr
	}
	addr, err := net.ResolveUDPAddr("udp4", mcastAddr)
	if err != nil {
		return err
	}
	conn, err := net.DialUDP("udp4", nil, addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	b := d.Self
	b.TimestampUTC = time.Now().UTC().Unix()
	raw, _ := json.Marshal(b)
	_, err = conn.Write(raw)
	return err
}

// ListenBackground listens for peer UDP multicast beacons until ctx is canceled.
func (d *LANDiscovery) ListenBackground(ctx context.Context, mcastAddr string) error {
	if mcastAddr == "" {
		mcastAddr = DefaultMulticastAddr
	}
	addr, err := net.ResolveUDPAddr("udp4", mcastAddr)
	if err != nil {
		return err
	}
	conn, err := net.ListenMulticastUDP("udp4", nil, addr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, _, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			var b PeerBeacon
			if json.Unmarshal(buf[:n], &b) == nil {
				d.RecordBeacon(b)
			}
		}
	}()
	return nil
}
