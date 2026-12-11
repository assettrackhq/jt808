// ABOUTME: The server over a real socket: registration, commands and their answers, fragments, idle sockets.
// ABOUTME: A device is the terminal package, so both halves of this library are exercised against each other.
package server_test

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/server"
	"github.com/assettrackhq/jt808/terminal"
)

const ident = "869951030000001"

type harness struct {
	srv    *server.Server
	addr   string
	mu     sync.Mutex
	opened []string
	closed []string
	got    []jt808.MsgID
}

func serve(t *testing.T, cfg server.Config) *harness {
	t.Helper()
	h := &harness{}
	userOpen, userMessage := cfg.OnOpen, cfg.OnMessage
	cfg.OnOpen = func(s *server.Session) {
		h.mu.Lock()
		h.opened = append(h.opened, s.Ident())
		h.mu.Unlock()
		if userOpen != nil {
			userOpen(s)
		}
	}
	cfg.OnClose = func(s *server.Session, _ error) {
		h.mu.Lock()
		h.closed = append(h.closed, s.Ident())
		h.mu.Unlock()
	}
	cfg.OnMessage = func(s *server.Session, m *jt808.Message) {
		h.mu.Lock()
		h.got = append(h.got, m.Header.ID)
		h.mu.Unlock()
		if userMessage != nil {
			userMessage(s, m)
		}
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h.srv = server.New(cfg)
	h.addr = l.Addr().String()
	go func() { _ = h.srv.Serve(l) }()
	t.Cleanup(func() { _ = h.srv.Close() })
	return h
}

func (h *harness) seen(id jt808.MsgID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, got := range h.got {
		if got == id {
			return true
		}
	}
	return false
}

func (h *harness) waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the server")
}

func TestATerminalRegistersAuthenticatesAndReports(t *testing.T) {
	h := serve(t, server.Config{
		Register: func(_ *server.Session, r *jt808.Register) (string, uint8) {
			if r.Manufacturer != "BSJ" {
				t.Errorf("registration came from %q", r.Manufacturer)
			}
			return "letmein", jt808.RegisterOK
		},
	})

	dev, err := terminal.Dial(h.addr, ident, jt808.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()

	code, err := dev.Register(jt808.Register{Manufacturer: "BSJ", Model: "JC400"}, 3*time.Second)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if code != "letmein" {
		t.Fatalf("authentication code: %q", code)
	}
	if err := dev.Auth(code); err != nil {
		t.Fatal(err)
	}
	l := jt808.Location{Status: 0b11, Lat: 59329300, Lon: 18068600, Speed: 624}
	if _, err := dev.Send(jt808.MsgLocation, l.AppendBody(nil)); err != nil {
		t.Fatal(err)
	}

	h.waitFor(t, func() bool { return h.seen(jt808.MsgLocation) })
	h.mu.Lock()
	opened := append([]string(nil), h.opened...)
	h.mu.Unlock()
	if len(opened) != 1 || opened[0] != ident {
		t.Fatalf("sessions opened: %v", opened)
	}
	if h.srv.Session(ident) == nil {
		t.Fatal("the session is not in the registry under its terminal number")
	}

	_ = dev.Close()
	h.waitFor(t, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.closed) == 1
	})
	if h.srv.Session(ident) != nil {
		t.Fatal("a closed session stayed in the registry")
	}
}

// answerResources is a terminal that replies to a 0x9205 the way a camera does: with
// a 0x1205 that echoes the serial it was asked on.
func answerResources(c *terminal.Client, m *jt808.Message) bool {
	if m.Header.ID != jt808.MsgQueryResources {
		return false
	}
	list := jt808.ResourceList{
		Serial: m.Header.Serial,
		Items: []jt808.Resource{{
			Channel: 1, Size: 7_340_032,
			From: jt808.Time{Year: 26, Month: 9, Day: 19, Hour: 19},
			To:   jt808.Time{Year: 26, Month: 9, Day: 19, Hour: 19, Minute: 1},
		}},
	}
	_, _ = c.Send(jt808.MsgResourceList, list.AppendBody(nil))
	return true
}

func TestACommandWaitsForTheAnswerItAsksFor(t *testing.T) {
	h := serve(t, server.Config{})
	dev, err := terminal.Dial(h.addr, ident, jt808.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	go func() { _ = dev.Serve(answerResources) }()

	if err := dev.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, func() bool { return h.srv.Session(ident) != nil })
	sess := h.srv.Session(ident)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// A live-video request comes back as a plain acknowledgement.
	ack, err := sess.Request(ctx, jt808.MsgLiveVideo,
		jt808.LiveVideo{Host: "127.0.0.1", TCPPort: 1078, Channel: 1}.AppendBody(nil))
	if err != nil {
		t.Fatalf("live: %v", err)
	}
	if ack.Header.ID != jt808.MsgTerminalReply {
		t.Fatalf("live was answered with %s", ack.Header.ID)
	}

	// A resource query comes back as a listing, not as an acknowledgement.
	answer, err := sess.Request(ctx, jt808.MsgQueryResources,
		jt808.QueryResources{Channel: 1}.AppendBody(nil), jt808.MsgResourceList)
	if err != nil {
		t.Fatalf("resources: %v", err)
	}
	var list jt808.ResourceList
	if err := list.Decode(answer.Body); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].Size != 7_340_032 {
		t.Fatalf("resource list: %+v", list)
	}
}

// A calendar answer carries its serial after the days, so two asked at once have to be
// told apart there: the camera here answers the second question first.
func TestTwoCalendarQueriesInFlightGetTheirOwnAnswers(t *testing.T) {
	h := serve(t, server.Config{})
	dev, err := terminal.Dial(h.addr, ident, jt808.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	var asked []*jt808.Message
	go func() {
		_ = dev.Serve(func(c *terminal.Client, m *jt808.Message) bool {
			if m.Header.ID != jt808.MsgQueryCalendar {
				return false
			}
			asked = append(asked, m.Clone())
			if len(asked) < 2 {
				return true
			}
			for i := len(asked) - 1; i >= 0; i-- {
				var q jt808.QueryCalendar
				_ = q.Decode(asked[i].Body)
				answer := jt808.Calendar{Days: 1 << (q.Month - 1), Serial: asked[i].Header.Serial}
				_, _ = c.Send(jt808.MsgCalendar, answer.AppendBody(nil))
			}
			return true
		})
	}()
	if err := dev.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, func() bool { return h.srv.Session(ident) != nil })
	sess := h.srv.Session(ident)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	months := []uint8{3, 4}
	got := make([]uint32, len(months))
	var wg sync.WaitGroup
	for i, month := range months {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := jt808.QueryCalendar{Year: 26, Month: month}.AppendBody(nil)
			answer, err := sess.Request(ctx, jt808.MsgQueryCalendar, body, jt808.MsgCalendar)
			if err != nil {
				t.Errorf("month %d: %v", month, err)
				return
			}
			var cal jt808.Calendar
			if err := cal.Decode(answer.Body); err != nil {
				t.Error(err)
				return
			}
			got[i] = cal.Days
		}()
		// The second question leaves only once the first is in flight.
		time.Sleep(50 * time.Millisecond)
	}
	wg.Wait()
	for i, month := range months {
		if got[i] != 1<<(month-1) {
			t.Fatalf("the query for month %d got the days %032b", month, got[i])
		}
	}
}

// The read goroutine renames the session from every header while commands leave from
// other goroutines and read that name for their own headers: `go test -race` holds this.
func TestCommandsSentWhileTheTerminalReportsDoNotRace(t *testing.T) {
	h := serve(t, server.Config{})
	dev, err := terminal.Dial(h.addr, ident, jt808.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	go func() { _ = dev.Serve(func(*terminal.Client, *jt808.Message) bool { return false }) }()

	if err := dev.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, func() bool { return h.srv.Session(ident) != nil })
	sess := h.srv.Session(ident)

	stop := make(chan struct{})
	reported := make(chan struct{})
	go func() {
		defer close(reported)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if err := dev.Heartbeat(); err != nil {
				return
			}
			// Unpaced, the heartbeats queue ahead of the commands' answers.
			time.Sleep(time.Millisecond)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				if _, err := sess.Request(ctx, jt808.MsgLiveVideo, nil); err != nil {
					t.Errorf("live: %v", err)
					return
				}
				if sess.Ident() != ident || sess.Version() != jt808.V2019 {
					t.Errorf("the session reads as %q %v", sess.Ident(), sess.Version())
					return
				}
			}
		}()
	}
	wg.Wait()
	close(stop)
	<-reported
}

func TestACommandGivesUpWhenTheTerminalStaysSilent(t *testing.T) {
	h := serve(t, server.Config{Reply: func(jt808.MsgID) bool { return false }})
	conn, err := net.Dial("tcp", h.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	dev := terminal.New(conn, ident, jt808.V2019)
	if err := dev.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, func() bool { return h.srv.Session(ident) != nil })

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := h.srv.Session(ident).Request(ctx, jt808.MsgLiveVideo, nil); err == nil {
		t.Fatal("a silent terminal was taken for an answer")
	}
}

func TestAFragmentedMessageIsDeliveredWhole(t *testing.T) {
	// The body is handed over on the session's read goroutine and read here, so it
	// travels under a lock like any other value crossing that line.
	var mu sync.Mutex
	var got []byte
	whole := func() string {
		mu.Lock()
		defer mu.Unlock()
		return string(got)
	}
	h := serve(t, server.Config{
		OnMessage: func(_ *server.Session, m *jt808.Message) {
			if m.Header.ID == jt808.MsgResourceList {
				mu.Lock()
				got = append([]byte(nil), m.Body...)
				mu.Unlock()
			}
		},
	})

	conn, err := net.Dial("tcp", h.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	phone := jt808.AppendPhone(nil, ident, 10)
	parts := [][]byte{[]byte("first half, "), []byte("second half")}
	for i, part := range parts {
		frame, err := jt808.AppendPacket(nil, jt808.Header{
			ID: jt808.MsgResourceList, Version: jt808.V2019, Phone: phone,
			Serial: uint16(i), Total: uint16(len(parts)), Index: uint16(i + 1),
		}, part)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Write(frame); err != nil {
			t.Fatal(err)
		}
	}

	h.waitFor(t, func() bool { return whole() != "" })
	if body := whole(); body != "first half, second half" {
		t.Fatalf("reassembled body: %q", body)
	}
}

func TestAnIdleTerminalIsHungUpOn(t *testing.T) {
	h := serve(t, server.Config{IdleTimeout: 150 * time.Millisecond})
	dev, err := terminal.Dial(h.addr, ident, jt808.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	if err := dev.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, func() bool { return h.srv.Session(ident) != nil })
	h.waitFor(t, func() bool { return h.srv.Session(ident) == nil })
}

func TestAReconnectReplacesTheOldSocket(t *testing.T) {
	h := serve(t, server.Config{})
	first, err := terminal.Dial(h.addr, ident, jt808.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if err := first.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, func() bool { return h.srv.Session(ident) != nil })
	old := h.srv.Session(ident)

	second, err := terminal.Dial(h.addr, ident, jt808.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if err := second.Heartbeat(); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, func() bool {
		s := h.srv.Session(ident)
		return s != nil && s != old
	})
	if len(h.srv.Sessions()) != 1 {
		t.Fatalf("one camera, %d sessions", len(h.srv.Sessions()))
	}
}
