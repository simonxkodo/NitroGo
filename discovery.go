package main

// Device discovery compatible with NitroShare 0.3.x.
//
// Every 5 seconds each device sends a compact JSON "ping" by UDP broadcast to
// port 40816 on every IPv4 interface:
//
//	{"uuid":"...","name":"...","operating_system":"osx","port":"40818","uses_tls":false}
//
// A device that has not been heard from for 30 seconds is considered gone.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"runtime"
	"sort"
	"sync"
	"syscall"
	"time"
)

const (
	defaultBroadcastPort = 40816
	defaultTransferPort  = 40818
	announceInterval     = 5 * time.Second
	peerTimeout          = 30 * time.Second
)

type ping struct {
	UUID            string  `json:"uuid"`
	Name            string  `json:"name"`
	OperatingSystem string  `json:"operating_system"`
	Port            flexInt `json:"port"`
	UsesTLS         bool    `json:"uses_tls"`
}

type outgoingPing struct {
	UUID            string `json:"uuid"`
	Name            string `json:"name"`
	OperatingSystem string `json:"operating_system"`
	Port            string `json:"port"`
	UsesTLS         bool   `json:"uses_tls"`
}

type Peer struct {
	UUID     string
	Name     string
	OS       string
	Addr     net.IP
	Port     int
	UsesTLS  bool
	LastSeen time.Time
}

func (p Peer) Endpoint() string {
	return net.JoinHostPort(p.Addr.String(), fmt.Sprint(p.Port))
}

func osName() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "darwin":
		return "osx"
	case "linux":
		return "linux"
	case "android":
		return "android"
	}
	return "unknown"
}

type Discovery struct {
	self          Identity
	transferPort  int
	broadcastPort int
	conn          *net.UDPConn

	mu    sync.Mutex
	peers map[string]Peer
}

// NewDiscovery binds the broadcast port. If it is already taken (for example
// by NitroShare itself running on the same machine) it falls back to a random
// port: pings can still be sent, but no peers will be seen.
func NewDiscovery(self Identity, transferPort, broadcastPort int) (*Discovery, error) {
	d := &Discovery{self: self, transferPort: transferPort, broadcastPort: broadcastPort, peers: map[string]Peer{}}
	conn, err := listenShared(broadcastPort)
	if err != nil {
		log.Printf("warning: cannot listen on UDP port %d (%v); peers will not be discovered", broadcastPort, err)
		conn, err = net.ListenUDP("udp4", &net.UDPAddr{})
		if err != nil {
			return nil, err
		}
	} else {
		go d.listen()
	}
	d.conn = conn
	return d, nil
}

func listenShared(port int) (*net.UDPConn, error) {
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var serr error
		if err := c.Control(func(fd uintptr) { serr = setReuseAddr(fd) }); err != nil {
			return err
		}
		return serr
	}}
	pc, err := lc.ListenPacket(context.Background(), "udp4", fmt.Sprintf(":%d", port))
	if err != nil {
		return nil, err
	}
	return pc.(*net.UDPConn), nil
}

func (d *Discovery) Close() error { return d.conn.Close() }

// Announce sends pings until stop is closed.
func (d *Discovery) Announce(stop <-chan struct{}) {
	t := time.NewTicker(announceInterval)
	defer t.Stop()
	for {
		d.sendPing()
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

func (d *Discovery) sendPing() {
	data, _ := json.Marshal(outgoingPing{
		UUID:            d.self.UUID,
		Name:            d.self.Name,
		OperatingSystem: osName(),
		Port:            itoa(int64(d.transferPort)),
	})
	for _, b := range broadcastAddrs() {
		_, _ = d.conn.WriteToUDP(data, &net.UDPAddr{IP: b, Port: d.broadcastPort})
	}
}

// Probe sends a ping straight to one address. Useful when broadcast is
// blocked but the other side's IP is known.
func (d *Discovery) Probe(ip net.IP) {
	data, _ := json.Marshal(outgoingPing{
		UUID: d.self.UUID, Name: d.self.Name, OperatingSystem: osName(),
		Port: itoa(int64(d.transferPort)),
	})
	_, _ = d.conn.WriteToUDP(data, &net.UDPAddr{IP: ip, Port: d.broadcastPort})
}

func (d *Discovery) listen() {
	buf := make([]byte, 64*1024)
	for {
		n, from, err := d.conn.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		var p ping
		if json.Unmarshal(buf[:n], &p) != nil || p.UUID == "" || p.UUID == d.self.UUID {
			continue
		}
		if p.Port <= 0 || p.Port >= 65536 {
			continue
		}
		d.mu.Lock()
		d.peers[p.UUID] = Peer{
			UUID: p.UUID, Name: p.Name, OS: p.OperatingSystem,
			Addr: from.IP, Port: int(p.Port), UsesTLS: p.UsesTLS,
			LastSeen: time.Now(),
		}
		d.mu.Unlock()
	}
}

// Peers returns the devices heard from in the last 30 seconds, by name.
func (d *Discovery) Peers() []Peer {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []Peer
	for id, p := range d.peers {
		if time.Since(p.LastSeen) > peerTimeout {
			delete(d.peers, id)
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// broadcastAddrs lists the IPv4 broadcast address of every interface that is
// up, plus the limited broadcast address as a fallback.
func broadcastAddrs() []net.IP {
	seen := map[string]bool{}
	var out []net.IP
	add := func(ip net.IP) {
		if !seen[ip.String()] {
			seen[ip.String()] = true
			out = append(out, ip)
		}
	}
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagBroadcast == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipn.IP.To4()
			if ip4 == nil || len(ipn.Mask) != net.IPv4len {
				continue
			}
			b := make(net.IP, 4)
			for i := range b {
				b[i] = ip4[i] | ^ipn.Mask[i]
			}
			add(b)
		}
	}
	add(net.IPv4bcast)
	return out
}
