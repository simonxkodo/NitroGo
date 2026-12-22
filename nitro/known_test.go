//go:build linux

package nitro

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func cidr(s string) *net.IPNet {
	ip, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return &net.IPNet{IP: ip, Mask: n.Mask}
}

// pair makes a Discovery on 127.0.0.1 and a bare socket on 127.0.0.2, both
// on the same port, as two devices would be.
func pair(t *testing.T) (*Discovery, *net.UDPConn) {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := conn.LocalAddr().(*net.UDPAddr).Port
	other, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2), Port: port})
	if err != nil {
		t.Skip(err)
	}
	d := &Discovery{uuid: "{mac}", name: "Mac", broadcastPort: port, transferPort: 1, conn: conn,
		peers: map[string]Peer{}, lastDirect: map[string]time.Time{},
		attached: func() []*net.IPNet { return []*net.IPNet{cidr("127.0.0.1/8")} }}
	t.Cleanup(func() { d.Close(); other.Close() })
	return d, other
}

// asked reports whether a ping asking for an answer arrives.
func asked(c *net.UDPConn, wait time.Duration) bool {
	_ = c.SetReadDeadline(time.Now().Add(wait))
	buf := make([]byte, 4096)
	n, _, err := c.ReadFromUDP(buf)
	var p ping
	return err == nil && json.Unmarshal(buf[:n], &p) == nil && p.UUID == "{mac}" && p.Direct
}

// A device seen once is looked for at its address after a restart.
func TestKnownDeviceIsLookedFor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "devices.json")
	d, other := pair(t)
	d.Remember(path)
	go d.listen(d.conn)
	_, _ = other.WriteTo([]byte(`{"uuid":"{pc}","name":"PC","port":"40818"}`), d.conn.LocalAddr())
	eventually(t, "not listed", func() bool { return len(d.Peers()) == 1 })
	d.pingKnown()
	if asked(other, 100*time.Millisecond) {
		t.Error("a device in the list is looked for")
	}
	d.saveKnown()

	d2, other2 := pair(t)
	d2.Remember(path)
	if len(d2.Peers()) != 0 {
		t.Error("a remembered device is listed before it answers")
	}
	d2.pingKnown()
	if !asked(other2, 2*time.Second) {
		t.Fatal("a remembered device is not looked for")
	}

	// After the first minute, only now and then.
	d2.knownSince = time.Now().Add(-2 * knownEager)
	d2.pingKnown()
	if asked(other2, 100*time.Millisecond) {
		t.Error("looked for too often")
	}
	d2.knownAsked = time.Now().Add(-knownRelax)
	d2.pingKnown()
	if !asked(other2, 2*time.Second) {
		t.Error("no longer looked for")
	}

	// Not on another network.
	d2.knownSince = time.Now()
	d2.attached = func() []*net.IPNet { return []*net.IPNet{cidr("192.168.1.5/24")} }
	d2.pingKnown()
	if asked(other2, 100*time.Millisecond) {
		t.Error("looked for on a network it is not on")
	}
}

func TestKnownIsTrimmed(t *testing.T) {
	d := &Discovery{known: map[string]knownPeer{"old": {"10.0.0.1", time.Now().Add(-knownMaxAge - time.Hour)}}}
	for i := range knownMax + 5 {
		d.known[fmt.Sprint(i)] = knownPeer{"10.0.0.2", time.Now().Add(-time.Duration(i) * time.Minute)}
	}
	d.trimKnown()
	if _, ok := d.known["0"]; !ok || len(d.known) != knownMax {
		t.Errorf("%d kept, newest kept: %v", len(d.known), ok)
	}
}

func TestSweepable(t *testing.T) {
	for s, want := range map[string]bool{
		"192.168.178.105/24": true, "10.0.2.16/24": true, "172.20.10.3/28": true,
		"10.1.2.3/16": false, "192.168.0.1/23": false, // too large
		"100.101.2.3/24": false, "8.8.8.8/24": false, // Tailscale, Internet
		"192.168.1.1/32": false,
	} {
		if got := sweepable(cidr(s)); got != want {
			t.Errorf("%s: %v", s, got)
		}
	}
	h := hosts(cidr("192.168.178.105/24"))
	if len(h) != 253 || h[0].String() != "192.168.178.1" || h[252].String() != "192.168.178.254" {
		t.Errorf("%d addresses, %v to %v", len(h), h[0], h[len(h)-1])
	}
	if h := hosts(cidr("192.168.1.130/30")); len(h) != 1 || h[0].String() != "192.168.1.129" {
		t.Errorf("/30: %v", h)
	}
	for name, want := range map[string]bool{"en0": false, "wlan0": false, "Wi-Fi": false, "Ethernet 2": false,
		"utun3": true, "OpenVPN TAP-Windows6": true, "VMware Network Adapter VMnet8": true, "docker0": true} {
		if isVirtual(name) != want {
			t.Errorf("isVirtual(%q) = %v", name, !want)
		}
	}
}

func TestSweepRefusesOtherNetworks(t *testing.T) {
	d, _ := pair(t)
	if err := d.Sweep(context.Background(), []*net.IPNet{cidr("10.1.2.3/16")}); !errors.Is(err, ErrNoSmallNetwork) {
		t.Error(err)
	}
	d.paused = true
	if err := d.Sweep(context.Background(), []*net.IPNet{cidr("10.99.99.1/30")}); err != nil || len(d.lastDirect) != 0 {
		t.Errorf("paused: %v, %d pings", err, len(d.lastDirect))
	}
}
