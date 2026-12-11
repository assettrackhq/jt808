// ABOUTME: What the server does with a terminal that sends what a well-behaved one never would.
// ABOUTME: Each case is held against a second, honest terminal on the same server.
package server_test

import (
	"net"
	"testing"
	"time"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/server"
	"github.com/assettrackhq/jt808/terminal"
)

func fragment(t *testing.T, conn net.Conn, ident string, serial, total, index uint16, body string) {
	t.Helper()
	frame, err := jt808.AppendPacket(nil, jt808.Header{
		ID: jt808.MsgResourceList, Version: jt808.V2019, Phone: jt808.AppendPhone(nil, ident, 10),
		Serial: serial, Total: total, Index: index,
	}, []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(frame); err != nil {
		t.Fatal(err)
	}
}

func dial(t *testing.T, h *harness) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", h.addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// A message is whole when every index from 1 to Total is present, not when as many
// fragments as Total have arrived: a repeated or out-of-range index must not stand in
// for a missing one.
func TestFragmentsAreAssembledOnlyWhenEveryIndexIsPresent(t *testing.T) {
	delivered := make(chan string, 4)
	h := serve(t, server.Config{
		OnMessage: func(_ *server.Session, m *jt808.Message) {
			if m.Header.ID == jt808.MsgResourceList {
				delivered <- string(m.Body)
			}
		},
	})
	conn := dial(t, h)

	fragment(t, conn, ident, 1, 3, 0, "zero")
	fragment(t, conn, ident, 2, 3, 4, "four")
	fragment(t, conn, ident, 3, 3, 2, "b")
	fragment(t, conn, ident, 4, 3, 2, "b")
	fragment(t, conn, ident, 5, 3, 3, "c")
	select {
	case body := <-delivered:
		t.Fatalf("a message with no first fragment was delivered as %q", body)
	case <-time.After(150 * time.Millisecond):
	}

	fragment(t, conn, ident, 6, 3, 1, "a")
	select {
	case body := <-delivered:
		if body != "abc" {
			t.Fatalf("assembled body: %q", body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the complete message was never delivered")
	}
}

// Dropping an over-limit message without a word makes the terminal resend it for
// ever; the failure answer is what tells it to stop.
func TestAnOversizedFragmentedMessageIsAnsweredWithFailure(t *testing.T) {
	h := serve(t, server.Config{MaxAssembled: 8})
	conn := dial(t, h)

	fragment(t, conn, ident, 7, 3, 1, "12345")
	fragment(t, conn, ident, 8, 3, 2, "67890")

	sc := jt808.NewScanner(conn, 1024)
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	var results []uint8
	for len(results) < 2 && sc.Scan() {
		var r jt808.GeneralReply
		if err := r.Decode(sc.Message().Body); err != nil {
			t.Fatal(err)
		}
		results = append(results, r.Result)
	}
	if len(results) != 2 || results[0] != jt808.ResultOK || results[1] != jt808.ResultFailure {
		t.Fatalf("answers: %v", results)
	}
}

func TestAdmitRefusesATerminalBeforeAnythingIsBuffered(t *testing.T) {
	const stranger = "869951030000099"
	h := serve(t, server.Config{
		Admit: func(phone string) bool { return phone == ident },
	})

	bad := dial(t, h)
	fragment(t, bad, stranger, 1, 2, 1, "x")
	_ = bad.SetReadDeadline(time.Now().Add(3 * time.Second))
	if n, err := bad.Read(make([]byte, 64)); n != 0 || err == nil {
		t.Fatalf("a refused terminal got %d bytes, err %v; want the connection closed", n, err)
	}
	if h.srv.Session(stranger) != nil {
		t.Fatal("a refused terminal joined the server")
	}

	dev, err := terminal.Dial(h.addr, ident, jt808.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	if err := dev.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, func() bool { return h.seen(jt808.MsgHeartbeat) })
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.opened) != 1 || h.opened[0] != ident {
		t.Fatalf("sessions opened: %v", h.opened)
	}
}

func TestAPanickingHandlerEndsOnlyItsOwnConnection(t *testing.T) {
	const victim = "869951030000002"
	h := serve(t, server.Config{
		OnMessage: func(s *server.Session, m *jt808.Message) {
			if s.Ident() == victim && m.Header.ID == jt808.MsgHeartbeat {
				panic("handler bug")
			}
		},
	})

	bad, err := terminal.Dial(h.addr, victim, jt808.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	good, err := terminal.Dial(h.addr, ident, jt808.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer good.Close()

	if err := good.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	if _, err := good.Read(); err != nil {
		t.Fatalf("honest terminal before the panic: %v", err)
	}
	if err := bad.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	// The panic closes the victim's socket: its read ends instead of waiting.
	for {
		msg, err := bad.Read()
		if msg == nil || err != nil {
			break
		}
	}

	if err := good.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	if msg, err := good.Read(); err != nil || msg == nil {
		t.Fatalf("honest terminal after the panic: %v, %v", msg, err)
	}
	h.waitFor(t, func() bool { return h.srv.Session(victim) == nil })
}
