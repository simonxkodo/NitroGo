package nitro

// Finding devices without broadcast, on networks that lose it:
//
//   - the devices seen before are remembered and pinged at their last
//     address, so that they are back soon after NitroGo is opened;
//   - on request, Sweep pings every address of the local network, once.

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	knownMax    = 32
	knownMaxAge = 30 * 24 * time.Hour
	// Absent devices are looked for at every announcement at first, then
	// less often: they are probably just switched off.
	knownEager  = time.Minute
	knownRelax  = 30 * time.Second
	sweepPause  = 20 * time.Millisecond
	sweepWindow = 2 * time.Second // for the last answers
)

// knownPeer is a device seen before.
type knownPeer struct {
	Addr string    `json:"addr"`
	Seen time.Time `json:"seen"`
}

// Remember keeps the devices seen in a file and looks for the ones already
// there. Call it before Announce.
func (d *Discovery) Remember(path string) {
	known := map[string]knownPeer{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &known) // damaged: start again
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.known, d.knownPath, d.knownSince = map[string]knownPeer{}, path, time.Now()
	for id, k := range known {
		if id != d.uuid && net.ParseIP(k.Addr).To4() != nil {
			d.known[id] = k
		}
	}
	d.trimKnown()
}

// note records that a device was heard at ip. The caller holds d.mu.
func (d *Discovery) note(uuid string, ip net.IP) {
	if d.known == nil {
		return
	}
	old, ok := d.known[uuid]
	addr := ip.String()
	// Written for a new address, or once a day for the date.
	if ok && old.Addr == addr && time.Since(old.Seen) < 24*time.Hour {
		return
	}
	d.known[uuid] = knownPeer{Addr: addr, Seen: time.Now()}
	d.trimKnown()
	d.knownDirty = true
}

// trimKnown forgets the devices not seen for long, and the oldest when there
// are too many. The caller holds d.mu.
func (d *Discovery) trimKnown() {
	var ids []string
	for id, k := range d.known {
		if time.Since(k.Seen) > knownMaxAge {
			delete(d.known, id)
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) <= knownMax {
		return
	}
	sort.Slice(ids, func(i, j int) bool { return d.known[ids[i]].Seen.After(d.known[ids[j]].Seen) })
	for _, id := range ids[knownMax:] {
		delete(d.known, id)
	}
}

func (d *Discovery) saveKnown() {
	d.mu.Lock()
	if !d.knownDirty {
		d.mu.Unlock()
		return
	}
	d.knownDirty = false
	data, _ := json.MarshalIndent(d.known, "", "  ")
	path := d.knownPath
	d.mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if os.WriteFile(path+".tmp", data, 0o600) == nil {
		_ = os.Rename(path+".tmp", path)
	}
}

// pingKnown looks for the devices seen before that are not in the list. Only
// on the networks this device is on now: elsewhere the same address would be
// somebody else's, or nobody's.
func (d *Discovery) pingKnown() {
	d.mu.Lock()
	if len(d.known) == 0 || (time.Since(d.knownSince) > knownEager && time.Since(d.knownAsked) < knownRelax) {
		d.mu.Unlock()
		return
	}
	d.knownAsked = time.Now()
	var to []net.IP
	for id, k := range d.known {
		if p, ok := d.peers[id]; ok && time.Since(p.LastSeen) <= peerTimeout {
			continue
		}
		to = append(to, net.ParseIP(k.Addr))
	}
	d.mu.Unlock()
	if len(to) == 0 {
		return
	}
	nets := d.attached()
	for _, ip := range to {
		for _, n := range nets {
			if n.Contains(ip) {
				d.Probe(ip)
				break
			}
		}
	}
}

// attachedNets lists the IPv4 networks of the interfaces that are up. For
// Tailscale, where each device has an address of its own, that is its range.
func attachedNets() []*net.IPNet {
	var out []*net.IPNet
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
			if IsTailscaleIP(n.IP) {
				n = tailscaleRange
			}
			out = append(out, n)
		}
	}
	if len(out) == 0 { // Android does not tell: see broadcastAddrs
		if ip := outboundIPv4(); ip != nil {
			if IsTailscaleIP(ip) {
				return []*net.IPNet{tailscaleRange}
			}
			out = append(out, &net.IPNet{IP: ip, Mask: net.CIDRMask(24, 32)})
		}
	}
	return out
}

// ErrNoSmallNetwork: there is no network that Sweep may search.
var ErrNoSmallNetwork = errors.New("no small local network to search")

// sweepable reports whether a network may be searched address by address:
// a private one, with at most 254 devices.
func sweepable(n *net.IPNet) bool {
	ones, bits := n.Mask.Size()
	return bits == 32 && ones >= 24 && ones <= 30 && n.IP.To4() != nil && n.IP.IsPrivate()
}

// virtualNames are parts of the names of interfaces that lead to a VPN or to
// virtual machines rather than to the local network.
var virtualNames = []string{"tun", "tap", "vpn", "wg", "wireguard", "tailscale", "zerotier", "zt",
	"docker", "br-", "veth", "vmnet", "vmware", "virtualbox", "vboxnet", "virbr", "hyper-v"}

func isVirtual(name string) bool {
	name = strings.ToLower(name)
	for _, v := range virtualNames {
		if strings.Contains(name, v) {
			return true
		}
	}
	return false
}

// SweepNets lists the networks Sweep can search: small, private, not a VPN.
func SweepNets() []*net.IPNet {
	var out []*net.IPNet
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		const want = net.FlagUp | net.FlagBroadcast
		if ifc.Flags&want != want || ifc.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 || isVirtual(ifc.Name) {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && sweepable(n) {
				out = append(out, n)
			}
		}
	}
	return out
}

// hosts lists the addresses of a network other than our own, the network's
// and the broadcast one.
func hosts(n *net.IPNet) []net.IP {
	own, base := n.IP.To4(), n.IP.Mask(n.Mask).To4()
	ones, _ := n.Mask.Size()
	var out []net.IP
	for i := 1; i < 1<<(32-ones)-1; i++ {
		ip := net.IPv4(base[0], base[1], base[2], base[3]+byte(i)).To4()
		if !ip.Equal(own) {
			out = append(out, ip)
		}
	}
	return out
}

// Sweep asks every address of the given networks, once and slowly, whether
// NitroGo is there. It returns after the last answers had time to arrive.
func (d *Discovery) Sweep(ctx context.Context, nets []*net.IPNet) error {
	seen := map[string]bool{}
	var to []net.IP
	for _, n := range nets {
		if !sweepable(n) {
			continue
		}
		for _, ip := range hosts(n) {
			if !seen[ip.String()] {
				seen[ip.String()] = true
				to = append(to, ip)
			}
		}
	}
	if len(to) == 0 {
		return ErrNoSmallNetwork
	}
	t := time.NewTicker(sweepPause)
	defer t.Stop()
	for _, ip := range to {
		if d.isPaused() {
			return nil // the phone app left the screen
		}
		d.Probe(ip)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
	select {
	case <-ctx.Done():
	case <-time.After(sweepWindow):
	}
	return nil
}
