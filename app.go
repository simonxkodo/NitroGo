package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"nitrogo/nitro"
)

// App is the service the frontend talks to. Its exported methods are
// callable from JavaScript as "main.App.<Method>".
type App struct {
	app *application.App
	win *application.WebviewWindow

	mu        sync.Mutex
	cfg       nitro.Config
	lang      string // resolved UI language
	disc      *nitro.Discovery
	port      int
	warnings  []warning
	onLang    func() // refreshes texts outside the window (tray menu)
	mobile    bool   // running on a phone (Android, iOS)
	savedIn   string // on phones: where received files go, for the user
	receiving *nitro.Port
	sweeping  bool                               // SearchNetwork is under way
	resolved  map[string]net.IP                  // manual peers given by name -> last address found
	pending   []string                           // files to send, waiting for the user to pick a device
	update    string                             // a newer version found on GitHub, "" if none
	notifier  *notifications.NotificationService // nil: no system notifications
	pendingAt time.Time                          // when files were last added to pending
	transfers map[string]*transferState
	order     []string
}

type transferState struct {
	view     TransferView
	cancel   context.CancelFunc // outgoing only
	answer   chan bool          // incoming, while waiting for the user
	lastEmit time.Time
}

// TransferView is what the frontend shows for a transfer.
type TransferView struct {
	ID       string   `json:"id"`
	Incoming bool     `json:"incoming"`
	Peer     string   `json:"peer"`
	Addr     string   `json:"addr"`
	Items    int      `json:"items"`
	Size     int64    `json:"size"`
	Done     int64    `json:"done"`
	State    string   `json:"state"` // waiting, running, done, error, refused, canceled
	Error    string   `json:"error,omitempty"`
	Files    []string `json:"files,omitempty"`
	Dir      string   `json:"dir,omitempty"` // download folder, for incoming transfers
	Started  int64    `json:"started"`
	// Began: when the data started to flow (after the receiver accepted);
	// Ended: when the transfer finished, in any way. Unix milliseconds.
	Began int64 `json:"began,omitempty"`
	Ended int64 `json:"ended,omitempty"`
	// IsText: the transfer carries text (NitroGo only), not files; Text is
	// the text received or sent, once the transfer is over.
	IsText bool   `json:"isText,omitempty"`
	Text   string `json:"text,omitempty"`
}

type PeerView struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	OS     string `json:"os"`
	Addr   string `json:"addr"`
	Manual string `json:"manual,omitempty"` // the saved address, if added by hand
	Online bool   `json:"online"`
	TLS    bool   `json:"tls"`
	// Tailscale: reached through a Tailscale network (100.64.0.0/10).
	Tailscale bool `json:"tailscale"`
}

type warning struct {
	key  string
	args []any
}

type InfoView struct {
	Mobile      bool   `json:"mobile"`   // phone: no folders, tray, start at login
	Platform    string `json:"platform"` // windows, darwin, linux, android, ios
	SavedIn     string `json:"savedIn"`  // on phones: where received files go
	Lang        string `json:"lang"`     // language in use
	Language    string `json:"language"` // setting: "" = automatic
	System      string `json:"system"`   // language "automatic" resolves to
	Name        string `json:"name"`
	UUID        string `json:"uuid"`
	OS          string `json:"os"`
	DownloadDir string `json:"downloadDir"`
	AutoAccept  bool   `json:"autoAccept"`
	// ConvertPhotos: iOS, convert picked photos and videos to JPEG / H.264.
	ConvertPhotos bool     `json:"convertPhotos"`
	AutoCopyText  bool     `json:"autoCopyText"`
	UpdateCheck   bool     `json:"updateCheck"`
	Notifications bool     `json:"notifications"`
	Update        string   `json:"update,omitempty"` // newer version available
	Autostart     bool     `json:"autostart"`
	Port          int      `json:"port"`
	Addresses     []string `json:"addresses"`
	Version       string   `json:"version"`
	Warnings      []string `json:"warnings"`
}

func NewApp() (*App, error) {
	cfg, err := nitro.LoadConfig()
	if err != nil {
		return nil, err
	}
	a := &App{cfg: cfg, mobile: isMobile(), lang: resolveLanguage(cfg.Language), transfers: map[string]*transferState{}}
	if a.mobile {
		// Phones have fixed places for received files; it is not a setting.
		a.cfg.DownloadDir, a.savedIn = mobileDownloadDir()
	}
	return a, nil
}

// t returns a text in the current UI language.
func (a *App) t(key string, args ...any) string {
	a.mu.Lock()
	lang := a.lang
	a.mu.Unlock()
	return message(lang, key, args...)
}

// start opens the network side: the transfer port, discovery and announces.
// Problems are reported as warnings in the UI, not as fatal errors.
func (a *App) start(ctx context.Context) {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", nitro.DefaultTransferPort))
	if err != nil {
		// Usually NitroShare is open on this computer. Any free port works:
		// it is announced to the other devices.
		ln, err = net.Listen("tcp", ":0")
		if err != nil {
			a.warn("warn.cannotReceive", err.Error())
			return
		}
		a.warn("warn.portBusy", nitro.DefaultTransferPort, ln.Addr().(*net.TCPAddr).Port)
	}
	a.port = ln.Addr().(*net.TCPAddr).Port

	d, err := nitro.NewDiscovery(a.cfg.UUID, a.cfg.Name, a.port, nitro.DefaultBroadcastPort)
	if err != nil {
		a.warn("warn.noDiscovery", err.Error())
	} else {
		if d.ListenErr != nil {
			a.warn("warn.noListen", d.ListenErr.Error())
		}
		a.mu.Lock()
		a.disc = d
		a.mu.Unlock()
		if dir, err := nitro.DataDir(); err == nil {
			d.Remember(filepath.Join(dir, "devices.json"))
		}
		go d.Announce(ctx)
		go a.probeManualPeers(ctx)
		if !a.mobile {
			go d.ProbeTailnet(ctx) // finds NitroGo on the Tailscale network, if any
		}
	}
	// Phones get their updates from the stores.
	if !a.mobile {
		go a.checkUpdates(ctx)
	}

	r := nitro.NewReceiver("")
	r.Dir = func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.cfg.DownloadDir
	}
	r.Confirm = a.confirmIncoming
	r.Progress = func(t nitro.Transfer, done int64) { a.progress(t.ID, done) }
	r.Finished = func(t nitro.Transfer, got nitro.Received, err error) {
		a.mu.Lock()
		if _, ok := a.transfers[t.ID]; !ok {
			// Failed before the header was read: nothing was shown yet.
			a.mu.Unlock()
			return
		}
		a.mu.Unlock()
		text := strings.Join(got.Texts, "\n\n")
		a.finishText(t.ID, got.Files, text, err)
		if err != nil {
			return
		}
		copied := text != "" && a.receivedText(t.Peer, text)
		a.notifyReceived(t.ID, t.Peer, got.Files, text, copied)
	}
	port := nitro.NewPort(ln)
	a.mu.Lock()
	a.receiving = port
	a.mu.Unlock()
	go func() {
		<-ctx.Done()
		port.Close()
	}()
	go port.Serve(r)
}

// goodbye tells the other devices that this one is going away.
func (a *App) goodbye() {
	a.mu.Lock()
	d := a.disc
	a.mu.Unlock()
	if d != nil {
		d.Pause()
	}
}

// SetVisible is called by the interface on an iPhone when the app leaves the
// screen and when it is back. iOS suspends it in between, and may close its
// ports without telling: open them again.
func (a *App) SetVisible(visible bool) {
	if runtime.GOOS != "ios" {
		return
	}
	if !visible {
		a.goodbye()
		return
	}
	a.mu.Lock()
	d, port := a.disc, a.receiving
	a.mu.Unlock()
	if port != nil {
		port.Reopen()
	}
	if d != nil {
		d.Resume()
	}
}

func (a *App) warn(key string, args ...any) {
	a.mu.Lock()
	a.warnings = append(a.warnings, warning{key, args})
	a.mu.Unlock()
}

// probeManualPeers pings the devices added by address, so that they learn
// about this one even when broadcast does not get through.
func (a *App) probeManualPeers(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		a.mu.Lock()
		addrs := slices.Clone(a.cfg.ManualPeers)
		d := a.disc
		a.mu.Unlock()
		for _, m := range addrs {
			if ip := a.resolveManual(ctx, m); ip != nil {
				d.Probe(ip)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// resolveManual returns the IPv4 address of a device added by hand, looking
// its name up when it was not given as an address (a Tailscale MagicDNS name,
// for instance). The result is remembered for Peers.
func (a *App) resolveManual(ctx context.Context, manual string) net.IP {
	hp, ok := nitro.ParseHost(manual)
	if !ok {
		return nil
	}
	host, _, _ := net.SplitHostPort(hp)
	ip := net.ParseIP(host)
	if ip == nil {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		addrs, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
		if err != nil || len(addrs) == 0 {
			return nil
		}
		ip = addrs[0]
	}
	a.mu.Lock()
	if a.resolved == nil {
		a.resolved = map[string]net.IP{}
	}
	a.resolved[manual] = ip
	a.mu.Unlock()
	return ip
}

// ---------- methods called from the frontend ----------

func (a *App) Info() InfoView {
	a.mu.Lock()
	defer a.mu.Unlock()
	warnings := make([]string, 0, len(a.warnings))
	for _, w := range a.warnings {
		warnings = append(warnings, message(a.lang, w.key, w.args...))
	}
	return InfoView{
		Mobile: a.mobile, Platform: runtime.GOOS, SavedIn: a.savedIn,
		Lang: a.lang, Language: a.cfg.Language, System: resolveLanguage(""),
		Name: a.cfg.Name, UUID: a.cfg.UUID, OS: nitro.OSName(),
		DownloadDir: a.cfg.DownloadDir, AutoAccept: a.cfg.AutoAccept,
		ConvertPhotos: a.cfg.ConvertPhotos, AutoCopyText: a.cfg.AutoCopyText,
		UpdateCheck: !a.cfg.NoUpdateCheck, Notifications: !a.cfg.NoNotifications, Update: a.update,
		Autostart: a.cfg.Autostart != nil && *a.cfg.Autostart,
		Port:      a.port, Addresses: nitro.LocalIPv4s(), Version: version,
		Warnings: warnings,
	}
}

func (a *App) Peers() []PeerView {
	a.mu.Lock()
	d := a.disc
	manual := slices.Clone(a.cfg.ManualPeers)
	resolved := make(map[string]net.IP, len(a.resolved))
	for k, v := range a.resolved {
		resolved[k] = v
	}
	a.mu.Unlock()

	out := []PeerView{}
	byEndpoint := map[string]int{} // "ip:port" -> index
	byIP := map[string]int{}       // "ip" -> index of the first device there
	if d != nil {
		for _, p := range d.Peers() {
			byEndpoint[p.Endpoint()] = len(out)
			if _, dup := byIP[p.Addr.String()]; !dup {
				byIP[p.Addr.String()] = len(out)
			}
			out = append(out, PeerView{
				Key: p.UUID, Name: p.Name, OS: p.OS, Addr: p.Endpoint(), Online: true, TLS: p.UsesTLS,
				Tailscale: nitro.IsTailscaleIP(p.Addr),
			})
		}
	}
	for _, m := range manual {
		hp, ok := nitro.ParseHost(m)
		if !ok {
			continue
		}
		// Is this device already in the list because it answered? Match the
		// exact address and port; or, when no port was typed, the address
		// alone (a device may announce another port than the default).
		host, port, _ := net.SplitHostPort(hp)
		ip := net.ParseIP(host)
		if ip == nil {
			ip = resolved[m]
		}
		found := -1
		if ip != nil {
			if i, ok := byEndpoint[net.JoinHostPort(ip.String(), port)]; ok {
				found = i
			} else if i, ok := byIP[ip.String()]; ok && !strings.Contains(m, ":") {
				found = i
			}
		}
		if found >= 0 {
			out[found].Manual = m // keep the discovered entry, but allow removal
			continue
		}
		out = append(out, PeerView{Key: "manual:" + m, Name: m, OS: "", Addr: hp, Manual: m,
			Tailscale: ip != nil && nitro.IsTailscaleIP(ip)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Online != out[j].Online {
			return out[i].Online
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// SearchNetwork asks each address of the local network whether NitroGo is
// there. It takes a few seconds and only runs when the user asks. On Android,
// which does not let us list the networks, the interface passes the Wi-Fi's
// (as "192.168.1.5/24"; "" when there is none).
func (a *App) SearchNetwork(wifi string) error {
	a.mu.Lock()
	d, busy := a.disc, a.sweeping
	a.sweeping = true
	a.mu.Unlock()
	if busy {
		return nil
	}
	defer func() {
		a.mu.Lock()
		a.sweeping = false
		a.mu.Unlock()
	}()
	var nets []*net.IPNet
	if runtime.GOOS != "android" {
		nets = nitro.SweepNets()
	} else if ip, n, err := net.ParseCIDR(wifi); err == nil {
		nets = append(nets, &net.IPNet{IP: ip, Mask: n.Mask})
	}
	if d == nil {
		return errors.New(a.t("err.cannotSearch"))
	}
	if err := d.Sweep(context.Background(), nets); err != nil {
		return errors.New(a.t("err.cannotSearch"))
	}
	return nil
}

func (a *App) AddManualPeer(addr string) error {
	hp, ok := nitro.ParseHost(addr)
	if !ok {
		return errors.New(a.t("err.badAddress"))
	}
	addr = strings.TrimSuffix(strings.TrimSpace(addr), ".")
	a.mu.Lock()
	defer a.mu.Unlock()
	if slices.Contains(a.cfg.ManualPeers, addr) {
		return nil
	}
	a.cfg.ManualPeers = append(a.cfg.ManualPeers, addr)
	if a.disc != nil {
		host, _, _ := net.SplitHostPort(hp)
		if ip := net.ParseIP(host); ip != nil {
			a.disc.Probe(ip)
		}
	}
	return nitro.SaveConfig(a.cfg)
}

func (a *App) RemoveManualPeer(addr string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.ManualPeers = slices.DeleteFunc(a.cfg.ManualPeers, func(m string) bool { return m == addr })
	return nitro.SaveConfig(a.cfg)
}

// SendPaths starts sending files or folders to a device and returns the
// transfer id.
func (a *App) SendPaths(peerKey string, paths []string) (string, error) {
	return a.send(peerKey, paths, false)
}

// send starts a transfer. With discard, the files are deleted once the
// transfer ends: on phones the file picker hands over temporary copies.
func (a *App) send(peerKey string, paths []string, discard bool) (string, error) {
	cleanup := func() {
		if discard {
			discardPickedFiles(paths)
		}
	}
	if len(paths) == 0 {
		return "", errors.New(a.t("err.nothingToSend"))
	}
	target, err := a.target(peerKey)
	if err != nil {
		cleanup()
		return "", err
	}
	items, total, err := nitro.CollectItems(paths)
	if err != nil {
		cleanup()
		return "", err
	}
	return a.startSend(target, items, total, "", cleanup), nil
}

// SendText sends a text. NitroGo shows it, with buttons to copy it and to
// open its link; NitroShare saves it as a .txt file.
func (a *App) SendText(peerKey, text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", errors.New(a.t("err.noText"))
	}
	if len(text) > nitro.MaxText {
		return "", errors.New(a.t("err.textTooLong"))
	}
	target, err := a.target(peerKey)
	if err != nil {
		return "", err
	}
	it, err := nitro.TextItem(text, time.Now())
	if err != nil {
		return "", err
	}
	return a.startSend(target, []nitro.Item{it}, int64(len(text)), text, func() {}), nil
}

// ClipboardText returns the text on the clipboard ("" if there is none).
func (a *App) ClipboardText() string {
	text, _ := a.app.Clipboard.Text()
	return text
}

// CopyText puts the text of a transfer on the clipboard.
func (a *App) CopyText(id string) bool {
	a.mu.Lock()
	t := a.transfers[id]
	text := ""
	if t != nil {
		text = t.view.Text
	}
	a.mu.Unlock()
	return text != "" && a.app.Clipboard.SetText(text)
}

// OpenLink opens a web address found in a text. Only http and https: a
// text from someone else must not start other programs.
func (a *App) OpenLink(link string) error {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New(a.t("err.badLink"))
	}
	if a.mobile {
		application.Mobile.OpenURL(u.String())
		return nil
	}
	return a.app.Browser.OpenURL(u.String())
}

// SetUpdateCheck turns the daily check for a newer version on or off.
func (a *App) SetUpdateCheck(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.NoUpdateCheck = !on
	if !on {
		a.update = ""
	}
	return nitro.SaveConfig(a.cfg)
}

func (a *App) SetAutoCopyText(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.AutoCopyText = on
	return nitro.SaveConfig(a.cfg)
}

// receivedText copies a received text, if so set, and tells the frontend.
// It reports whether the text was copied.
func (a *App) receivedText(peer, text string) bool {
	a.mu.Lock()
	auto := a.cfg.AutoCopyText
	a.mu.Unlock()
	copied := auto && a.app != nil && a.app.Clipboard.SetText(text)
	if a.app != nil {
		a.app.Event.Emit("text", map[string]any{"peer": peer, "copied": copied})
	}
	return copied
}

// SetWindowColour sets the colour of the window behind the page. On phones
// it shows around the page (under the status bar and the home indicator):
// the frontend passes its own background, which follows the light or dark
// theme.
func (a *App) SetWindowColour(r, g, b int) {
	if a.win != nil {
		a.win.SetBackgroundColour(application.NewRGB(uint8(r), uint8(g), uint8(b)))
	}
}

// SetNotifications turns system notifications for received items on or off.
func (a *App) SetNotifications(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.NoNotifications = !on
	return nitro.SaveConfig(a.cfg)
}

// target finds a device by its key, ready to receive.
func (a *App) target(peerKey string) (*PeerView, error) {
	var target *PeerView
	for _, p := range a.Peers() {
		if p.Key == peerKey {
			target = &p
			break
		}
	}
	if target == nil {
		return nil, errors.New(a.t("err.peerGone"))
	}
	if target.TLS {
		return nil, errors.New(a.t("err.peerTLS", target.Name))
	}
	return target, nil
}

// startSend starts sending items; text is set when they are a text.
func (a *App) startSend(target *PeerView, items []nitro.Item, total int64, text string, cleanup func()) string {
	ctx, cancel := context.WithCancel(context.Background())
	id := fmt.Sprintf("out%d", time.Now().UnixNano())
	a.mu.Lock()
	name := a.cfg.Name
	a.addLocked(&transferState{cancel: cancel, view: TransferView{
		ID: id, Peer: target.Name, Addr: target.Addr, Items: len(items), Size: total,
		State: "running", Started: time.Now().UnixMilli(), Began: time.Now().UnixMilli(),
		IsText: text != "", Text: text,
	}})
	a.mu.Unlock()
	a.emit(id, true)

	go func() {
		defer cancel()
		err := nitro.Send(ctx, target.Addr, name, items, total, func(done int64) { a.progress(id, done) })
		cleanup()
		a.finish(id, nil, err)
	}()
	return id
}

// ChooseAndSend shows a file (or folder) picker and sends the selection.
func (a *App) ChooseAndSend(peerKey string, folders bool) (string, error) {
	d := a.app.Dialog.OpenFile().AttachToWindow(a.win).CanCreateDirectories(false)
	if folders {
		d.CanChooseDirectories(true).CanChooseFiles(false).SetTitle(a.t("dlg.chooseFolders"))
	} else {
		d.CanChooseFiles(true).CanChooseDirectories(false).SetTitle(a.t("dlg.chooseFiles"))
	}
	paths, err := d.PromptForMultipleSelection()
	if err != nil || len(paths) == 0 {
		return "", nil // closed without choosing
	}
	return a.send(peerKey, paths, a.mobile)
}

// ChoosePhotosAndSend shows the photo and video picker (iOS, where the
// file picker does not reach the photo library) and sends the selection.
func (a *App) ChoosePhotosAndSend(peerKey string) (string, error) {
	a.mu.Lock()
	convert := a.cfg.ConvertPhotos
	a.mu.Unlock()
	paths, err := pickPhotos(convert)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil // closed without choosing
	}
	return a.send(peerKey, paths, true)
}

func (a *App) Transfers() []TransferView {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]TransferView, 0, len(a.order))
	for _, id := range a.order {
		out = append(out, a.transfers[id].view)
	}
	return out
}

func (a *App) Cancel(id string) {
	a.mu.Lock()
	t := a.transfers[id]
	a.mu.Unlock()
	if t == nil {
		return
	}
	if t.cancel != nil {
		t.cancel()
	}
	if t.answer != nil {
		a.Respond(id, false)
	}
}

// Respond answers an incoming transfer that is waiting for confirmation.
func (a *App) Respond(id string, accept bool) {
	a.mu.Lock()
	t := a.transfers[id]
	var ch chan bool
	if t != nil && t.answer != nil {
		ch, t.answer = t.answer, nil
	}
	a.mu.Unlock()
	if ch != nil {
		ch <- accept
	}
}

// ClearFinished removes completed and failed transfers from the list.
func (a *App) ClearFinished() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.order = slices.DeleteFunc(a.order, func(id string) bool {
		switch a.transfers[id].view.State {
		case "waiting", "running":
			return false
		}
		delete(a.transfers, id)
		return true
	})
}

func (a *App) SetName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New(a.t("err.emptyName"))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Name = name
	if a.disc != nil {
		a.disc.SetName(name)
	}
	return nitro.SaveConfig(a.cfg)
}

// SetLanguage sets the UI language: "en", "it", or "" for the system one.
func (a *App) SetLanguage(lang string) error {
	if lang != "" && !isSupported(lang) {
		return fmt.Errorf("unsupported language %q", lang)
	}
	a.mu.Lock()
	a.cfg.Language = lang
	a.lang = resolveLanguage(lang)
	err := nitro.SaveConfig(a.cfg)
	refresh := a.onLang
	a.mu.Unlock()
	if refresh != nil {
		refresh()
	}
	return err
}

// initAutostart turns on start at login the first time the app runs, and
// refreshes the registration on every start (the app may have been moved).
func (a *App) initAutostart() {
	if a.mobile {
		return // phones have no start at login
	}
	a.mu.Lock()
	if a.cfg.Autostart == nil {
		on := true
		a.cfg.Autostart = &on
		_ = nitro.SaveConfig(a.cfg)
	}
	on := *a.cfg.Autostart
	a.mu.Unlock()
	if on {
		if err := setAutostart(a.app, true); err != nil {
			a.warn("warn.autostart", err.Error())
		}
	}
}

// SetAutostart turns start at login on or off.
func (a *App) SetAutostart(on bool) error {
	if err := setAutostart(a.app, on); err != nil {
		return errors.New(a.t("warn.autostart", err.Error()))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Autostart = &on
	return nitro.SaveConfig(a.cfg)
}

// SetConvertPhotos chooses whether photos and videos picked on iOS are sent
// converted to JPEG and H.264 (true) or as the originals (false, default).
func (a *App) SetConvertPhotos(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.ConvertPhotos = on
	return nitro.SaveConfig(a.cfg)
}

func (a *App) SetAutoAccept(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.AutoAccept = on
	return nitro.SaveConfig(a.cfg)
}

// ChooseDownloadDir lets the user pick the folder for received files.
func (a *App) ChooseDownloadDir() (string, error) {
	a.mu.Lock()
	cur := a.cfg.DownloadDir
	a.mu.Unlock()
	dir, err := a.app.Dialog.OpenFile().AttachToWindow(a.win).
		CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).
		SetDirectory(cur).SetTitle(a.t("dlg.downloadDir")).PromptForSingleSelection()
	if err != nil || dir == "" {
		return cur, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.DownloadDir = dir
	return dir, nitro.SaveConfig(a.cfg)
}

func (a *App) OpenDownloadDir() error {
	a.mu.Lock()
	dir := a.cfg.DownloadDir
	a.mu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if a.mobile {
		// iOS: the Files app opens a folder through this URL scheme. On
		// Android there is no equivalent; the interface says where files are.
		if runtime.GOOS == "ios" {
			// The Files app knows the folder by its real path: /var is a
			// link to /private/var.
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				dir = real
			}
			application.Mobile.OpenURL("shareddocuments://" + (&url.URL{Path: dir}).EscapedPath())
		}
		return nil
	}
	return openInFileManager(dir)
}

// ShowTransfer shows what a transfer received: on iOS in the system preview
// (photos, videos, documents, with Share to save them to Photos or Files),
// elsewhere the folder, in the file manager.
func (a *App) ShowTransfer(id string) error {
	a.mu.Lock()
	var files []string
	if t := a.transfers[id]; t != nil {
		files = slices.Clone(t.view.Files)
	}
	a.mu.Unlock()
	if len(files) == 0 {
		return a.OpenDownloadDir()
	}
	if canPreview {
		// Files deleted or moved since (from the Files app): skip them.
		var there []string
		for _, f := range files {
			if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() {
				there = append(there, f)
			}
		}
		if len(there) > 0 {
			return previewFiles(there)
		}
		return a.OpenDownloadDir()
	}
	return a.ShowFile(files[0])
}

// ShowFile opens the folder that contains a received file.
func (a *App) ShowFile(path string) error {
	if a.mobile {
		return a.OpenDownloadDir()
	}
	return openInFileManager(filepath.Dir(path))
}

// SetSystemLanguage tells the Go side the system language seen by the web
// view (navigator.language). Only phones need it: there the Go side cannot
// ask the system. It returns the language now in use.
func (a *App) SetSystemLanguage(tag string) string {
	a.mu.Lock()
	if a.mobile && normalizeLanguage(tag) != "" {
		systemLanguageHint = tag
		a.lang = resolveLanguage(a.cfg.Language)
	}
	lang := a.lang
	a.mu.Unlock()
	return lang
}

// keepAwake stops a phone from sleeping while files are moving: a sleeping
// phone suspends the app and breaks the transfer. No-op on computers.
func (a *App) keepAwake() {
	if !a.mobile {
		return
	}
	a.mu.Lock()
	active := false
	for _, t := range a.transfers {
		if t.view.State == "running" || t.view.State == "waiting" {
			active = true
			break
		}
	}
	a.mu.Unlock()
	application.Mobile.SetKeepAwake(active)
}

// ---------- transfer bookkeeping ----------

func (a *App) addLocked(t *transferState) {
	a.transfers[t.view.ID] = t
	a.order = append([]string{t.view.ID}, a.order...) // newest first
}

func (a *App) confirmIncoming(t nitro.Transfer) bool {
	a.mu.Lock()
	auto := a.cfg.AutoAccept
	st := &transferState{view: TransferView{
		ID: t.ID, Incoming: true, Peer: t.Peer, Addr: t.Addr, Items: t.Items, Size: t.Size,
		State: "running", Started: time.Now().UnixMilli(), Dir: a.cfg.DownloadDir,
		IsText: t.Text,
	}}
	if auto {
		st.view.Began = st.view.Started
	} else {
		st.view.State = "waiting"
		st.answer = make(chan bool, 1)
	}
	a.addLocked(st)
	answer := st.answer
	a.mu.Unlock()
	a.emit(t.ID, true)
	if auto {
		return true
	}

	a.showWindow()
	var ok bool
	select {
	case ok = <-answer:
	case <-time.After(2 * time.Minute):
		a.mu.Lock()
		st.answer = nil
		a.mu.Unlock()
	}
	a.mu.Lock()
	if ok {
		st.view.State = "running"
		st.view.Began = time.Now().UnixMilli()
	}
	a.mu.Unlock()
	a.emit(t.ID, true)
	return ok
}

func (a *App) progress(id string, done int64) {
	a.mu.Lock()
	t := a.transfers[id]
	if t != nil {
		t.view.Done = done
	}
	a.mu.Unlock()
	a.emit(id, false)
}

func (a *App) finish(id string, files []string, err error) {
	a.finishText(id, files, "", err)
}

// finishText ends a transfer; text is what was received, if any.
func (a *App) finishText(id string, files []string, text string, err error) {
	a.mu.Lock()
	t := a.transfers[id]
	if t == nil {
		a.mu.Unlock()
		return
	}
	t.answer = nil
	t.view.Files = files
	if text != "" {
		t.view.Text = text
	}
	t.view.Ended = time.Now().UnixMilli()
	var re *nitro.RemoteError
	var ce *nitro.ConnectError
	switch {
	case err == nil:
		t.view.State, t.view.Done = "done", t.view.Size
	case errors.Is(err, nitro.ErrRefused):
		t.view.State = "refused"
	case errors.Is(err, nitro.ErrCanceled):
		t.view.State = "canceled"
	case errors.As(err, &re) && re.Message == nitro.ErrRefused.Error():
		t.view.State, t.view.Error = "refused", message(a.lang, "err.refusedByPeer")
	case errors.As(err, &re) && re.Message == nitro.ErrCanceled.Error():
		t.view.State, t.view.Error = "canceled", message(a.lang, "err.canceledByPeer")
	case errors.As(err, &ce):
		log.Printf("sending: %v", err)
		t.view.State, t.view.Error = "error", message(a.lang, "err.cannotConnect", t.view.Peer)
	default:
		t.view.State, t.view.Error = "error", err.Error()
	}
	a.mu.Unlock()
	a.emit(id, true)
}

// emit sends a transfer update to the frontend; progress updates are
// limited to about ten per second per transfer.
func (a *App) emit(id string, force bool) {
	if force {
		a.keepAwake() // a transfer started, finished or is waiting
	}
	a.mu.Lock()
	t := a.transfers[id]
	if t == nil || (!force && time.Since(t.lastEmit) < 100*time.Millisecond) {
		a.mu.Unlock()
		return
	}
	t.lastEmit = time.Now()
	v := t.view
	a.mu.Unlock()
	if a.app != nil {
		a.app.Event.Emit("transfer", v)
	}
}

func (a *App) showWindow() {
	if a.win == nil {
		return
	}
	a.win.Show()
	a.win.UnMinimise()
	a.win.Focus()
}

func openInFileManager(dir string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	case "windows":
		cmd = exec.Command("explorer", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	return cmd.Start()
}
