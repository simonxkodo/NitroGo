package main

import (
	"context"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// System notifications (Notification Center on macOS, toasts on Windows,
// the desktop's notifications on Linux) when something is received while
// the window is not in front. Clicking one opens the window.

// notifyService wraps the Wails notification service so that a failure to
// start it (no D-Bus session, a locked registry) only turns notifications
// off: the Wails service would stop the whole app.
type notifyService struct {
	a  *App
	ns *notifications.NotificationService
}

func newNotifyService(a *App) *notifyService {
	return &notifyService{a: a, ns: notifications.New()}
}

func (s *notifyService) ServiceName() string { return "nitrogo-notifications" }

func (s *notifyService) ServiceStartup(ctx context.Context, opts application.ServiceOptions) error {
	if err := s.ns.ServiceStartup(ctx, opts); err != nil {
		log.Printf("notifications not available: %v", err)
		return nil
	}
	s.ns.OnNotificationResponse(func(r notifications.NotificationResult) {
		if r.Error == nil {
			s.a.showWindow()
		}
	})
	s.a.mu.Lock()
	s.a.notifier = s.ns
	s.a.mu.Unlock()
	return nil
}

func (s *notifyService) ServiceShutdown() error {
	s.a.mu.Lock()
	started := s.a.notifier != nil
	s.a.mu.Unlock()
	if started {
		return s.ns.ServiceShutdown()
	}
	return nil
}

// notifyAuth asks for permission once (macOS shows its question the first
// time a notification is about to be sent, not at start).
var notifyAuth = struct {
	sync.Mutex
	asked, ok bool
}{}

func (a *App) notificationsAllowed(ns *notifications.NotificationService) bool {
	notifyAuth.Lock()
	defer notifyAuth.Unlock()
	if notifyAuth.asked {
		return notifyAuth.ok
	}
	ok, err := ns.CheckNotificationAuthorization()
	if err == nil && !ok {
		ok, err = ns.RequestNotificationAuthorization()
	}
	if err != nil {
		log.Printf("notification permission: %v", err)
		return false // asked again next time
	}
	notifyAuth.asked, notifyAuth.ok = true, ok
	return ok
}

// notifyReceived shows a notification for a finished incoming transfer,
// unless the window is in front (it shows the transfer itself) or the
// user turned them off.
func (a *App) notifyReceived(id, peer string, files []string, text string, copied bool) {
	a.mu.Lock()
	ns, off, lang := a.notifier, a.cfg.NoNotifications, a.lang
	a.mu.Unlock()
	if ns == nil || off || (len(files) == 0 && text == "") {
		return
	}
	if a.win != nil && a.win.IsVisible() && a.win.IsFocused() {
		return
	}
	opts := notifications.NotificationOptions{ID: "nitrogo-" + id}
	switch {
	case text != "" && copied:
		opts.Title, opts.Body = message(lang, "notify.textCopied", peer), preview(text, 200)
	case text != "":
		opts.Title, opts.Body = message(lang, "notify.text", peer), preview(text, 200)
	default:
		if len(files) == 1 {
			opts.Title = message(lang, "notify.file", peer)
		} else {
			opts.Title = message(lang, "notify.files", len(files), peer)
		}
		opts.Body = fileList(files, 3, lang)
	}
	go func() {
		if !a.notificationsAllowed(ns) {
			return
		}
		if err := ns.SendNotification(opts); err != nil {
			log.Printf("notification: %v", err)
		}
	}()
}

// preview: the beginning of a text, on one line.
func preview(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:max])) + "…"
}

// fileList: "a.jpg, b.pdf and 4 more".
func fileList(files []string, max int, lang string) string {
	if len(files) == max+1 {
		max++ // "and 1 more" says less than the name itself
	}
	names := make([]string, 0, max)
	for i, f := range files {
		if i == max {
			break
		}
		names = append(names, filepath.Base(f))
	}
	s := strings.Join(names, ", ")
	if n := len(files) - len(names); n > 0 {
		s += message(lang, "notify.more", n)
	}
	return s
}
