// ABOUTME: The platform side of the instruction channel: accept terminals, keep their sessions, route messages.
// ABOUTME: One goroutine per connection and no shared parser state — a camera's traffic never touches another's.
package server

import (
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/assettrackhq/jt808"
)

// Defaults a Config leaves unset.
const (
	DefaultIdleTimeout  = 4 * time.Minute
	DefaultWriteTimeout = 10 * time.Second
	DefaultMaxFrame     = 64 << 10
	// DefaultMaxAssembled caps a message rebuilt out of fragments. A resource listing
	// of a full card is the largest thing a camera sends, and it is far under this.
	DefaultMaxAssembled = 1 << 20
)

type Config struct {
	// Addr is the address to listen on. Serve takes a listener instead.
	Addr string
	// IdleTimeout closes a terminal that has said nothing. The standard heartbeat is
	// a minute; TCP on its own would hold a dead socket open for hours.
	IdleTimeout  time.Duration
	WriteTimeout time.Duration
	MaxFrame     int
	MaxAssembled int
	Logger       *slog.Logger

	// Admit is asked for the terminal number of every incoming message, before the
	// session joins the server and before any fragment is buffered. Returning false
	// drops the message and closes the connection. Nil admits every terminal.
	// It runs on the connection's goroutine and must not block.
	Admit func(phone string) bool

	// OnOpen is called once a session knows which terminal it belongs to, which is
	// the first message that carries a number — not the TCP connection.
	OnOpen func(*Session)
	// OnClose is called for every session OnOpen was called for.
	OnClose func(*Session, error)
	// OnMessage is called for every message, after the standard reply has gone out.
	// The message and everything reachable through it are only valid until it returns.
	OnMessage func(*Session, *jt808.Message)
	// Register answers a registration. Nil accepts every terminal and hands back its
	// own number as the authentication code.
	Register func(*Session, *jt808.Register) (code string, result uint8)
	// Reply decides whether the server answers a message on its own. Nil means it
	// answers everything except a terminal's own reply, which is what devices expect.
	Reply func(id jt808.MsgID) bool
}

type Server struct {
	cfg Config
	log *slog.Logger

	mu       sync.RWMutex
	sessions map[string]*Session
	listener net.Listener
	closed   bool
}

func New(cfg Config) *Server {
	if cfg.IdleTimeout == 0 {
		cfg.IdleTimeout = DefaultIdleTimeout
	}
	if cfg.WriteTimeout == 0 {
		cfg.WriteTimeout = DefaultWriteTimeout
	}
	if cfg.MaxFrame == 0 {
		cfg.MaxFrame = DefaultMaxFrame
	}
	if cfg.MaxAssembled == 0 {
		cfg.MaxAssembled = DefaultMaxAssembled
	}
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Server{cfg: cfg, log: log, sessions: map[string]*Session{}}
}

// ListenAndServe binds Config.Addr and serves until Close.
func (s *Server) ListenAndServe() error {
	l, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	return s.Serve(l)
}

// Serve takes ownership of l. Passing a listener rather than an address is what makes
// the server testable on a port the operating system picked.
func (s *Server) Serve(l net.Listener) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return net.ErrClosed
	}
	s.listener = l
	s.mu.Unlock()

	for {
		conn, err := l.Accept()
		if err != nil {
			if s.isClosed() {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return err
		}
		go s.serve(conn)
	}
}

// Addr is where the server actually listens, which matters when the port was zero.
func (s *Server) Addr() net.Addr {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.listener == nil {
		return nil
	}
	return s.listener.Addr()
}

// Close stops accepting and drops every session.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	l := s.listener
	live := make([]*Session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		live = append(live, sess)
	}
	s.mu.Unlock()

	var err error
	if l != nil {
		err = l.Close()
	}
	for _, sess := range live {
		sess.Close()
	}
	return err
}

// Session is the live connection of one terminal, or nil when it is not connected.
func (s *Server) Session(ident string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[ident]
}

// Sessions is a snapshot of who is connected.
func (s *Server) Sessions() []*Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		out = append(out, sess)
	}
	return out
}

func (s *Server) isClosed() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.closed
}

// join puts a session in the registry under its terminal number. A terminal that
// reconnects before the old socket is noticed replaces itself, and the old one is
// dropped — two sockets for one camera means commands go to a dead one half the time.
func (s *Server) join(sess *Session) {
	s.mu.Lock()
	old := s.sessions[sess.ident]
	s.sessions[sess.ident] = sess
	s.mu.Unlock()
	if old != nil && old != sess {
		s.log.Info("terminal reconnected, dropping the old socket",
			slog.String("ident", sess.ident), slog.String("addr", old.RemoteAddr().String()))
		old.Close()
	}
}

func (s *Server) leave(sess *Session) {
	s.mu.Lock()
	if s.sessions[sess.ident] == sess {
		delete(s.sessions, sess.ident)
	}
	s.mu.Unlock()
}
