package tools

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"time"
)

func varInt(value int) []byte {
	out := []byte{}
	for {
		b := byte(value & 127)
		value >>= 7
		if value != 0 {
			b |= 128
		}
		out = append(out, b)
		if value == 0 {
			return out
		}
	}
}
func readVarInt(r io.Reader) (int, error) {
	result := 0
	for i := 0; i < 5; i++ {
		var b [1]byte
		if _, e := io.ReadFull(r, b[:]); e != nil {
			return 0, e
		}
		result |= int(b[0]&127) << (i * 7)
		if b[0]&128 == 0 {
			return result, nil
		}
	}
	return 0, errors.New("MC_STATUS_INVALID")
}
func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, e := w.Write(data)
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}
func Ping() (map[string]any, error) {
	return pingAddress("127.0.0.1:25565")
}
func pingAddress(address string) (map[string]any, error) {
	conn, e := net.DialTimeout("tcp", address, 2*time.Second)
	if e != nil {
		return nil, errors.New("MC_STATUS_UNAVAILABLE")
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	// Status negotiation uses protocol -1; the response declares the actual game version.
	handshake := []byte{0, 255, 255, 255, 255, 15, 9}
	handshake = append(handshake, []byte("localhost")...)
	handshake = append(handshake, 0x63, 0xdd, 1)
	if e = writeAll(conn, append(varInt(len(handshake)), handshake...)); e != nil {
		return nil, e
	}
	if e = writeAll(conn, []byte{1, 0}); e != nil {
		return nil, e
	}
	size, e := readVarInt(conn)
	if e != nil || size < 2 || size > 1048576 {
		return nil, errors.New("MC_STATUS_INVALID")
	}
	body := make([]byte, size)
	if _, e = io.ReadFull(conn, body); e != nil {
		return nil, e
	}
	if body[0] != 0 {
		return nil, errors.New("MC_STATUS_INVALID")
	}
	reader := strings.NewReader(string(body[1:]))
	length, e := readVarInt(reader)
	if e != nil || length < 2 || length > reader.Len() {
		return nil, errors.New("MC_STATUS_INVALID")
	}
	data := make([]byte, length)
	_, _ = io.ReadFull(reader, data)
	var status struct {
		Players struct {
			Online *int `json:"online"`
			Max    *int `json:"max"`
		} `json:"players"`
		Version struct {
			Name string `json:"name"`
		} `json:"version"`
	}
	if json.Unmarshal(data, &status) != nil || status.Players.Online == nil || status.Players.Max == nil || *status.Players.Online < 0 || *status.Players.Max < 0 || *status.Players.Online > 100000 || *status.Players.Max > 100000 {
		return nil, errors.New("MC_STATUS_INVALID")
	}
	return map[string]any{"online": *status.Players.Online, "max": *status.Players.Max, "version": status.Version.Name}, nil
}
func rconPacket(conn net.Conn, id, kind int32, text string) error {
	body := make([]byte, 10+len(text))
	binary.LittleEndian.PutUint32(body, uint32(id))
	binary.LittleEndian.PutUint32(body[4:], uint32(kind))
	copy(body[8:], text)
	header := make([]byte, 4)
	binary.LittleEndian.PutUint32(header, uint32(len(body)))
	return writeAll(conn, append(header, body...))
}
func rconRead(conn net.Conn) (int32, int32, string, error) {
	var header [4]byte
	if _, e := io.ReadFull(conn, header[:]); e != nil {
		return 0, 0, "", e
	}
	size := binary.LittleEndian.Uint32(header[:])
	if size < 10 || size > 65536 {
		return 0, 0, "", errors.New("MC_RCON_INVALID")
	}
	body := make([]byte, size)
	if _, e := io.ReadFull(conn, body); e != nil {
		return 0, 0, "", e
	}
	if body[size-1] != 0 || body[size-2] != 0 {
		return 0, 0, "", errors.New("MC_RCON_INVALID")
	}
	return int32(binary.LittleEndian.Uint32(body)), int32(binary.LittleEndian.Uint32(body[4:])), string(body[8 : size-2]), nil
}
func RCON(password, command string) (string, error) {
	return rconAddress("127.0.0.1:25575", password, command)
}
func rconAddress(address, password, command string) (string, error) {
	if len(password) < 32 || len(password) > 256 || len(command) > 2048 || strings.ContainsAny(command, "\r\n\x00") {
		return "", errors.New("MC_CONTROLS_REQUIRED")
	}
	conn, e := net.DialTimeout("tcp", address, 2*time.Second)
	if e != nil {
		return "", errors.New("MC_CONTROLS_UNAVAILABLE")
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if e = rconPacket(conn, 1, 3, password); e != nil {
		return "", errors.New("MC_CONTROLS_UNAVAILABLE")
	}
	authorized := false
	for i := 0; i < 3; i++ {
		id, kind, _, err := rconRead(conn)
		if err != nil || id < 0 {
			return "", errors.New("MC_CONTROLS_UNAVAILABLE")
		}
		if id == 1 && kind == 2 {
			authorized = true
			break
		}
	}
	if !authorized {
		return "", errors.New("MC_CONTROLS_UNAVAILABLE")
	}
	if command != "list" {
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	}
	if e = rconPacket(conn, 2, 2, command); e != nil {
		return "", errors.New("MC_OUTCOME_UNKNOWN")
	}
	// Wait for the first reply before sending the sentinel. Vanilla RCON may read
	// coalesced command packets as a single request and discard the second packet.
	firstID, _, firstReply, e := rconRead(conn)
	if e != nil || firstID != 2 {
		return "", errors.New("MC_OUTCOME_UNKNOWN")
	}
	if e = rconPacket(conn, 3, 2, ""); e != nil {
		return "", errors.New("MC_OUTCOME_UNKNOWN")
	}
	var result strings.Builder
	result.WriteString(firstReply)
	for i := 0; i < 64; i++ {
		id, _, reply, e := rconRead(conn)
		if e != nil {
			return "", errors.New("MC_OUTCOME_UNKNOWN")
		}
		if id == 3 {
			return result.String(), nil
		}
		if id != 2 || result.Len()+len(reply) > 131072 {
			return "", errors.New("MC_OUTCOME_UNKNOWN")
		}
		result.WriteString(reply)
	}
	return "", errors.New("MC_OUTCOME_UNKNOWN")
}
