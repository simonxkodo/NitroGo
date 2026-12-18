package nitro

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPacketRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	if err := writePacket(&buf, packetBinary, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	// 4 bytes LE length (6 = type + 5), 1 byte type, payload
	want := []byte{6, 0, 0, 0, 3, 'h', 'e', 'l', 'l', 'o'}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("wire bytes = %v, want %v", buf.Bytes(), want)
	}
	p, err := readPacket(&buf)
	if err != nil || p.Type != packetBinary || string(p.Data) != "hello" {
		t.Fatalf("got %+v, %v", p, err)
	}
}

func TestRejectsHugePacket(t *testing.T) {
	r := bytes.NewReader([]byte{0xff, 0xff, 0xff, 0x7f, 2})
	if _, err := readPacket(r); err == nil {
		t.Fatal("expected an error")
	}
}

// NitroShare 0.3.x reads integers with toString(): they must go out as strings.
func TestIntegersAreStrings(t *testing.T) {
	b, _ := json.Marshal(transferHeader{Name: "Mac", Size: itoa(1234), Count: itoa(2)})
	if string(b) != `{"name":"Mac","size":"1234","count":"2"}` {
		t.Fatalf("got %s", b)
	}
	b, _ = json.Marshal(outgoingPing{UUID: "u", Name: "n", OperatingSystem: "osx", Port: "40818"})
	if !strings.Contains(string(b), `"port":"40818"`) {
		t.Fatalf("got %s", b)
	}
}

func TestPingFromNitroShare(t *testing.T) {
	raw := `{"name":"PC-Ufficio","operating_system":"windows","port":"40818","uses_tls":false,"uuid":"{1b4e28ba-2fa1-11d2-883f-0016d3cca427}"}`
	var p ping
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	if p.Port != 40818 || p.Name != "PC-Ufficio" || p.OperatingSystem != "windows" {
		t.Fatalf("got %+v", p)
	}
	// numeric ports are accepted too
	if err := json.Unmarshal([]byte(`{"uuid":"x","port":40818}`), &p); err != nil || p.Port != 40818 {
		t.Fatalf("numeric port: %+v %v", p, err)
	}
}

func TestSafeRelPath(t *testing.T) {
	ok := []struct {
		in      string
		windows bool
		want    string
	}{
		{"photo.jpg", false, "photo.jpg"},
		{"Album/2024/photo.jpg", false, filepath.Join("Album", "2024", "photo.jpg")},
		{"Note: bozza?.txt", true, "Note_ bozza_.txt"},
		{"Note: bozza?.txt", false, "Note: bozza?.txt"},
		{"fine.", true, "fine"},
		{"CON.txt", true, "_CON.txt"},
		{"Dir\\file.txt", false, filepath.Join("Dir", "file.txt")},
		{"./a//b", false, filepath.Join("a", "b")},
		{"Caffè.txt", true, "Caffè.txt"},
	}
	for _, c := range ok {
		got, err := safeRelPath(c.in, c.windows)
		if err != nil || got != c.want {
			t.Errorf("safeRelPath(%q, %v) = %q, %v; want %q", c.in, c.windows, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "/etc/passwd", "../evil", "a/../../evil", "C:/Windows/x", "..\\evil", "...", "a/ ."} {
		if got, err := safeRelPath(bad, true); err == nil {
			t.Errorf("safeRelPath(%q) = %q, want an error", bad, got)
		}
	}
}

func TestUniquePath(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if uniquePath(p) != p {
		t.Fatal("free name should be kept")
	}
	os.WriteFile(p, nil, 0o644)
	if got := uniquePath(p); got != filepath.Join(dir, "a (1).txt") {
		t.Fatalf("got %s", got)
	}
}

func startReceiver(t *testing.T, dir string, windows bool) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	r := NewReceiver(dir)
	r.WindowsNames = windows
	go r.Serve(ln)
	return ln.Addr().String()
}

func TestSendReceiveTree(t *testing.T) {
	src := t.TempDir()
	tree := filepath.Join(src, "Vacanze")
	os.MkdirAll(filepath.Join(tree, "giorno 1"), 0o755)
	os.MkdirAll(filepath.Join(tree, "vuota"), 0o755)
	big := bytes.Repeat([]byte("nitroshare!"), 50_000) // ~550 KB, several chunks
	os.WriteFile(filepath.Join(tree, "giorno 1", "foto.raw"), big, 0o644)
	os.WriteFile(filepath.Join(tree, "Note: da fare.txt"), []byte("ciao"), 0o644)
	os.WriteFile(filepath.Join(tree, "zero.txt"), nil, 0o644)
	single := filepath.Join(src, "single.txt")
	os.WriteFile(single, []byte("solo"), 0o644)

	dst := t.TempDir()
	addr := startReceiver(t, dst, true) // apply Windows rules, as on a Windows receiver

	items, total, err := CollectItems([]string{tree, single})
	if err != nil {
		t.Fatal(err)
	}
	if err := Send(context.Background(), addr, "test-mac", items, total, nil); err != nil {
		t.Fatal(err)
	}

	check := func(rel string, want []byte) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(dst, rel))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s: content differs (%d vs %d bytes)", rel, len(got), len(want))
		}
	}
	check(filepath.Join("Vacanze", "giorno 1", "foto.raw"), big)
	check(filepath.Join("Vacanze", "Note_ da fare.txt"), []byte("ciao"))
	check(filepath.Join("Vacanze", "zero.txt"), nil)
	check("single.txt", []byte("solo"))
	if fi, _ := os.Stat(filepath.Join(dst, "single.txt")); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o644 {
		t.Fatalf("received file mode = %v, want 0644", fi.Mode().Perm())
	}
	if fi, err := os.Stat(filepath.Join(dst, "Vacanze", "vuota")); err != nil || !fi.IsDir() {
		t.Fatal("empty directory not created")
	}
	leftovers, _ := filepath.Glob(filepath.Join(dst, "Vacanze", ".*nitrogo-part"))
	if len(leftovers) > 0 {
		t.Fatalf("temporary files left: %v", leftovers)
	}

	// Sending again must not overwrite: the copy gets a new name.
	if err := Send(context.Background(), addr, "test-mac", items, total, nil); err != nil {
		t.Fatal(err)
	}
	check("single (1).txt", []byte("solo"))
}

// A hostile sender trying to escape the download directory gets an error
// packet and nothing is written outside.
func TestPathTraversalRefused(t *testing.T) {
	base := t.TempDir()
	dst := filepath.Join(base, "downloads")
	addr := startReceiver(t, dst, false)

	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	writeJSONPacket(c, transferHeader{Name: "evil", Size: "4", Count: "1"})
	writeJSONPacket(c, itemHeader{Name: "../pwned.txt", Created: "0", LastModified: "0", LastRead: "0", Size: "4"})
	writePacket(c, packetBinary, []byte("evil"))

	p, err := readPacket(c)
	if err != nil {
		t.Fatal(err)
	}
	if p.Type != packetError || !strings.Contains(string(p.Data), "escapes") {
		t.Fatalf("got packet %d %q", p.Type, p.Data)
	}
	if _, err := os.Stat(filepath.Join(base, "pwned.txt")); err == nil {
		t.Fatal("file written outside the download directory")
	}
}

// If the receiver refuses (here: a file it cannot create), the sender reports
// the receiver's message, not a generic network error.
func TestSenderReportsReceiverError(t *testing.T) {
	dst := t.TempDir()
	// A regular file where the receiver needs a directory.
	os.WriteFile(filepath.Join(dst, "Blocco"), []byte("x"), 0o644)
	addr := startReceiver(t, dst, false)

	src := t.TempDir()
	os.MkdirAll(filepath.Join(src, "Blocco"), 0o755)
	os.WriteFile(filepath.Join(src, "Blocco", "a.txt"), []byte("a"), 0o644)
	items, total, _ := CollectItems([]string{filepath.Join(src, "Blocco")})
	err := Send(context.Background(), addr, "t", items, total, nil)
	if err == nil || !strings.Contains(err.Error(), "reported") {
		t.Fatalf("got %v", err)
	}
}

// A receiver whose user refuses gets nothing written, and the sender is told.
func TestRefusedTransfer(t *testing.T) {
	dst := t.TempDir()
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	r := NewReceiver(dst)
	var asked Transfer
	r.Confirm = func(tr Transfer) bool { asked = tr; return false }
	finished := make(chan error, 1)
	r.Finished = func(_ Transfer, _ Received, err error) { finished <- err }
	go r.Serve(ln)

	src := t.TempDir()
	f := filepath.Join(src, "a.txt")
	os.WriteFile(f, []byte("hello"), 0o644)
	items, total, _ := CollectItems([]string{f})
	err := Send(context.Background(), ln.Addr().String(), "Mac", items, total, nil)
	var re *RemoteError
	if !errors.As(err, &re) || re.Message != ErrRefused.Error() {
		t.Fatalf("sender got %v", err)
	}
	if asked.Peer != "Mac" || asked.Items != 1 || asked.Size != 5 {
		t.Fatalf("confirm got %+v", asked)
	}
	if err := <-finished; !errors.Is(err, ErrRefused) {
		t.Fatalf("receiver finished with %v", err)
	}
	if entries, _ := os.ReadDir(dst); len(entries) != 0 {
		t.Fatalf("files written after refusal: %v", entries)
	}
}

// Canceling a send stops it, tells the receiver and leaves no partial file.
func TestCancelSend(t *testing.T) {
	dst := t.TempDir()
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	r := NewReceiver(dst)
	finished := make(chan error, 1)
	r.Finished = func(_ Transfer, _ Received, err error) { finished <- err }
	go r.Serve(ln)

	src := t.TempDir()
	big := filepath.Join(src, "big.bin")
	os.WriteFile(big, make([]byte, 64<<20), 0o644)
	items, total, _ := CollectItems([]string{big})

	ctx, cancel := context.WithCancel(context.Background())
	var once bool
	err := Send(ctx, ln.Addr().String(), "Mac", items, total, func(done int64) {
		if done > 1<<20 && !once {
			once = true
			cancel()
		}
	})
	if !errors.Is(err, ErrCanceled) {
		t.Fatalf("got %v", err)
	}
	select {
	case err := <-finished:
		if err == nil {
			t.Fatal("receiver reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("receiver did not notice the cancel")
	}
	time.Sleep(100 * time.Millisecond)
	if entries, _ := os.ReadDir(dst); len(entries) != 0 {
		t.Fatalf("partial files left: %v", entries)
	}
}

func TestParseAddr(t *testing.T) {
	cases := map[string]string{
		"192.168.1.20":       "192.168.1.20:40818",
		" 192.168.1.20:5000": "192.168.1.20:5000",
		"pc.local:40818":     "pc.local:40818",
		"fe80::1":            "[fe80::1]:40818",
	}
	for in, want := range cases {
		if got, ok := ParseAddr(in); !ok || got != want {
			t.Errorf("ParseAddr(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"PC-Ufficio", "1.2.3.4:0", "1.2.3.4:99999", ":40818", ""} {
		if got, ok := ParseAddr(bad); ok {
			t.Errorf("ParseAddr(%q) = %q, want failure", bad, got)
		}
	}
}

func TestConfigRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	c, err := LoadConfig()
	if err != nil || c.UUID == "" || c.Name == "" || c.DownloadDir == "" {
		t.Fatalf("defaults: %+v %v", c, err)
	}
	c.Name, c.AutoAccept, c.ManualPeers = "Mac di prova", true, []string{"10.0.0.5"}
	if err := SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	c2, err := LoadConfig()
	if err != nil || c2.UUID != c.UUID || c2.Name != "Mac di prova" || !c2.AutoAccept || len(c2.ManualPeers) != 1 {
		t.Fatalf("reloaded %+v %v", c2, err)
	}
}

func TestDamagedConfigIsReplaced(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	path, _ := ConfigPath()
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte(`{"uuid": broken`), 0o644)
	c, err := LoadConfig()
	if err != nil || c.UUID == "" || c.Name == "" {
		t.Fatalf("got %+v, %v", c, err)
	}
	if _, err := os.Stat(path + ".damaged"); err != nil {
		t.Fatal("the damaged file was not kept")
	}
	if c2, err := LoadConfig(); err != nil || c2.UUID != c.UUID {
		t.Fatalf("new settings not saved: %+v, %v", c2, err)
	}
}

func TestParseHost(t *testing.T) {
	cases := map[string]string{
		"192.168.1.20":                "192.168.1.20:40818",
		"100.101.102.103:5000":        "100.101.102.103:5000",
		"macbook":                     "macbook:40818",
		"pc-ufficio.tail1234.ts.net":  "pc-ufficio.tail1234.ts.net:40818",
		"pc-ufficio.tail1234.ts.net.": "pc-ufficio.tail1234.ts.net:40818",
		" nas ":                       "nas:40818",
	}
	for in, want := range cases {
		if got, ok := ParseHost(in); !ok || got != want {
			t.Errorf("ParseHost(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "my pc", "-pc", "pc-", "a..b", "nome/cartella", "pc:99999", strings.Repeat("a", 64)} {
		if got, ok := ParseHost(bad); ok {
			t.Errorf("ParseHost(%q) = %q, want failure", bad, got)
		}
	}
}

func TestIsTailscaleIP(t *testing.T) {
	for ip, want := range map[string]bool{
		"100.64.0.1": true, "100.101.102.103": true, "100.127.255.254": true,
		"100.63.255.255": false, "100.128.0.1": false, "192.168.1.20": false, "10.0.0.1": false,
	} {
		if got := IsTailscaleIP(net.ParseIP(ip)); got != want {
			t.Errorf("IsTailscaleIP(%s) = %v, want %v", ip, got, want)
		}
	}
}

func TestParseTailscaleStatus(t *testing.T) {
	// Shape of "tailscale status --json" (trimmed).
	js := `{
	  "Version": "1.80.0", "BackendState": "Running",
	  "Self": {"HostName": "macbook", "TailscaleIPs": ["100.100.1.1", "fd7a:115c:a1e0::1"], "Online": true},
	  "Peer": {
	    "nodekey:aa": {"HostName": "PC-Ufficio", "DNSName": "pc-ufficio.tail1234.ts.net.", "OS": "windows",
	                   "TailscaleIPs": ["100.100.1.2", "fd7a:115c:a1e0::2"], "Online": true},
	    "nodekey:bb": {"HostName": "", "DNSName": "iphone-di-simon.tail1234.ts.net.", "OS": "iOS",
	                   "TailscaleIPs": ["fd7a:115c:a1e0::3", "100.100.1.3"], "Online": false},
	    "nodekey:cc": {"HostName": "solo-v6", "TailscaleIPs": ["fd7a:115c:a1e0::4"], "Online": true}
	  }
	}`
	peers, err := parseTailscaleStatus([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]TailnetPeer{}
	for _, p := range peers {
		got[p.Name] = p
	}
	if len(peers) != 2 {
		t.Fatalf("want 2 peers with an IPv4 address, got %+v", peers)
	}
	if p := got["PC-Ufficio"]; !p.Online || p.IP.String() != "100.100.1.2" || p.OS != "windows" {
		t.Errorf("PC-Ufficio: %+v", p)
	}
	if p := got["iphone-di-simon"]; p.Online || p.IP.String() != "100.100.1.3" {
		t.Errorf("iphone (name from DNSName, IPv4 picked among addresses): %+v", p)
	}
	// Installed but stopped: nothing to probe.
	if _, err := parseTailscaleStatus([]byte(`{"BackendState":"Stopped","Peer":{}}`)); !errors.Is(err, ErrNoTailscale) {
		t.Errorf("stopped backend: got %v", err)
	}
	if _, err := parseTailscaleStatus([]byte(`not json`)); err == nil {
		t.Error("invalid JSON accepted")
	}
}

func TestDownloadDirDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, _ := ConfigPath()

	// New install: ~/Downloads/NitroGo, saved in the settings.
	c, err := LoadConfig()
	if err != nil || c.DownloadDir != filepath.Join(home, "Downloads", "NitroGo") {
		t.Fatalf("new install: %q %v", c.DownloadDir, err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "NitroGo") || !strings.Contains(string(data), "download_dir") {
		t.Fatalf("default not saved: %s", data)
	}

	// Settings of an earlier version without the folder: keep NitroShare.
	os.WriteFile(path, []byte(`{"uuid":"{old}","name":"Mac"}`), 0o644)
	c, err = LoadConfig()
	if err != nil || c.DownloadDir != filepath.Join(home, "Downloads", "NitroShare") {
		t.Fatalf("earlier install: %q %v", c.DownloadDir, err)
	}

	// A folder chosen by the user is never changed.
	os.WriteFile(path, []byte(`{"uuid":"{old}","name":"Mac","download_dir":"/data/ricevuti"}`), 0o644)
	if c, _ = LoadConfig(); c.DownloadDir != "/data/ricevuti" {
		t.Fatalf("chosen folder: %q", c.DownloadDir)
	}
}

// Canceling while the receiver is not reading (a slow network: the send is
// blocked in a write) must still stop the transfer promptly.
func TestCancelWhileBlocked(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			defer c.Close()
			time.Sleep(10 * time.Second) // accepts, never reads
		}
	}()

	big := filepath.Join(t.TempDir(), "big.bin")
	os.WriteFile(big, make([]byte, 256<<20), 0o644)
	items, total, _ := CollectItems([]string{big})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Send(ctx, ln.Addr().String(), "Mac", items, total, nil) }()
	time.Sleep(500 * time.Millisecond) // the socket buffers fill up
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrCanceled) {
			t.Fatalf("got %v", err)
		}
		if d := time.Since(start); d > 700*time.Millisecond {
			t.Fatalf("cancel took %v", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send did not return after cancel")
	}
}

// Text between NitroGo devices: shown, not saved, and announced as text.
func TestSendText(t *testing.T) {
	dst := t.TempDir()
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	r := NewReceiver(dst)
	var asked Transfer
	r.Confirm = func(tr Transfer) bool { asked = tr; return true }
	got := make(chan Received, 1)
	r.Finished = func(_ Transfer, g Received, err error) {
		if err != nil {
			t.Error(err)
		}
		got <- g
	}
	go r.Serve(ln)

	text := "Ciao! Il link è https://example.com/π\nseconda riga"
	it, err := TextItem(text, time.Date(2026, 12, 18, 10, 32, 5, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	if it.name != "Text 2026-12-18 10.32.05.txt" {
		t.Fatalf("name %q (must be valid on Windows: no colons)", it.name)
	}
	if err := Send(context.Background(), ln.Addr().String(), "Mac", []Item{it}, it.size, nil); err != nil {
		t.Fatal(err)
	}
	g := <-got
	if !asked.Text {
		t.Error("the receiver was not told it is text")
	}
	if len(g.Texts) != 1 || g.Texts[0] != text || len(g.Files) != 0 {
		t.Fatalf("received %+v", g)
	}
	if entries, _ := os.ReadDir(dst); len(entries) != 0 {
		t.Fatalf("text was saved as a file: %v", entries)
	}
}

// What an older receiver (NitroShare) sees: an ordinary file item, so it
// saves the text as a .txt file.
func TestTextIsAnOrdinaryFileForNitroShare(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	headers := make(chan []map[string]any, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		var hs []map[string]any
		for i := 0; i < 3; i++ { // transfer header, item header, data
			p, err := readPacket(c)
			if err != nil {
				break
			}
			if p.Type == packetJSON {
				var m map[string]any
				json.Unmarshal(p.Data, &m)
				hs = append(hs, m)
			}
		}
		writePacket(c, packetSuccess, nil)
		headers <- hs
	}()
	it, _ := TextItem("hello", time.Now())
	if err := Send(context.Background(), ln.Addr().String(), "Mac", []Item{it}, it.size, nil); err != nil {
		t.Fatal(err)
	}
	hs := <-headers
	if len(hs) != 2 {
		t.Fatalf("headers: %v", hs)
	}
	item := hs[1]
	// The fields NitroShare 0.3 requires, with numbers as strings.
	for _, k := range []string{"name", "directory", "created", "last_modified", "last_read", "size"} {
		if _, ok := item[k]; !ok {
			t.Errorf("item header lacks %q: %v", k, item)
		}
	}
	if item["directory"] != false || item["size"] != "5" || !strings.HasSuffix(item["name"].(string), ".txt") {
		t.Errorf("item header: %v", item)
	}
}

func TestTextLimits(t *testing.T) {
	if _, err := TextItem("", time.Now()); err == nil {
		t.Error("empty text accepted")
	}
	if _, err := TextItem(strings.Repeat("x", MaxText+1), time.Now()); err == nil {
		t.Error("text over the limit accepted")
	}
	if _, err := TextItem(strings.Repeat("x", MaxText), time.Now()); err != nil {
		t.Errorf("text at the limit refused: %v", err)
	}
}

// Texts are kept in memory, so the limit is for the whole transfer: many
// texts of 1 MB each must not get through.
func TestTextTotalLimit(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	r := NewReceiver(t.TempDir())
	r.Confirm = func(Transfer) bool { return true }
	failed := make(chan error, 1)
	r.Finished = func(_ Transfer, _ Received, err error) { failed <- err }
	go r.Serve(ln)

	part := strings.Repeat("x", MaxText/2+1)
	a, _ := TextItem(part, time.Now())
	b, _ := TextItem(part, time.Now())
	if err := Send(context.Background(), ln.Addr().String(), "Mac", []Item{a, b}, 2*a.size, nil); err == nil {
		t.Error("the sender was not told the transfer failed")
	}
	if err := <-failed; err == nil || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("receiver error %v, want text too long", err)
	}
}
