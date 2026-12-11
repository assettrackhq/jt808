// ABOUTME: One terminal's connection: read frames, answer the way the standard says, hand the rest up.
// ABOUTME: The read buffer is reused for the whole session, so a camera reporting forever allocates nothing.
package server

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"runtime/debug"
	"sync"
	"time"

	"github.com/assettrackhq/jt808"
)

// Session is one connected terminal. It is safe to send from any goroutine; reading
// happens on the one goroutine the server gave the connection.
type Session struct {
	srv  *Server
	conn net.Conn

	// idmu guards the terminal's name and protocol version. Only the read goroutine
	// writes them, so it reads them without the lock; every other reader takes it. It is
	// not mu because mu is held across a socket write, and asking a session its name
	// must not wait on one.
	idmu     sync.RWMutex
	ident    string
	phoneBCD []byte
	version  jt808.Version

	since time.Time

	// mu guards the write side: the buffer, the serial counter and the waiters.
	mu      sync.Mutex
	wbuf    []byte
	serial  uint16
	waiters []*waiter

	// Data is the application's own handle on this session — a decoder's buffers, a
	// device's last alarm word. It is touched only from OnOpen, OnMessage and OnClose,
	// which all run on the one goroutine that reads this connection, so it needs no
	// lock of its own.
	Data any

	// Everything below belongs to the read goroutine.
	scanner *jt808.Scanner
	frags   fragments
	joined  bool
}

func (s *Session) Ident() string {
	s.idmu.RLock()
	defer s.idmu.RUnlock()
	return s.ident
}

func (s *Session) Version() jt808.Version {
	s.idmu.RLock()
	defer s.idmu.RUnlock()
	return s.version
}

func (s *Session) Since() time.Time     { return s.since }
func (s *Session) RemoteAddr() net.Addr { return s.conn.RemoteAddr() }
func (s *Session) Close() error         { return s.conn.Close() }

func (s *Server) serve(conn net.Conn) {
	sess := &Session{
		srv:     s,
		conn:    conn,
		since:   time.Now(),
		scanner: jt808.NewScanner(conn, s.cfg.MaxFrame),
		wbuf:    make([]byte, 0, 256),
	}
	err := s.guarded(sess, sess.run)
	_ = conn.Close()

	if sess.joined {
		s.leave(sess)
		if s.cfg.OnClose != nil {
			_ = s.guarded(sess, func() error { s.cfg.OnClose(sess, err); return nil })
		}
	}
	sess.failWaiters(errClosed)
}

// guarded runs fn and turns a panic, from this package or from a host callback, into
// an error: that one connection ends, the process and every other terminal stay up.
func (s *Server) guarded(sess *Session, fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Error("connection panicked",
				slog.String("ident", sess.Ident()),
				slog.Any("panic", r),
				slog.String("stack", string(debug.Stack())))
			err = fmt.Errorf("jt808: panic: %v", r)
		}
	}()
	return fn()
}

var errClosed = errors.New("jt808: session closed")

func (s *Session) run() error {
	for {
		if err := s.conn.SetReadDeadline(time.Now().Add(s.srv.cfg.IdleTimeout)); err != nil {
			return err
		}
		if !s.scanner.Scan() {
			return s.scanner.Err()
		}
		msg := s.scanner.Message()

		// A frame the checksum accepted but nothing else does is the device's problem,
		// not a reason to hang up on it.
		if err := s.dispatch(msg); errors.Is(err, errRefused) {
			s.srv.log.Warn("terminal refused", slog.String("ident", jt808.Phone(msg.Header.Phone)))
			return err
		} else if err != nil {
			s.srv.log.Warn("message dropped",
				slog.String("ident", s.ident),
				slog.String("command", msg.Header.ID.String()),
				slog.Any("err", err))
		}
	}
}

// errRefused ends a connection whose terminal Config.Admit turned away.
var errRefused = errors.New("jt808: terminal refused")

// dispatch identifies the terminal, answers it, and passes the message up.
func (s *Session) dispatch(msg *jt808.Message) error {
	if err := s.identify(msg); err != nil {
		return err
	}
	// A fragmented message is answered per packet and delivered once whole.
	if msg.Header.Total > 0 {
		whole, err := s.frags.add(msg, s.srv.cfg.MaxAssembled)
		if errors.Is(err, errTooLarge) {
			// Silence would have the terminal resend the same fragments forever.
			if rerr := s.Send(jt808.MsgPlatformReply, jt808.GeneralReply{
				Serial: msg.Header.Serial,
				ID:     msg.Header.ID,
				Result: jt808.ResultFailure,
			}.AppendBody(nil)); rerr != nil {
				return rerr
			}
		}
		if err != nil {
			return err
		}
		if err := s.autoReply(msg); err != nil {
			return err
		}
		if whole == nil {
			return nil
		}
		msg = whole
	} else if err := s.autoReply(msg); err != nil {
		return err
	}

	s.deliverToWaiter(msg)
	if s.srv.cfg.OnMessage != nil {
		s.srv.cfg.OnMessage(s, msg)
	}
	return nil
}

// identify names the session from the header. The number is decoded once: comparing
// the raw BCD is cheaper than decoding it again for every report.
func (s *Session) identify(msg *jt808.Message) error {
	h := &msg.Header
	if h.Version != s.version {
		s.idmu.Lock()
		s.version = h.Version
		s.idmu.Unlock()
	}
	if bytes.Equal(s.phoneBCD, h.Phone) {
		return s.admit(s.ident)
	}
	ident := jt808.Phone(h.Phone)
	if ident == "" || ident == "0" {
		return errors.New("jt808: message with no terminal number")
	}
	if err := s.admit(ident); err != nil {
		return err
	}
	s.idmu.Lock()
	s.phoneBCD = append(s.phoneBCD[:0], h.Phone...)
	s.ident = ident
	s.idmu.Unlock()
	if !s.joined {
		s.joined = true
		s.srv.join(s)
		if s.srv.cfg.OnOpen != nil {
			s.srv.cfg.OnOpen(s)
		}
	}
	return nil
}

// admit asks the host whether this terminal may talk to the server at all. It runs
// before the session joins and before any fragment is buffered.
func (s *Session) admit(ident string) error {
	if s.srv.cfg.Admit != nil && !s.srv.cfg.Admit(ident) {
		return errRefused
	}
	return nil
}

// autoReply sends what the standard says the platform owes this message.
func (s *Session) autoReply(msg *jt808.Message) error {
	if msg.Header.ID == jt808.MsgTerminalReply {
		return nil // answering an answer is how a loop starts
	}
	if s.srv.cfg.Reply != nil && !s.srv.cfg.Reply(msg.Header.ID) {
		return nil
	}
	if msg.Header.ID == jt808.MsgRegister {
		return s.replyRegister(msg)
	}
	return s.Send(jt808.MsgPlatformReply, jt808.GeneralReply{
		Serial: msg.Header.Serial,
		ID:     msg.Header.ID,
		Result: jt808.ResultOK,
	}.AppendBody(nil))
}

func (s *Session) replyRegister(msg *jt808.Message) error {
	var r jt808.Register
	if err := r.Decode(msg.Body, msg.Header.Version); err != nil {
		return err
	}
	code, result := s.ident, jt808.RegisterOK
	if s.srv.cfg.Register != nil {
		code, result = s.srv.cfg.Register(s, &r)
	}
	return s.Send(jt808.MsgRegisterReply, jt808.RegisterReply{
		Serial: msg.Header.Serial,
		Result: result,
		Code:   code,
	}.AppendBody(nil))
}

// Send puts one message on the wire and does not wait for an answer.
func (s *Session) Send(id jt808.MsgID, body []byte) error {
	_, err := s.send(id, body, nil)
	return err
}

// send writes one message. A waiter, when given, is registered with its serial before
// the write: a fast terminal answers before Write returns, and the read goroutine can
// match that answer only to a waiter that already holds the serial.
func (s *Session) send(id jt808.MsgID, body []byte, w *waiter) (uint16, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.serial++
	serial := s.serial
	if w != nil {
		w.serial = serial
		s.waiters = append(s.waiters, w)
	}

	var err error
	s.idmu.RLock()
	s.wbuf, err = jt808.AppendPacket(s.wbuf[:0], jt808.Header{
		ID:      id,
		Version: s.version,
		Phone:   s.phoneBCD,
		Serial:  serial,
	}, body)
	s.idmu.RUnlock()
	if err != nil {
		return 0, err
	}
	if err := s.conn.SetWriteDeadline(time.Now().Add(s.srv.cfg.WriteTimeout)); err != nil {
		return 0, err
	}
	_, err = s.conn.Write(s.wbuf)
	return serial, err
}

// fragments reassembles a message the terminal had to split. Only one such message
// per connection is tracked at a time, which is all any terminal sends: a second one
// starting means the first was abandoned.
type fragments struct {
	id    jt808.MsgID
	total uint16
	parts map[uint16][]byte // allocated by the first fragment kept, not by Total
	size  int
	// dead is set once the message passed the size limit: its remaining fragments are
	// refused unbuffered until a first fragment starts a message over.
	dead bool
	msg  jt808.Message
}

var (
	errFragmentIndex = errors.New("jt808: fragment index outside the message")
	errTooLarge      = errors.New("jt808: reassembled message past the limit")
)

func (f *fragments) add(msg *jt808.Message, max int) (*jt808.Message, error) {
	h := msg.Header
	if h.Index < 1 || h.Index > h.Total {
		return nil, errFragmentIndex
	}
	if f.id != h.ID || f.total != h.Total || f.dead && h.Index == 1 {
		f.id, f.total, f.size, f.parts, f.dead = h.ID, h.Total, 0, nil, false
	}
	if f.dead {
		return nil, errTooLarge
	}
	if _, seen := f.parts[h.Index]; !seen {
		f.size += len(msg.Body)
		if f.size > max {
			f.parts, f.dead = nil, true
			return nil, errTooLarge
		}
		if f.parts == nil {
			f.parts = map[uint16][]byte{}
		}
		f.parts[h.Index] = append([]byte{}, msg.Body...)
	}
	if len(f.parts) < int(f.total) {
		return nil, nil
	}

	body := make([]byte, 0, f.size)
	for i := uint16(1); i <= f.total; i++ {
		body = append(body, f.parts[i]...)
	}
	f.parts = nil
	f.msg = jt808.Message{Header: h, Body: body}
	f.msg.Header.Total, f.msg.Header.Index = 0, 0
	return &f.msg, nil
}
