package nitro

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// ErrCanceled is returned by Send when its context is canceled.
var ErrCanceled = errors.New("transfer was canceled")

// Item is a file, directory or text to send.
type Item struct {
	abs   string // path on disk
	name  string // relative name sent on the wire, "/"-separated
	isDir bool
	size  int64
	mtime time.Time
	text  []byte // for a text item: its content (abs is empty)
}

// TextItem makes an item of text. A NitroGo receiver shows it; NitroShare
// saves it as a .txt file named after the moment it was sent.
func TextItem(text string, now time.Time) (Item, error) {
	if text == "" {
		return Item{}, errors.New("empty text")
	}
	if len(text) > MaxText {
		return Item{}, fmt.Errorf("text too long (%s, at most %s)", HumanBytes(int64(len(text))), HumanBytes(MaxText))
	}
	return Item{
		name:  "Text " + now.Format("2006-01-02 15.04.05") + ".txt",
		size:  int64(len(text)),
		mtime: now,
		text:  []byte(text),
	}, nil
}

// CollectItems expands paths the same way NitroShare does: a file is sent by
// its base name, a directory is sent with its own name as the first path
// component. Symbolic links and special files are skipped.
func CollectItems(paths []string) ([]Item, int64, error) {
	var items []Item
	var total int64
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, 0, err
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, 0, err
		}
		if !info.IsDir() {
			items = append(items, Item{abs: abs, name: filepath.Base(abs), size: info.Size(), mtime: info.ModTime()})
			total += info.Size()
			continue
		}
		parent := filepath.Dir(abs)
		err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type()&fs.ModeSymlink != 0 {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(parent, path)
			if err != nil {
				return err
			}
			it := Item{abs: path, name: filepath.ToSlash(rel), isDir: d.IsDir(), mtime: info.ModTime()}
			if !it.isDir {
				if !info.Mode().IsRegular() {
					return nil
				}
				it.size = info.Size()
				total += it.size
			}
			items = append(items, it)
			return nil
		})
		if err != nil {
			return nil, 0, err
		}
	}
	if len(items) == 0 {
		return nil, 0, errors.New("nothing to send")
	}
	return items, total, nil
}

// ConnectError: the other device could not be reached.
type ConnectError struct {
	Addr string
	Err  error
}

func (e *ConnectError) Error() string { return fmt.Sprintf("cannot connect to %s: %v", e.Addr, e.Err) }
func (e *ConnectError) Unwrap() error { return e.Err }

var (
	connectWindow = 12 * time.Second // how long to keep trying
	connectPause  = time.Second
	dial          = (&net.Dialer{Timeout: 5 * time.Second}).DialContext
)

// connect opens the connection, trying again for a few seconds: on Wi-Fi a
// device that sleeps, or that the router has just lost sight of, is "no
// route to host" for a moment and then answers.
func connect(ctx context.Context, addr string) (net.Conn, error) {
	deadline := time.Now().Add(connectWindow)
	for {
		c, err := dial(ctx, "tcp", addr)
		if err == nil {
			return c, nil
		}
		if ctx.Err() != nil {
			return nil, ErrCanceled
		}
		if isFinal(err) || time.Now().Add(connectPause).After(deadline) {
			return nil, &ConnectError{Addr: addr, Err: err}
		}
		select {
		case <-ctx.Done():
			return nil, ErrCanceled
		case <-time.After(connectPause):
		}
	}
}

// isFinal: trying again would not help. The device is there but nothing
// listens on the port, or its name does not exist.
func isFinal(err error) bool {
	var dns *net.DNSError
	const wsaRefused = syscall.Errno(10061) // Windows' own code
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, wsaRefused) || errors.As(err, &dns)
}

// Send transfers the items to addr (host:port) using the NitroShare 0.3.x
// protocol, without TLS. progress, if not nil, is called with the bytes sent
// so far. Canceling ctx aborts the transfer and tells the receiver.
func Send(ctx context.Context, addr, deviceName string, items []Item, total int64, progress func(done int64)) error {
	c, err := connect(ctx, addr)
	if err != nil {
		return err
	}
	defer c.Close()

	// On cancel, tell the receiver (as NitroShare does) and close the
	// connection, which unblocks any pending write.
	// The deadline also ends a write already blocked on a slow receiver, so
	// a cancel takes effect in a fraction of a second, not after the
	// receiver catches up.
	stop := context.AfterFunc(ctx, func() {
		_ = c.SetWriteDeadline(time.Now().Add(250 * time.Millisecond))
		_ = writePacket(c, packetError, []byte(ErrCanceled.Error()))
		c.Close()
	})
	defer stop()

	// The receiver may abort at any moment with an Error packet; read in the
	// background so we notice it while still writing.
	result := make(chan error, 1)
	go func() {
		p, err := readPacket(c)
		switch {
		case err != nil:
			result <- fmt.Errorf("connection closed by the other device: %w", err)
		case p.Type == packetSuccess:
			result <- nil
		case p.Type == packetError:
			result <- remoteError(p.Data)
		default:
			result <- fmt.Errorf("unexpected packet type %d", p.Type)
		}
	}()

	writeErr := func() error {
		isText := len(items) > 0
		for _, it := range items {
			isText = isText && it.text != nil
		}
		if err := writeJSONPacket(c, transferHeader{Name: deviceName, Size: itoa(total), Count: itoa(int64(len(items))), NitroGoText: isText}); err != nil {
			return err
		}
		var done int64
		buf := make([]byte, chunkSize)
		for _, it := range items {
			ms := itoa(it.mtime.UnixMilli())
			h := itemHeader{Name: it.name, Directory: it.isDir, Created: ms, LastModified: ms, LastRead: ms}
			if it.isDir {
				if err := writeJSONPacket(c, h); err != nil {
					return err
				}
				continue
			}
			h.Size = itoa(it.size)
			h.NitroGoText = it.text != nil
			if err := writeJSONPacket(c, h); err != nil {
				return err
			}
			if err := sendFile(c, it, buf, func(n int64) {
				done += n
				if progress != nil {
					progress(done)
				}
			}); err != nil {
				return err
			}
		}
		return nil
	}()

	if ctx.Err() != nil {
		return ErrCanceled
	}
	if writeErr != nil {
		// Prefer the receiver's explanation if it sent one.
		select {
		case err := <-result:
			if err != nil {
				return err
			}
		case <-time.After(2 * time.Second):
		}
		return writeErr
	}
	// The receiver may wait for its user to accept before reading, so allow
	// time for that as well.
	select {
	case err := <-result:
		if ctx.Err() != nil {
			return ErrCanceled
		}
		return err
	case <-time.After(idleTimeout + confirmTimeout):
		return errors.New("timed out waiting for the other device to confirm")
	}
}

// confirmTimeout is how long a receiver may take to accept a transfer.
const confirmTimeout = 2 * time.Minute

func sendFile(w io.Writer, it Item, buf []byte, sent func(int64)) error {
	var f io.Reader
	if it.text != nil {
		f = bytes.NewReader(it.text)
	} else {
		file, err := os.Open(it.abs)
		if err != nil {
			return err
		}
		defer file.Close()
		f = file
	}
	// Send exactly the size announced in the header, even if the file
	// changed in the meantime: the receiver counts bytes.
	left := it.size
	for left > 0 {
		n := int64(len(buf))
		if left < n {
			n = left
		}
		read, err := io.ReadFull(f, buf[:n])
		if err != nil {
			return fmt.Errorf("unable to read %s: %w", it.abs, err)
		}
		if err := writePacket(w, packetBinary, buf[:read]); err != nil {
			return err
		}
		left -= int64(read)
		sent(int64(read))
	}
	return nil
}
