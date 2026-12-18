// nitrogo is the command-line version of NitroGo, compatible with
// NitroShare 0.3.x: it finds NitroShare devices on the local network and
// sends and receives files with them.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"time"

	"nitrogo/nitro"
)

var version = "dev"

const usage = `nitrogo - file transfer compatible with NitroShare 0.3.x

Usage:
  nitrogo receive [-dir DIR] [-port N]      wait for files and announce this device
  nitrogo peers   [-wait 6s]                list the devices on the network
  nitrogo send    -to DEVICE FILE|DIR...    send files to a device
  nitrogo send    -to DEVICE -text TEXT     send text ("-text -": from standard input)
  nitrogo id                                show this device's name and id
  nitrogo version

DEVICE is a device name as shown by "peers", an address such as
192.168.1.20 or 192.168.1.20:40818 (works even when broadcast is blocked),
or a host name such as a Tailscale MagicDNS name.

Common options:
  -name NAME          device name shown to others (saved for next time)
  -broadcast-port N   discovery port (default 40816)

Settings are shared with the NitroGo app.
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
	case "version", "-version", "--version":
		fmt.Println("nitrogo", version)
		return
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
	fs.IntVar(&c.broadcastPort, "broadcast-port", nitro.DefaultBroadcastPort, "discovery UDP port")
	return fs, c
}

// loadConfig loads the shared settings, saving a new name if one was given.
func loadConfig(name string) (nitro.Config, error) {
	cfg, err := nitro.LoadConfig()
	if err != nil {
		return cfg, err
	}
	if name != "" && name != cfg.Name {
		cfg.Name = name
		if err := nitro.SaveConfig(cfg); err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

func newDiscovery(cfg nitro.Config, transferPort, broadcastPort int) (*nitro.Discovery, error) {
	d, err := nitro.NewDiscovery(cfg.UUID, cfg.Name, transferPort, broadcastPort)
	if err != nil {
		return nil, err
	}
	if d.ListenErr != nil {
		log.Printf("warning: %v; other devices will not be seen", d.ListenErr)
	}
	return d, nil
}

func cmdReceive(args []string) error {
	fs, common := newFlagSet("receive")
	dir := fs.String("dir", "", "where received files are saved (default: from settings, ~/Downloads/NitroGo)")
	port := fs.Int("port", nitro.DefaultTransferPort, "TCP port for incoming transfers")
	quiet := fs.Bool("no-announce", false, "do not announce this device on the network")
	fs.Parse(args)

	cfg, err := loadConfig(common.name)
	if err != nil {
		return err
	}
	if *dir == "" {
		*dir = cfg.DownloadDir
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", *port))
	if err != nil {
		return fmt.Errorf("cannot listen on TCP port %d: %w", *port, err)
	}
	actualPort := ln.Addr().(*net.TCPAddr).Port

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if !*quiet {
		d, err := newDiscovery(cfg, actualPort, common.broadcastPort)
		if err != nil {
			return err
		}
		defer d.Close()
		go d.Announce(ctx)
	}

	log.Printf("%q is ready to receive on port %d", cfg.Name, actualPort)
	log.Printf("files will be saved in %s", *dir)
	for _, ip := range nitro.LocalIPv4s() {
		log.Printf("  reachable at %s", ip)
	}
	log.Printf("press Ctrl+C to stop")
	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	r := nitro.NewReceiver(*dir)
	bars := sync.Map{}
	r.Confirm = func(t nitro.Transfer) bool {
		log.Printf("receiving %d item(s), %s, from %q (%s)", t.Items, nitro.HumanBytes(t.Size), t.Peer, t.Addr)
		bars.Store(t.ID, newProgress("from "+t.Peer, t.Size))
		return true
	}
	r.Progress = func(t nitro.Transfer, done int64) {
		if p, ok := bars.Load(t.ID); ok {
			p.(*progress).set(done)
		}
	}
	r.Finished = func(t nitro.Transfer, got nitro.Received, err error) {
		if p, ok := bars.LoadAndDelete(t.ID); ok {
			p.(*progress).done()
		}
		if err != nil {
			log.Printf("transfer from %s failed: %v", t.Addr, err)
			return
		}
		for _, f := range got.Files {
			log.Printf("  saved %s", f)
		}
		// Texts go to standard output, so that they can be piped.
		for _, text := range got.Texts {
			log.Printf("  text from %q:", t.Peer)
			fmt.Println(text)
		}
	}
	return r.Serve(ln)
}

func cmdPeers(args []string) error {
	fs, common := newFlagSet("peers")
	wait := fs.Duration("wait", 6*time.Second, "how long to listen")
	fs.Parse(args)

	cfg, err := loadConfig(common.name)
	if err != nil {
		return err
	}
	d, err := newDiscovery(cfg, 0, common.broadcastPort)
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
	text := fs.String("text", "", `text to send instead of files ("-": read it from standard input)`)
	wait := fs.Duration("wait", 7*time.Second, "how long to look for the device by name")
	fs.Parse(args)
	if *to == "" || (fs.NArg() == 0) == (*text == "") {
		return errors.New("usage: nitrogo send -to DEVICE FILE|DIR...   or   nitrogo send -to DEVICE -text TEXT")
	}
	cfg, err := loadConfig(common.name)
	if err != nil {
		return err
	}
	var items []nitro.Item
	var total int64
	if *text != "" {
		s := *text
		if s == "-" {
			data, err := io.ReadAll(io.LimitReader(os.Stdin, nitro.MaxText+1))
			if err != nil {
				return err
			}
			s = string(data)
		}
		it, err := nitro.TextItem(s, time.Now())
		if err != nil {
			return err
		}
		items, total = []nitro.Item{it}, int64(len(s))
	} else if items, total, err = nitro.CollectItems(fs.Args()); err != nil {
		return err
	}
	addr, err := resolveTarget(*to, cfg, common.broadcastPort, *wait)
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	log.Printf("sending %d item(s), %s, to %s", len(items), nitro.HumanBytes(total), addr)
	bar := newProgress("to "+addr, total)
	err = nitro.Send(ctx, addr, cfg.Name, items, total, bar.set)
	bar.done()
	if err != nil {
		return err
	}
	log.Printf("transfer completed")
	return nil
}

func cmdID(args []string) error {
	fs, common := newFlagSet("id")
	fs.Parse(args)
	cfg, err := loadConfig(common.name)
	if err != nil {
		return err
	}
	path, _ := nitro.ConfigPath()
	fmt.Printf("name:     %s\nid:       %s\nos:       %s\ndownload: %s\nsettings: %s\n",
		cfg.Name, cfg.UUID, nitro.OSName(), cfg.DownloadDir, path)
	return nil
}

// resolveTarget accepts "ip", "ip:port" or a device name.
func resolveTarget(to string, cfg nitro.Config, broadcastPort int, wait time.Duration) (string, error) {
	if addr, ok := nitro.ParseAddr(to); ok {
		return addr, nil
	}
	d, err := newDiscovery(cfg, 0, broadcastPort)
	if err != nil {
		return "", err
	}
	defer d.Close()
	log.Printf("looking for %q...", to)
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		var matches []nitro.Peer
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
	// Not a device seen on the network: maybe a host name, such as a
	// Tailscale MagicDNS name.
	if addr, ok := nitro.ParseHost(to); ok {
		host, _, _ := net.SplitHostPort(addr)
		if _, err := net.LookupHost(host); err == nil {
			return addr, nil
		}
	}
	return "", fmt.Errorf("device %q not found; try its IP address, e.g. -to 192.168.1.20", to)
}

// ---- progress output ----

type progress struct {
	mu      sync.Mutex
	label   string
	total   int64
	cur     int64
	lastPct int
	start   time.Time
}

func newProgress(label string, total int64) *progress {
	return &progress{label: label, total: total, lastPct: -1, start: time.Now()}
}

func (p *progress) set(done int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cur = done
	if p.total <= 0 {
		return
	}
	pct := int(p.cur * 100 / p.total)
	if pct != p.lastPct {
		p.lastPct = pct
		rate := ""
		// Average since the start: after 2 seconds it is a fair estimate.
		if secs := time.Since(p.start).Seconds(); secs >= 2 && p.cur > 0 {
			speed := float64(p.cur) / secs
			// Rounded up: better to finish early than late.
			left := time.Duration(math.Ceil(float64(p.total-p.cur)/speed)) * time.Second
			rate = fmt.Sprintf("  %s/s, %s left", nitro.HumanBytes(int64(speed)), shortDuration(left))
		}
		// Pad with spaces: the line is rewritten in place and may get shorter.
		fmt.Fprintf(os.Stderr, "\r  %3d%%  %s / %s  %s%s    ", pct, nitro.HumanBytes(p.cur), nitro.HumanBytes(p.total), p.label, rate)
	}
}

// shortDuration writes 8s, 4m10s, 1h5m.
func shortDuration(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

func (p *progress) done() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lastPct >= 0 {
		rate := ""
		if secs := time.Since(p.start).Seconds(); secs > 0 {
			rate = fmt.Sprintf(", %s/s", nitro.HumanBytes(int64(float64(p.cur)/secs)))
		}
		fmt.Fprintf(os.Stderr, "\r  %3d%%  %s / %s  %s%s\n", p.lastPct, nitro.HumanBytes(p.cur), nitro.HumanBytes(p.total), p.label, rate)
		p.lastPct = -1
	}
}
