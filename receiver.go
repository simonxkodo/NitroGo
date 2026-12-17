package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const idleTimeout = 60 * time.Second

type Receiver struct {
	Dir string
	// WindowsNames applies Windows filename rules. True on Windows; can be
	// forced elsewhere to test the behaviour.
	WindowsNames bool
	Log          *log.Logger
}

func NewReceiver(dir string) *Receiver {
	return &Receiver{Dir: dir, WindowsNames: runtime.GOOS == "windows", Log: log.Default()}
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
			if err := r.handle(c); err != nil {
				r.Log.Printf("transfer from %s failed: %v", c.RemoteAddr(), err)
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
func (r *Receiver) handle(c net.Conn) (err error) {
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
		return fmt.Errorf("unable to read transfer header: %w", err)
	}
	r.Log.Printf("receiving %d item(s), %s, from %q (%s)", hdr.Count, humanBytes(int64(hdr.Size)), hdr.Name, c.RemoteAddr())

	if err := os.MkdirAll(r.Dir, 0o755); err != nil {
		return err
	}
	prog := newProgress("from "+hdr.Name, int64(hdr.Size))
	var received []string

	for remaining := int64(hdr.Count); remaining > 0; remaining-- {
		var item struct {
			Name         string  `json:"name"`
			Directory    bool    `json:"directory"`
			LastModified flexInt `json:"last_modified"`
			Size         flexInt `json:"size"`
		}
		if err := readJSON(in, &item); err != nil {
			return fmt.Errorf("unable to read item header: %w", err)
		}
		rel, err := safeRelPath(item.Name, r.WindowsNames)
		if err != nil {
			return err
		}
		target := filepath.Join(r.Dir, rel)

		if item.Directory {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("unable to create %s: %w", rel, err)
			}
			continue
		}
		if item.Size < 0 {
			return errors.New("negative file size")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("unable to create directory for %s: %w", rel, err)
		}
		cur, err = createIncoming(target)
		if err != nil {
			return fmt.Errorf("unable to open %s: %w", rel, err)
		}
		for left := int64(item.Size); left > 0; {
			p, err := readPacket(in)
			if err != nil {
				return err
			}
			switch p.Type {
			case packetBinary:
			case packetError:
				return remoteError(p.Data)
			default:
				return errors.New("binary packet expected")
			}
			if int64(len(p.Data)) > left {
				return errors.New("binary packet exceeds declared size")
			}
			if _, err := cur.f.Write(p.Data); err != nil {
				return err
			}
			left -= int64(len(p.Data))
			prog.add(int64(len(p.Data)))
		}
		final, err := cur.commit(time.UnixMilli(int64(item.LastModified)))
		cur = nil
		if err != nil {
			return err
		}
		received = append(received, final)
	}
	prog.done()
	if err := writePacket(c, packetSuccess, nil); err != nil {
		return err
	}
	for _, f := range received {
		r.Log.Printf("  saved %s", f)
	}
	return nil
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

func remoteError(data []byte) error {
	return fmt.Errorf("the other device reported: %s", string(data))
}

// incomingFile is written as "<name>.nitrogo-part" and renamed when complete,
// so an interrupted transfer never leaves a truncated file with the real name.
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
