package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"time"
)

type sendItem struct {
	abs   string // path on disk
	name  string // relative name sent on the wire, "/"-separated
	isDir bool
	size  int64
	mtime time.Time
}

// collectItems expands the paths given on the command line the same way
// NitroShare does: a file is sent by its base name, a directory is sent with
// its own name as the first path component. Symbolic links are skipped.
func collectItems(paths []string) ([]sendItem, int64, error) {
	var items []sendItem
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
			items = append(items, sendItem{abs: abs, name: filepath.Base(abs), size: info.Size(), mtime: info.ModTime()})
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
			it := sendItem{abs: path, name: filepath.ToSlash(rel), isDir: d.IsDir(), mtime: info.ModTime()}
			if !it.isDir {
				if !info.Mode().IsRegular() {
					return nil // sockets, devices, ...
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

// Send transfers the items to addr (host:port) using the NitroShare 0.3.x
// protocol, without TLS.
func Send(addr, deviceName string, items []sendItem, total int64) error {
	c, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return fmt.Errorf("cannot connect to %s: %w", addr, err)
	}
	defer c.Close()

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
		if err := writeJSONPacket(c, transferHeader{Name: deviceName, Size: itoa(total), Count: itoa(int64(len(items)))}); err != nil {
			return err
		}
		prog := newProgress("to "+addr, total)
		defer prog.done()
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
			if err := writeJSONPacket(c, h); err != nil {
				return err
			}
			if err := sendFile(c, it, buf, prog); err != nil {
				return err
			}
		}
		return nil
	}()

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
	select {
	case err := <-result:
		return err
	case <-time.After(idleTimeout):
		return errors.New("timed out waiting for the other device to confirm")
	}
}

func sendFile(w io.Writer, it sendItem, buf []byte, prog *progress) error {
	f, err := os.Open(it.abs)
	if err != nil {
		return err
	}
	defer f.Close()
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
		prog.add(int64(read))
	}
	return nil
}
