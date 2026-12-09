// ABOUTME: Asking a terminal something and waiting for its answer, which is what every screen action is.
// ABOUTME: The answer is copied out of the read buffer before it is handed over — it outlives the frame.
package server

import (
	"context"
	"encoding/binary"
	"errors"

	"github.com/assettrackhq/jt808"
)

// ErrNoAnswer is what a command comes back with when the terminal stayed silent.
var ErrNoAnswer = errors.New("jt808: terminal did not answer")

// waiter is one command in flight.
type waiter struct {
	serial uint16
	want   []jt808.MsgID
	ch     chan *jt808.Message
}

// Request sends a message and waits for the terminal's answer.
//
// The answer is a general reply carrying this message's serial, or a message of one of
// the want ids — 0x9205 comes back as a 0x1205, not as an acknowledgement. The message
// returned is the caller's own copy.
func (s *Session) Request(ctx context.Context, id jt808.MsgID, body []byte, want ...jt808.MsgID) (*jt808.Message, error) {
	w := &waiter{want: want, ch: make(chan *jt808.Message, 1)}

	// Registered before the write, because a fast terminal answers before Write returns.
	s.mu.Lock()
	s.waiters = append(s.waiters, w)
	s.mu.Unlock()

	serial, err := s.send(id, body)
	if err != nil {
		s.drop(w)
		return nil, err
	}
	s.mu.Lock()
	w.serial = serial
	s.mu.Unlock()

	select {
	case msg := <-w.ch:
		if msg == nil {
			return nil, ErrNoAnswer
		}
		return msg, nil
	case <-ctx.Done():
		s.drop(w)
		return nil, ctx.Err()
	}
}

// deliverToWaiter hands a message to the command that was waiting for it, if any.
func (s *Session) deliverToWaiter(msg *jt808.Message) {
	s.mu.Lock()
	i := s.match(msg)
	if i < 0 {
		s.mu.Unlock()
		return
	}
	w := s.waiters[i]
	s.waiters = append(s.waiters[:i], s.waiters[i+1:]...)
	s.mu.Unlock()

	w.ch <- msg.Clone()
}

// match finds the waiter a message answers. Must be called with the lock held.
func (s *Session) match(msg *jt808.Message) int {
	if msg.Header.ID == jt808.MsgTerminalReply {
		var r jt808.GeneralReply
		if r.Decode(msg.Body) != nil {
			return -1
		}
		for i, w := range s.waiters {
			if w.serial == r.Serial {
				return i
			}
		}
		return -1
	}

	// An answer that is a message of its own usually opens with the serial it answers
	// — 0x1205 and 0x1206 both do; 0x120F puts it after its four bytes of days. Prefer
	// that match, so two commands in flight on one camera cannot swap their answers, and
	// fall back to the oldest waiter otherwise.
	at := 0
	if msg.Header.ID == jt808.MsgCalendar {
		at = 4
	}
	var serial uint16
	hasSerial := len(msg.Body) >= at+2
	if hasSerial {
		serial = binary.BigEndian.Uint16(msg.Body[at:])
	}
	fallback := -1
	for i, w := range s.waiters {
		if !wants(w.want, msg.Header.ID) {
			continue
		}
		if hasSerial && w.serial == serial {
			return i
		}
		if fallback < 0 {
			fallback = i
		}
	}
	return fallback
}

func wants(ids []jt808.MsgID, id jt808.MsgID) bool {
	for _, want := range ids {
		if want == id {
			return true
		}
	}
	return false
}

func (s *Session) drop(w *waiter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, other := range s.waiters {
		if other == w {
			s.waiters = append(s.waiters[:i], s.waiters[i+1:]...)
			return
		}
	}
}

// failWaiters releases everyone still waiting when the socket goes away, rather than
// leaving them to their timeouts.
func (s *Session) failWaiters(error) {
	s.mu.Lock()
	waiters := s.waiters
	s.waiters = nil
	s.mu.Unlock()
	for _, w := range waiters {
		w.ch <- nil
	}
}
