//go:build linux

package nitro

import (
	"context"
	"net"
	"testing"
	"time"
)

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

// A port that is lost is opened again and receives.
func TestPortComesBack(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	r := NewReceiver(t.TempDir())
	got := make(chan Received, 1)
	r.Finished = func(_ Transfer, g Received, err error) {
		if err == nil {
			got <- g
		}
	}
	p := NewPort(ln)
	ended := make(chan bool)
	go func() { p.Serve(r); close(ended) }()

	for _, lose := range []func(){func() { ln.Close() }, p.Reopen} {
		lose()
		time.Sleep(50 * time.Millisecond)
		item, err := TextItem("ciao", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err := Send(context.Background(), addr, "Mac", []Item{item}, item.size, nil); err != nil {
			t.Fatalf("sending after the port was lost: %v", err)
		}
		if g := <-got; len(g.Texts) != 1 || g.Texts[0] != "ciao" {
			t.Fatalf("received %+v", g)
		}
	}
	p.Close()
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Fatal("Close does not end Serve")
	}
}

// A phone that is suspended leaves the list at once, and is back on return.
func TestPauseAndResume(t *testing.T) {
	tmp, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		t.Fatal(err)
	}
	port := tmp.LocalAddr().(*net.UDPAddr).Port
	tmp.Close()

	mac := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}
	conn, err := net.ListenUDP("udp4", mac)
	if err != nil {
		t.Fatal(err)
	}
	desktop := &Discovery{uuid: "{mac}", name: "Mac", broadcastPort: port, transferPort: 1, conn: conn,
		peers: map[string]Peer{}, lastDirect: map[string]time.Time{}}
	defer desktop.Close()
	go desktop.listen(conn)

	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2)})
	if err != nil {
		t.Skip(err)
	}
	phone := &Discovery{uuid: "{phone}", name: "Phone", broadcastPort: port, transferPort: 1, conn: pc,
		peers:      map[string]Peer{"{mac}": {UUID: "{mac}", Addr: mac.IP.To4(), LastSeen: time.Now()}},
		lastDirect: map[string]time.Time{}}
	defer func() { phone.Close() }()

	phone.pingPeers()
	eventually(t, "the phone is not listed", func() bool { return len(desktop.Peers()) == 1 })
	phone.Pause()
	eventually(t, "the phone is still listed after its goodbye", func() bool { return len(desktop.Peers()) == 0 })
	phone.pingPeers()
	time.Sleep(50 * time.Millisecond)
	if len(desktop.Peers()) != 0 {
		t.Fatal("a paused phone still sends pings")
	}
	phone.Resume()
	eventually(t, "the phone is not back", func() bool { return len(desktop.Peers()) == 1 })
}
