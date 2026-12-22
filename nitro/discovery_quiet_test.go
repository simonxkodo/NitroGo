//go:build linux

package nitro

import (
	"encoding/json"
	"net"
	"testing"
	"time"
)

// A device whose broadcasts are lost stays in the list as long as it answers
// when asked directly.
func TestQuietPeerIsAsked(t *testing.T) {
	phone, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2)})
	if err != nil {
		t.Skipf("cannot bind a second loopback address: %v", err)
	}
	defer phone.Close()
	port := phone.LocalAddr().(*net.UDPAddr).Port

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	d := &Discovery{uuid: "{mac}", name: "Mac", transferPort: 40818, broadcastPort: port, conn: conn,
		peers: map[string]Peer{}, lastDirect: map[string]time.Time{}}
	defer d.Close()
	go d.listen(conn)

	heard := func(ago time.Duration) {
		d.mu.Lock()
		d.peers["{phone}"] = Peer{UUID: "{phone}", Name: "Phone", Addr: net.IPv4(127, 0, 0, 2).To4(), LastSeen: time.Now().Add(-ago)}
		d.mu.Unlock()
	}
	buf := make([]byte, 2048)

	// Gone: left alone.
	heard(peerTimeout + time.Second)
	d.pingPeers()
	_ = phone.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, _, err := phone.ReadFromUDP(buf); err == nil {
		t.Error("a device that is gone still gets pings")
	}

	// Heard just now: gets our ping, with no answer asked.
	heard(0)
	d.pingPeers()
	_ = phone.SetReadDeadline(time.Now().Add(2 * time.Second))
	var p ping
	if n, _, err := phone.ReadFromUDP(buf); err != nil || json.Unmarshal(buf[:n], &p) != nil || p.UUID != "{mac}" || p.Direct {
		t.Fatalf("our ping: %v %s", err, buf[:n])
	}

	// Silent for a while: asked, and its answer keeps it.
	heard(peerTimeout - 5*time.Second)
	d.pingPeers()
	_ = phone.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, from, err := phone.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("not asked: %v", err)
	}
	p = ping{}
	if json.Unmarshal(buf[:n], &p) != nil || !p.Direct {
		t.Fatalf("not a direct ping: %s", buf[:n])
	}
	data, _ := json.Marshal(outgoingPing{UUID: "{phone}", Name: "Phone", OperatingSystem: "ios", Port: "40818"})
	_, _ = phone.WriteToUDP(data, from)
	for end := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if ps := d.Peers(); len(ps) == 1 && time.Since(ps[0].LastSeen) < 3*time.Second {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the answer did not keep the device in the list")
		}
	}
}
