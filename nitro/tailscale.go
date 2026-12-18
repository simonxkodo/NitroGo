package nitro

// Devices on a Tailscale network (tailnet).
//
// Tailscale is a point-to-point VPN: broadcast does not cross it, so the
// usual discovery finds nothing there. On computers NitroGo asks the
// Tailscale client which devices are online and pings each one directly; a
// device running NitroGo answers and shows up like any other. Phones cannot
// ask Tailscale (apps are sandboxed), but they answer the pings of a
// computer, so they see it and it sees them.

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// TailnetPeer is another device of the tailnet, as Tailscale reports it.
type TailnetPeer struct {
	Name   string // host name
	IP     net.IP // its Tailscale IPv4 address
	OS     string
	Online bool
}

// tailscaleRange is the address block Tailscale assigns devices from.
var tailscaleRange = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// IsTailscaleIP reports whether ip is a Tailscale address (100.64.0.0/10).
func IsTailscaleIP(ip net.IP) bool {
	ip4 := ip.To4()
	return ip4 != nil && tailscaleRange.Contains(ip4)
}

// tailscaleBinary finds the Tailscale command-line client, or returns "".
func tailscaleBinary() string {
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p
	}
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		// Both the App Store and the standalone app carry the CLI inside.
		candidates = []string{"/Applications/Tailscale.app/Contents/MacOS/Tailscale"}
	case "windows":
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			if dir := os.Getenv(env); dir != "" {
				candidates = append(candidates, filepath.Join(dir, "Tailscale", "tailscale.exe"))
			}
		}
	default:
		candidates = []string{"/usr/bin/tailscale", "/usr/local/bin/tailscale", "/usr/sbin/tailscale"}
	}
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return ""
}

// ErrNoTailscale means Tailscale is not installed or not running.
var ErrNoTailscale = errors.New("tailscale is not available")

// TailnetPeers asks the local Tailscale client for the other devices of the
// tailnet. It returns ErrNoTailscale when there is no client to ask.
func TailnetPeers(ctx context.Context) ([]TailnetPeer, error) {
	if runtime.GOOS == "android" || runtime.GOOS == "ios" {
		return nil, ErrNoTailscale // apps cannot talk to the Tailscale app
	}
	bin := tailscaleBinary()
	if bin == "" {
		return nil, ErrNoTailscale
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "status", "--json")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, ErrNoTailscale
	}
	return parseTailscaleStatus(out)
}

// parseTailscaleStatus reads the output of "tailscale status --json".
func parseTailscaleStatus(data []byte) ([]TailnetPeer, error) {
	var st struct {
		BackendState string
		Peer         map[string]struct {
			HostName     string
			DNSName      string
			OS           string
			TailscaleIPs []string
			Online       bool
		}
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	if st.BackendState != "" && st.BackendState != "Running" {
		return nil, ErrNoTailscale // installed but stopped or logged out
	}
	var out []TailnetPeer
	for _, p := range st.Peer {
		var ip net.IP
		for _, a := range p.TailscaleIPs {
			if parsed := net.ParseIP(a); parsed != nil && parsed.To4() != nil {
				ip = parsed.To4()
				break
			}
		}
		if ip == nil {
			continue
		}
		name := p.HostName
		if name == "" {
			name = strings.SplitN(p.DNSName, ".", 2)[0]
		}
		out = append(out, TailnetPeer{Name: name, IP: ip, OS: p.OS, Online: p.Online})
	}
	return out, nil
}

const (
	tailnetRefresh   = 30 * time.Second // how often Tailscale is asked for its devices
	tailnetTick      = 10 * time.Second // ping rhythm for devices that run NitroGo
	tailnetIdleProbe = 60 * time.Second // ping rhythm for devices that never answered
)

// ProbeTailnet pings the online devices of the tailnet until ctx is done, so
// that those running NitroGo appear in Peers. Devices that have answered are
// pinged every 10 seconds; the others once a minute, to leave idle devices
// (phones above all) alone. It does nothing where Tailscale is not available.
func (d *Discovery) ProbeTailnet(ctx context.Context) {
	var peers []TailnetPeer
	var refreshed time.Time
	t := time.NewTicker(tailnetTick)
	defer t.Stop()
	for {
		if time.Since(refreshed) >= tailnetRefresh {
			refreshed = time.Now()
			if p, err := TailnetPeers(ctx); err == nil {
				peers = p
			} else {
				peers = nil
			}
		}
		for _, p := range peers {
			if !p.Online {
				continue
			}
			if d.Knows(p.IP) || time.Since(d.LastProbed(p.IP)) >= tailnetIdleProbe {
				d.Probe(p.IP)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
