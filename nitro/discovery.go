package nitro

// Device discovery compatible with NitroShare 0.3.x.
//
// Every 5 seconds each device sends a compact JSON "ping" by UDP broadcast to
// port 40816 on every IPv4 interface:
//
//	{"uuid":"...","name":"...","operating_system":"osx","port":"40818","uses_tls":false}
//
// The same ping also goes straight to each known device. One that has not been
// heard from for two minutes is considered gone.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	DefaultBroadcastPort = 40816
	DefaultTransferPort  = 40818
	announceInterval     = 5 * time.Second
	// NitroShare uses 30 seconds, but on a mesh Wi-Fi broadcasts were seen to
	// stop for a whole minute with the devices still there.
	peerTimeout = 2 * time.Minute
	peerQuiet   = 9 * time.Second // about two pings missed: ask directly
)

type ping struct {
	UUID            string  `json:"uuid"`
	Name            string  `json:"name"`
	OperatingSystem string  `json:"operating_system"`
	Port            flexInt `json:"port"`
	UsesTLS         bool    `json:"uses_tls"`
	Direct          bool    `json:"direct"`
	Gone            bool    `json:"gone"`
}

type outgoingPing struct {
	UUID            string `json:"uuid"`
	Name            string `json:"name"`
	OperatingSystem string `json:"operating_system"`
	Port            string `json:"port"`
	UsesTLS         bool   `json:"uses_tls"`
	// Direct marks a ping sent to one address rather than broadcast (a
	// NitroGo extension; NitroShare ignores unknown fields). Whoever gets
	// one answers with a ping of its own, so that devices which broadcast
	// cannot reach (another subnet, a VPN such as Tailscale) see each
	// other. Answers are not marked, so nobody answers an answer.
	Direct bool `json:"direct,omitempty"`
	// Gone says goodbye (a NitroGo extension too): the app is closing, or a
	// phone is about to suspend it. NitroShare takes it as one more ping.
	Gone bool `json:"gone,omitempty"`
}

// replyInterval limits answers to direct pings, per sender.
const replyInterval = 4 * time.Second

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

// OSName is the operating system name used by NitroShare.
func OSName() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "darwin":
		return "osx"
	case "linux":
		return "linux"
	case "android":
		return "android"
	case "ios":
		return "ios" // not known to NitroShare, which shows it as "unknown"
	}
	return "unknown"
}

type Discovery struct {
	broadcastPort int
	// ListenErr is set when the broadcast port could not be bound: pings are
	// still sent, but other devices are not seen.
	ListenErr error

	mu           sync.Mutex
	conn         *net.UDPConn
	paused       bool // said goodbye: send nothing until Resume
	uuid, name   string
	transferPort int
	peers        map[string]Peer
	lastDirect   map[string]time.Time // by IP: last ping sent straight to it

	// Devices seen before (see known.go), by UUID; nil without Remember.
	known      map[string]knownPeer
	knownPath  string
	knownDirty bool
	knownSince time.Time // when we began looking for them
	knownAsked time.Time
	attached   func() []*net.IPNet
}

// NewDiscovery binds the broadcast port, shared with other programs (such as
// NitroShare itself) like Qt's ShareAddress. If that fails it falls back to a
// random port and records the error in ListenErr.
func NewDiscovery(uuid, name string, transferPort, broadcastPort int) (*Discovery, error) {
	d := &Discovery{uuid: uuid, name: name, transferPort: transferPort, broadcastPort: broadcastPort,
		peers: map[string]Peer{}, lastDirect: map[string]time.Time{}, attached: attachedNets}
	conn, err := listenShared(broadcastPort)
	if err != nil {
		d.ListenErr = fmt.Errorf("cannot listen on UDP port %d: %w", broadcastPort, err)
		if conn, err = net.ListenUDP("udp4", &net.UDPAddr{}); err != nil {
			return nil, err
		}
		d.conn = conn
		return d, nil
	}
	d.conn = conn
	go d.listen(conn)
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

func (d *Discovery) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.conn.Close()
}

// Pause tells the other devices that this one is no longer reachable, and
// stops the pings until Resume.
func (d *Discovery) Pause() {
	d.mu.Lock()
	if d.paused {
		d.mu.Unlock()
		return
	}
	d.paused = true
	to := broadcastAddrs()
	for _, p := range d.peers {
		to = append(to, p.Addr)
	}
	d.mu.Unlock()
	d.write(d.pingData(false, true), to...)
}

// Resume undoes Pause. It also opens the port again: iOS may have closed it
// while the app was suspended, which the app is not told.
func (d *Discovery) Resume() {
	d.mu.Lock()
	d.paused = false
	d.knownSince = time.Now()
	d.conn.Close()
	conn, err := listenShared(d.broadcastPort)
	if err == nil {
		d.conn, d.ListenErr = conn, nil
		go d.listen(conn)
	} else if c, err2 := net.ListenUDP("udp4", &net.UDPAddr{}); err2 == nil {
		d.conn, d.ListenErr = c, err // can still send
	}
	d.mu.Unlock()
	d.sendPing()
	d.pingPeers()
	d.pingKnown()
}

// write sends data to the discovery port of each address.
func (d *Discovery) write(data []byte, to ...net.IP) {
	d.mu.Lock()
	conn := d.conn
	d.mu.Unlock()
	for _, ip := range to {
		_, _ = conn.WriteToUDP(data, &net.UDPAddr{IP: ip, Port: d.broadcastPort})
	}
}

func (d *Discovery) isPaused() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.paused
}

// SetName changes the name announced from the next ping on.
func (d *Discovery) SetName(name string) {
	d.mu.Lock()
	d.name = name
	d.mu.Unlock()
}

// Announce sends pings until ctx is done.
func (d *Discovery) Announce(ctx context.Context) {
	t := time.NewTicker(announceInterval)
	defer t.Stop()
	for {
		d.sendPing()
		d.pingPeers()
		d.pingKnown()
		d.saveKnown()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (d *Discovery) pingData(direct, gone bool) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	data, _ := json.Marshal(outgoingPing{
		UUID:            d.uuid,
		Name:            d.name,
		OperatingSystem: OSName(),
		Port:            itoa(int64(d.transferPort)),
		Direct:          direct,
		Gone:            gone,
	})
	return data
}

func (d *Discovery) sendPing() {
	if !d.isPaused() {
		d.write(d.pingData(false, false), broadcastAddrs()...)
	}
}

// pingPeers also sends our ping straight to every device in the list. Wi-Fi,
// above all a mesh, can lose every broadcast for a minute, while it repeats
// what is sent to a single device until it gets through. Devices that have
// gone quiet are asked for an answer.
func (d *Discovery) pingPeers() {
	type target struct {
		ip    net.IP
		quiet bool
	}
	d.mu.Lock()
	var to []target
	for _, p := range d.peers {
		if age := time.Since(p.LastSeen); age <= peerTimeout {
			to = append(to, target{p.Addr, age > peerQuiet})
		}
	}
	d.mu.Unlock()
	for _, t := range to {
		d.sendDirect(t.ip, t.quiet)
	}
}

// Probe sends a ping straight to one address: the device there learns about
// us even when broadcast does not reach it and, if it runs NitroGo, answers
// so that we learn about it too.
func (d *Discovery) Probe(ip net.IP) {
	d.sendDirect(ip, true)
}

func (d *Discovery) sendDirect(ip net.IP, expectAnswer bool) {
	if d.isPaused() {
		return
	}
	d.mu.Lock()
	d.lastDirect[ip.String()] = time.Now()
	d.mu.Unlock()
	d.write(d.pingData(expectAnswer, false), ip)
}

// LastProbed reports when a ping was last sent straight to ip.
func (d *Discovery) LastProbed(ip net.IP) time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.lastDirect[ip.String()]
}

// Knows reports whether a device at ip was heard from recently.
func (d *Discovery) Knows(ip net.IP) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, p := range d.peers {
		if p.Addr.Equal(ip) && time.Since(p.LastSeen) <= peerTimeout {
			return true
		}
	}
	return false
}

func (d *Discovery) listen(conn *net.UDPConn) {
	buf := make([]byte, 64*1024)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(100 * time.Millisecond) // do not spin if it lasts
			continue
		}
		var p ping
		if json.Unmarshal(buf[:n], &p) != nil || p.UUID == "" || p.Port <= 0 || p.Port >= 65536 {
			continue
		}
		d.mu.Lock()
		own := p.UUID == d.uuid
		if p.Gone {
			if !own {
				delete(d.peers, p.UUID)
			}
			d.mu.Unlock()
			continue
		}
		if !own {
			d.peers[p.UUID] = Peer{
				UUID: p.UUID, Name: p.Name, OS: p.OperatingSystem,
				Addr: from.IP, Port: int(p.Port), UsesTLS: p.UsesTLS,
				LastSeen: time.Now(),
			}
			d.note(p.UUID, from.IP)
		}
		// Answer a ping sent straight to us, unless we have just sent one
		// to that address ourselves.
		answer := !own && p.Direct && time.Since(d.lastDirect[from.IP.String()]) >= replyInterval
		d.mu.Unlock()
		if answer {
			d.sendDirect(from.IP, false)
		}
	}
}

// Peers returns the devices heard from recently, by name.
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
	for ip, t := range d.lastDirect {
		if time.Since(t) > 10*time.Minute {
			delete(d.lastDirect, ip)
		}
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
	if len(out) == 0 {
		// The interfaces cannot be listed (Android 11+ forbids it to apps):
		// guess the usual home network, a /24 around our own address.
		if ip := outboundIPv4(); ip != nil {
			add(net.IPv4(ip[0], ip[1], ip[2], 255))
		}
	}
	add(net.IPv4bcast)
	return out
}

// outboundIPv4 is the local address used to reach the network, found
// without listing interfaces. No packet is sent: a UDP "connection" only
// asks the system for a route.
func outboundIPv4() net.IP {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return nil
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok && !a.IP.IsLoopback() && !a.IP.IsUnspecified() {
		return a.IP.To4()
	}
	return nil
}

// LocalIPv4s lists this machine's non-loopback IPv4 addresses.
func LocalIPv4s() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil {
			out = append(out, ipn.IP.String())
		}
	}
	if len(out) == 0 {
		if ip := outboundIPv4(); ip != nil {
			out = append(out, ip.String())
		}
	}
	return out
}

// ParseAddr accepts "ip", "ip:port" or "host:port" and returns "host:port",
// using the NitroShare transfer port when none is given. It reports false for
// anything else, such as a plain device name.
func ParseAddr(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if host, port, err := net.SplitHostPort(s); err == nil && host != "" {
		if n, err := strconv.Atoi(port); err == nil && n > 0 && n < 65536 {
			return net.JoinHostPort(host, port), true
		}
		return "", false
	}
	if ip := net.ParseIP(s); ip != nil {
		return net.JoinHostPort(ip.String(), strconv.Itoa(DefaultTransferPort)), true
	}
	return "", false
}

// ParseHost is ParseAddr that also accepts a host name without a port, such
// as a Tailscale MagicDNS name ("macbook", "pc.tailnet.ts.net").
func ParseHost(s string) (string, bool) {
	if hp, ok := ParseAddr(s); ok {
		return hp, true
	}
	s = strings.TrimSuffix(strings.TrimSpace(s), ".")
	if !isHostName(s) {
		return "", false
	}
	return net.JoinHostPort(s, strconv.Itoa(DefaultTransferPort)), true
}

// isHostName reports whether s looks like a DNS name: labels of letters,
// digits and hyphens, not starting or ending with a hyphen.
func isHostName(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
			if !ok {
				return false
			}
		}
	}
	return true
}
