package nitro

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"
)

const idleTimeout = 60 * time.Second

// ErrRefused is reported when the user declines an incoming transfer.
var ErrRefused = errors.New("transfer was refused")

// Transfer describes a transfer in either direction.
type Transfer struct {
	ID       string `json:"id"`
	Incoming bool   `json:"incoming"`
	Peer     string `json:"peer"` // the other device's name
	Addr     string `json:"addr"`
	Items    int    `json:"items"`
	Size     int64  `json:"size"`
}

var transferSeq atomic.Int64

func newTransferID() string { return fmt.Sprintf("t%d", transferSeq.Add(1)) }

type Receiver struct {
	// Dir returns the folder where files are saved; it is called once per
	// transfer, so it may change while the receiver runs.
	Dir func() string
	// WindowsNames applies Windows filename rules. True on Windows; can be
	// forced elsewhere to test the behaviour.
	WindowsNames bool

	// Confirm, if set, is called after the transfer header is read and may
	// block while the user decides. Returning false refuses the transfer.
	Confirm func(t Transfer) bool
	// Progress is called after each chunk with the bytes received so far.
	Progress func(t Transfer, done int64)
	// Finished is called once per connection with the saved files or an error.
	Finished func(t Transfer, files []string, err error)
}

func NewReceiver(dir string) *Receiver {
	return &Receiver{Dir: func() string { return dir }, WindowsNames: runtime.GOOS == "windows"}
}

func (r *Receiver) Serve(ln net.Listener) error {
	for {
		c, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go func() {
			defer c.Close()
			t := Transfer{ID: newTransferID(), Incoming: true, Addr: c.RemoteAddr().String(), Peer: "?"}
			files, err := r.handle(c, &t)
			if r.Finished != nil {
				r.Finished(t, files, err)
			}
		}()
	}
}

type deadlineReader struct{ c net.Conn }

func (d deadlineReader) Read(p []byte) (int, error) {
	_ = d.c.SetReadDeadline(time.Now().Add(idleTimeout))
	return d.c.Read(p)
}

// handle runs one incoming transfer. On failure it tells the sender why
// with an Error packet, as NitroShare does.
func (r *Receiver) handle(c net.Conn, t *Transfer) (received []string, err error) {
	var cur *incomingFile
	defer func() {
		if cur != nil {
			cur.abort()
		}
		if err != nil {
			_ = writePacket(c, packetError, []byte(err.Error()))
		}
	}()

	in := deadlineReader{c}
	var hdr struct {
		Name  string  `json:"name"`
		Size  flexInt `json:"size"`
		Count flexInt `json:"count"`
	}
	if err := readJSON(in, &hdr); err != nil {
		return nil, fmt.Errorf("unable to read transfer header: %w", err)
	}
	t.Peer, t.Size, t.Items = hdr.Name, int64(hdr.Size), int(hdr.Count)

	if r.Confirm != nil && !r.Confirm(*t) {
		return nil, ErrRefused
	}

	dir := r.Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var done int64

	for remaining := int64(hdr.Count); remaining > 0; remaining-- {
		var item struct {
			Name         string  `json:"name"`
			Directory    bool    `json:"directory"`
			LastModified flexInt `json:"last_modified"`
			Size         flexInt `json:"size"`
		}
		if err := readJSON(in, &item); err != nil {
			return received, fmt.Errorf("unable to read item header: %w", err)
		}
		rel, err := safeRelPath(item.Name, r.WindowsNames)
		if err != nil {
			return received, err
		}
		target := filepath.Join(dir, rel)

		if item.Directory {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return received, fmt.Errorf("unable to create %s: %w", rel, err)
			}
			continue
		}
		if item.Size < 0 {
			return received, errors.New("negative file size")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return received, fmt.Errorf("unable to create directory for %s: %w", rel, err)
		}
		cur, err = createIncoming(target)
		if err != nil {
			return received, fmt.Errorf("unable to open %s: %w", rel, err)
		}
		for left := int64(item.Size); left > 0; {
			p, err := readPacket(in)
			if err != nil {
				return received, err
			}
			switch p.Type {
			case packetBinary:
			case packetError:
				return received, remoteError(p.Data)
			default:
				return received, errors.New("binary packet expected")
			}
			if int64(len(p.Data)) > left {
				return received, errors.New("binary packet exceeds declared size")
			}
			if _, err := cur.f.Write(p.Data); err != nil {
				return received, err
			}
			left -= int64(len(p.Data))
			done += int64(len(p.Data))
			if r.Progress != nil {
				r.Progress(*t, done)
			}
		}
		final, err := cur.commit(time.UnixMilli(int64(item.LastModified)))
		cur = nil
		if err != nil {
			return received, err
		}
		received = append(received, final)
	}
	if err := writePacket(c, packetSuccess, nil); err != nil {
		return received, err
	}
	return received, nil
}

func readJSON(r io.Reader, v any) error {
	p, err := readPacket(r)
	if err != nil {
		return err
	}
	switch p.Type {
	case packetJSON:
		return json.Unmarshal(p.Data, v)
	case packetError:
		return remoteError(p.Data)
	}
	return fmt.Errorf("unexpected packet type %d", p.Type)
}

// RemoteError is an error reported by the other device.
type RemoteError struct{ Message string }

func (e *RemoteError) Error() string { return "the other device reported: " + e.Message }

func remoteError(data []byte) error { return &RemoteError{Message: string(data)} }

// incomingFile is written as a hidden ".<name>.*.nitrogo-part" file and
// renamed when complete, so an interrupted transfer never leaves a truncated
// file with the real name.
type incomingFile struct {
	f      *os.File
	target string
}

func createIncoming(target string) (*incomingFile, error) {
	f, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".*.nitrogo-part")
	if err != nil {
		return nil, err
	}
	return &incomingFile{f: f, target: target}, nil
}

func (i *incomingFile) commit(mtime time.Time) (string, error) {
	tmp := i.f.Name()
	if err := i.f.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	// os.CreateTemp makes 0600 files; give the received file normal permissions.
	_ = os.Chmod(tmp, 0o644)
	if !mtime.IsZero() && mtime.Unix() > 0 {
		_ = os.Chtimes(tmp, mtime, mtime)
	}
	final := uniquePath(i.target)
	if err := os.Rename(tmp, final); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return final, nil
}

func (i *incomingFile) abort() {
	name := i.f.Name()
	i.f.Close()
	os.Remove(name)
}
