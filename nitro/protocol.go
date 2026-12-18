package nitro

// Wire format of the NitroShare 0.3.x transfer protocol (TCP, default port 40818).
//
// Every packet is:
//
//	int32 little-endian  length of (type byte + payload)
//	uint8                packet type
//	[]byte               payload
//
// The sender writes a transfer header (JSON), then for each item an item
// header (JSON) followed, for files, by the file contents split into binary
// packets. The receiver answers with a single Success or Error packet.
//
// NitroShare 0.3.x reads every integer field with QJsonValue::toString(), so
// integers MUST be encoded as JSON strings ("40818", not 40818).

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
)

type packetType byte

const (
	packetSuccess packetType = 0
	packetError   packetType = 1
	packetJSON    packetType = 2
	packetBinary  packetType = 3
)

const (
	// Chunk size used by NitroShare 0.3.x for file data.
	chunkSize = 64 * 1024
	// Upper bound for an incoming packet; protects against a peer that
	// announces a huge length and makes us allocate it.
	maxPacketSize = 16 * 1024 * 1024
)

type packet struct {
	Type packetType
	Data []byte
}

func writePacket(w io.Writer, t packetType, data []byte) error {
	buf := make([]byte, 5+len(data))
	binary.LittleEndian.PutUint32(buf[0:4], uint32(len(data)+1))
	buf[4] = byte(t)
	copy(buf[5:], data)
	_, err := w.Write(buf)
	return err
}

func writeJSONPacket(w io.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writePacket(w, packetJSON, data)
}

func readPacket(r io.Reader) (packet, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return packet{}, err
	}
	size := binary.LittleEndian.Uint32(hdr[:])
	if size == 0 {
		return packet{}, errors.New("empty packet received")
	}
	if size > maxPacketSize {
		return packet{}, fmt.Errorf("packet too large (%d bytes)", size)
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(r, buf); err != nil {
		return packet{}, err
	}
	return packet{Type: packetType(buf[0]), Data: buf[1:]}, nil
}

// Transfer header: first JSON packet sent by the sender.
type transferHeader struct {
	Name  string `json:"name"`
	Size  string `json:"size"`
	Count string `json:"count"`
	// NitroGoText (a NitroGo extension, ignored by NitroShare): the transfer
	// holds text, which a NitroGo receiver shows instead of saving it.
	NitroGoText bool `json:"nitrogo_text,omitempty"`
}

// Item header: one per file or directory.
type itemHeader struct {
	Name         string `json:"name"`
	Directory    bool   `json:"directory"`
	Created      string `json:"created"`
	LastModified string `json:"last_modified"`
	LastRead     string `json:"last_read"`
	Size         string `json:"size,omitempty"`
	// NitroGoText: this item is text. NitroShare ignores the field and saves
	// the item as the .txt file it also is.
	NitroGoText bool `json:"nitrogo_text,omitempty"`
}

// MaxText is the largest text sent as text rather than as a file.
const MaxText = 1 << 20

// flexInt decodes an integer sent either as a JSON string (NitroShare 0.3.x)
// or as a JSON number (other implementations).
type flexInt int64

func (f *flexInt) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		if s == "" {
			*f = 0
			return nil
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return err
		}
		*f = flexInt(n)
		return nil
	}
	var n int64
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexInt(n)
	return nil
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
