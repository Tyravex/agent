package tools

import (
	"io"
	"net"
	"strings"
	"testing"
)

func testServer(t *testing.T, handler func(net.Conn)) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		conn, e := listener.Accept()
		if e == nil {
			defer conn.Close()
			handler(conn)
		}
	}()
	return listener.Addr().String()
}
func TestPingValidatesPlayersRatherThanReturningFakeZero(t *testing.T) {
	for _, test := range []struct {
		json  string
		valid bool
	}{{`{"players":{"online":3,"max":20},"version":{"name":"test"}}`, true}, {`{"version":{"name":"test"}}`, false}, {`{"players":{"online":-1,"max":20}}`, false}} {
		address := testServer(t, func(c net.Conn) {
			for i := 0; i < 2; i++ {
				n, e := readVarInt(c)
				if e != nil {
					return
				}
				_, _ = io.CopyN(io.Discard, c, int64(n))
			}
			body := append([]byte{0}, varInt(len(test.json))...)
			body = append(body, []byte(test.json)...)
			_ = writeAll(c, append(varInt(len(body)), body...))
		})
		status, err := pingAddress(address)
		if test.valid {
			if err != nil || status["online"] != 3 || status["max"] != 20 {
				t.Fatalf("bad status: %#v %v", status, err)
			}
		} else if err == nil {
			t.Fatal("missing or invalid count accepted")
		}
	}
}
func TestRCONAuthenticatesAndCollectsSplitResponses(t *testing.T) {
	address := testServer(t, func(c net.Conn) {
		id, kind, password, e := rconRead(c)
		if e != nil || kind != 3 || password != strings.Repeat("x", 32) {
			return
		}
		_ = rconPacket(c, id, 2, "")
		id, kind, text, e := rconRead(c)
		if e != nil || kind != 2 || text != "list" {
			return
		}
		_ = rconPacket(c, id, 0, "There are 0 ")
		_ = rconPacket(c, id, 0, "players:")
		sentinel, _, _, _ := rconRead(c)
		_ = rconPacket(c, sentinel, 0, "")
	})
	reply, err := rconAddress(address, strings.Repeat("x", 32), "list")
	if err != nil || reply != "There are 0 players:" {
		t.Fatal(reply, err)
	}
}
func TestRCONDoesNotReportLostMutationReplyAsKnownFailure(t *testing.T) {
	address := testServer(t, func(c net.Conn) { id, _, _, _ := rconRead(c); _ = rconPacket(c, id, 2, ""); _, _, _, _ = rconRead(c) })
	_, err := rconAddress(address, strings.Repeat("x", 32), "op Tester")
	if err == nil || err.Error() != "MC_OUTCOME_UNKNOWN" {
		t.Fatal("mutation outcome not preserved", err)
	}
	if _, err = rconAddress("unused", strings.Repeat("x", 32), "list\nop Tester"); err == nil {
		t.Fatal("command injection accepted")
	}
}
