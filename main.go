// nitrogo is a small command-line client compatible with NitroShare 0.3.x:
// it finds NitroShare devices on the local network and sends and receives
// files with them.
package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const usage = `nitrogo - file transfer compatible with NitroShare 0.3.x

Usage:
  nitrogo receive [-dir DIR] [-port N]      wait for files and announce this device
  nitrogo peers   [-wait 6s]                list the devices on the network
  nitrogo send    -to DEVICE FILE|DIR...    send files to a device
  nitrogo id                                show this device's name and id

DEVICE is a device name as shown by "peers", or an address such as
192.168.1.20 or 192.168.1.20:40818 (works even when broadcast is blocked).

Common options:
  -name NAME          device name shown to others (saved for next time)
  -broadcast-port N   discovery port (default 40816)
`

func main() {
	log.SetFlags(log.Ltime)
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "receive":
		err = cmdReceive(args)
	case "peers":
		err = cmdPeers(args)
	case "send":
		err = cmdSend(args)
	case "id":
		err = cmdID(args)
	case "-h", "-help", "--help", "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

type commonFlags struct {
	name          string
	broadcastPort int
}

func newFlagSet(name string) (*flag.FlagSet, *commonFlags) {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	fs.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	c := &commonFlags{}
	fs.StringVar(&c.name, "name", "", "device name")
	fs.IntVar(&c.broadcastPort, "broadcast-port", defaultBroadcastPort, "discovery UDP port")
	return fs, c
}

func cmdReceive(args []string) error {
	fs, common := newFlagSet("receive")
	home, _ := os.UserHomeDir()
	dir := fs.String("dir", filepath.Join(home, "Downloads", "NitroShare"), "where received files are saved")
	port := fs.Int("port", defaultTransferPort, "TCP port for incoming transfers")
	quiet := fs.Bool("no-announce", false, "do not announce this device on the network")
	fs.Parse(args)

	id, err := loadIdentity(common.name)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", *port))
	if err != nil {
		return fmt.Errorf("cannot listen on TCP port %d: %w", *port, err)
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port

	stop := make(chan struct{})
	if !*quiet {
		d, err := NewDiscovery(id, actualPort, common.broadcastPort)
		if err != nil {
			return err
		}
		defer d.Close()
		go d.Announce(stop)
	}

	log.Printf("%q is ready to receive on port %d", id.Name, actualPort)
	log.Printf("files will be saved in %s", *dir)
	for _, ip := range localIPv4s() {
		log.Printf("  reachable at %s", ip)
	}
	log.Printf("press Ctrl+C to stop")

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt)
		<-sig
		close(stop)
		ln.Close()
	}()
	return NewReceiver(*dir).Serve(ln)
}

func cmdPeers(args []string) error {
	fs, common := newFlagSet("peers")
	wait := fs.Duration("wait", 6*time.Second, "how long to listen")
	fs.Parse(args)

	id, err := loadIdentity(common.name)
	if err != nil {
		return err
	}
	d, err := NewDiscovery(id, 0, common.broadcastPort)
	if err != nil {
		return err
	}
	defer d.Close()
	fmt.Fprintf(os.Stderr, "listening for %s...\n", *wait)
	time.Sleep(*wait)
	peers := d.Peers()
	if len(peers) == 0 {
		fmt.Println("no devices found")
		fmt.Println("hint: check that UDP port", common.broadcastPort, "is allowed by the firewall,")
		fmt.Println("      or send directly by address: nitrogo send -to 192.168.x.y FILE")
		return nil
	}
	for _, p := range peers {
		tls := ""
		if p.UsesTLS {
			tls = "  (TLS enabled: not supported by nitrogo)"
		}
		fmt.Printf("%-24s %-8s %s%s\n", p.Name, p.OS, p.Endpoint(), tls)
	}
	return nil
}

func cmdSend(args []string) error {
	fs, common := newFlagSet("send")
	to := fs.String("to", "", "device name or address")
	wait := fs.Duration("wait", 7*time.Second, "how long to look for the device by name")
	fs.Parse(args)
	if *to == "" || fs.NArg() == 0 {
		return errors.New("usage: nitrogo send -to DEVICE FILE|DIR...")
	}
	id, err := loadIdentity(common.name)
	if err != nil {
		return err
	}
	items, total, err := collectItems(fs.Args())
	if err != nil {
		return err
	}
	addr, err := resolveTarget(*to, id, common.broadcastPort, *wait)
	if err != nil {
		return err
	}
	log.Printf("sending %d item(s), %s, to %s", len(items), humanBytes(total), addr)
	if err := Send(addr, id.Name, items, total); err != nil {
		return err
	}
	log.Printf("transfer completed")
	return nil
}

func cmdID(args []string) error {
	fs, common := newFlagSet("id")
	fs.Parse(args)
	id, err := loadIdentity(common.name)
	if err != nil {
		return err
	}
	fmt.Printf("name: %s\nid:   %s\nos:   %s\n", id.Name, id.UUID, osName())
	return nil
}

// resolveTarget accepts "ip", "ip:port" or a device name.
func resolveTarget(to string, id Identity, broadcastPort int, wait time.Duration) (string, error) {
	if host, port, err := net.SplitHostPort(to); err == nil {
		if _, err := strconv.Atoi(port); err == nil {
			return net.JoinHostPort(host, port), nil
		}
	}
	if ip := net.ParseIP(to); ip != nil {
		return net.JoinHostPort(ip.String(), strconv.Itoa(defaultTransferPort)), nil
	}

	d, err := NewDiscovery(id, 0, broadcastPort)
	if err != nil {
		return "", err
	}
	defer d.Close()
	log.Printf("looking for %q...", to)
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		var matches []Peer
		for _, p := range d.Peers() {
			if strings.EqualFold(p.Name, to) || strings.HasPrefix(strings.Trim(p.UUID, "{}"), strings.Trim(to, "{}")) {
				matches = append(matches, p)
			}
		}
		if len(matches) == 1 {
			if matches[0].UsesTLS {
				return "", fmt.Errorf("%q has TLS enabled, which nitrogo does not support yet: disable TLS in its NitroShare settings", to)
			}
			return matches[0].Endpoint(), nil
		}
		if len(matches) > 1 {
			return "", fmt.Errorf("more than one device is called %q: use its address instead", to)
		}
		time.Sleep(250 * time.Millisecond)
	}
	return "", fmt.Errorf("device %q not found; try its IP address, e.g. -to 192.168.1.20", to)
}

func localIPv4s() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && ipn.IP.To4() != nil {
			out = append(out, ipn.IP.String())
		}
	}
	return out
}

// ---- identity ----

type Identity struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

func identityPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "nitrogo", "identity.json"), nil
}

// loadIdentity reads the device id and name, creating them on first run.
// A non-empty name overrides (and replaces) the saved one.
func loadIdentity(name string) (Identity, error) {
	var id Identity
	path, err := identityPath()
	if err != nil {
		return id, err
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &id)
	}
	changed := false
	if id.UUID == "" {
		id.UUID = newUUID()
		changed = true
	}
	if name != "" && name != id.Name {
		id.Name = name
		changed = true
	}
	if id.Name == "" {
		id.Name, _ = os.Hostname()
		if id.Name == "" {
			id.Name = "nitrogo"
		}
		changed = true
	}
	if changed {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
			data, _ := json.MarshalIndent(id, "", "  ")
			_ = os.WriteFile(path, data, 0o644)
		}
	}
	return id, nil
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("{%x-%x-%x-%x-%x}", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ---- progress output ----

type progress struct {
	mu         sync.Mutex
	label      string
	total, cur int64
	lastPct    int
	start      time.Time
}

func newProgress(label string, total int64) *progress {
	return &progress{label: label, total: total, lastPct: -1, start: time.Now()}
}

func (p *progress) add(n int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cur += n
	if p.total <= 0 {
		return
	}
	pct := int(p.cur * 100 / p.total)
	if pct != p.lastPct {
		p.lastPct = pct
		fmt.Fprintf(os.Stderr, "\r  %3d%%  %s / %s  %s", pct, humanBytes(p.cur), humanBytes(p.total), p.label)
	}
}

func (p *progress) done() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lastPct >= 0 {
		secs := time.Since(p.start).Seconds()
		rate := ""
		if secs > 0 {
			rate = fmt.Sprintf(", %s/s", humanBytes(int64(float64(p.cur)/secs)))
		}
		fmt.Fprintf(os.Stderr, "\r  %3d%%  %s / %s  %s%s\n", p.lastPct, humanBytes(p.cur), humanBytes(p.total), p.label, rate)
		p.lastPct = -1
	}
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
