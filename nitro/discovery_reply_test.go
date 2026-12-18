//go:build linux

package nitro

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A device that broadcast cannot reach (another subnet, a Tailscale network)
// pings us directly: we must list it and answer, so that it lists us too.
// The "other device" is a socket on a second loopback address, on the same
// port as the Discovery under test.
func TestDirectPingIsAnswered(t *testing.T) {
	// A free UDP port for both sides.
	tmp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := tmp.LocalAddr().(*net.UDPAddr).Port
	tmp.Close()

	d, err := NewDiscovery("{desktop}", "Desktop", 40818, port)
	if err != nil || d.ListenErr != nil {
		t.Fatalf("NewDiscovery: %v %v", err, d.ListenErr)
	}
	defer d.Close()

	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		return c.Control(func(fd uintptr) { _ = setReuseAddr(fd) })
	}}
	pc, err := lc.ListenPacket(context.Background(), "udp4", fmt.Sprintf("127.0.0.2:%d", port))
	if err != nil {
		t.Skipf("cannot bind a second loopback address: %v", err)
	}
	phone := pc.(*net.UDPConn)
	defer phone.Close()
	desktop := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}

	send := func(direct bool) {
		data, _ := json.Marshal(outgoingPing{UUID: "{phone}", Name: "Phone", OperatingSystem: "android", Port: "40900", Direct: direct})
		if _, err := phone.WriteToUDP(data, desktop); err != nil {
			t.Fatal(err)
		}
	}
	// answer waits for a ping from the desktop; ok is false if none comes.
	answer := func(wait time.Duration) (p ping, raw string, ok bool) {
		buf := make([]byte, 4096)
		phone.SetReadDeadline(time.Now().Add(wait))
		n, _, err := phone.ReadFromUDP(buf)
		if err != nil {
			return p, "", false
		}
		if err := json.Unmarshal(buf[:n], &p); err != nil {
			t.Fatalf("bad answer %q: %v", buf[:n], err)
		}
		return p, string(buf[:n]), true
	}

	// 1. An ordinary (broadcast-style) ping is recorded but not answered.
	send(false)
	if _, raw, ok := answer(400 * time.Millisecond); ok {
		t.Fatalf("an ordinary ping was answered: %s", raw)
	}
	peers := d.Peers()
	if len(peers) != 1 || peers[0].Name != "Phone" || peers[0].Addr.String() != "127.0.0.2" || peers[0].Port != 40900 {
		t.Fatalf("peers after an ordinary ping: %+v", peers)
	}

	// 2. A direct ping is answered with our own ping, which is not marked
	// direct (nobody answers an answer).
	send(true)
	p, raw, ok := answer(2 * time.Second)
	if !ok {
		t.Fatal("a direct ping was not answered")
	}
	if p.UUID != "{desktop}" || p.Name != "Desktop" || p.Port != 40818 || p.Direct {
		t.Fatalf("answer: %s", raw)
	}
	if !d.Knows(net.IPv4(127, 0, 0, 2)) {
		t.Fatal("Knows does not report the device")
	}

	// 3. Answers are rate-limited per sender.
	send(true)
	if _, raw, ok := answer(400 * time.Millisecond); ok {
		t.Fatalf("a second direct ping was answered right away: %s", raw)
	}

	// 4. Probe sends a ping marked direct, and remembers it.
	d.Probe(net.IPv4(127, 0, 0, 2))
	p, raw, ok = answer(2 * time.Second)
	if !ok || !p.Direct || p.UUID != "{desktop}" {
		t.Fatalf("probe: ok=%v %s", ok, raw)
	}
	if time.Since(d.LastProbed(net.IPv4(127, 0, 0, 2))) > 5*time.Second {
		t.Fatal("LastProbed not updated")
	}
}

// With Tailscale installed, the devices it reports online are pinged
// directly. A fake "tailscale" command stands in for the real client.
func TestProbeTailnet(t *testing.T) {
	tmp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := tmp.LocalAddr().(*net.UDPAddr).Port
	tmp.Close()

	bin := t.TempDir()
	script := `#!/bin/sh
[ "$1" = status ] && [ "$2" = --json ] || exit 2
cat <<'JSON'
{"BackendState":"Running","Peer":{
 "a":{"HostName":"online-pc","TailscaleIPs":["127.0.0.2"],"Online":true},
 "b":{"HostName":"offline-pc","TailscaleIPs":["127.0.0.3"],"Online":false}}}
JSON
`
	if err := os.WriteFile(filepath.Join(bin, "tailscale"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	peers, err := TailnetPeers(context.Background())
	if err != nil || len(peers) != 2 {
		t.Fatalf("TailnetPeers: %+v, %v", peers, err)
	}

	d, err := NewDiscovery("{desktop}", "Desktop", 40818, port)
	if err != nil || d.ListenErr != nil {
		t.Fatalf("NewDiscovery: %v %v", err, d.ListenErr)
	}
	defer d.Close()

	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		return c.Control(func(fd uintptr) { _ = setReuseAddr(fd) })
	}}
	listen := func(ip string) *net.UDPConn {
		pc, err := lc.ListenPacket(context.Background(), "udp4", fmt.Sprintf("%s:%d", ip, port))
		if err != nil {
			t.Skipf("cannot bind %s: %v", ip, err)
		}
		return pc.(*net.UDPConn)
	}
	online, offline := listen("127.0.0.2"), listen("127.0.0.3")
	defer online.Close()
	defer offline.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.ProbeTailnet(ctx)

	buf := make([]byte, 4096)
	online.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, _, err := online.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("the online tailnet device was not pinged: %v", err)
	}
	var p ping
	if json.Unmarshal(buf[:n], &p) != nil || !p.Direct || p.UUID != "{desktop}" {
		t.Fatalf("ping to the tailnet device: %s", buf[:n])
	}
	offline.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if n, _, err := offline.ReadFromUDP(buf); err == nil {
		t.Fatalf("an offline tailnet device was pinged: %s", buf[:n])
	}
}
