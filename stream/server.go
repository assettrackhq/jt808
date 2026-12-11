// ABOUTME: The media channel: the listener a camera dials after a 0x9101 and pushes video into.
// ABOUTME: It speaks no JT/T 808 — there are no replies and no acknowledgements, only packets one way.
package stream

import (
	"errors"
	"log/slog"
	"net"
	"runtime/debug"
	"sync"
	"time"

	"github.com/assettrackhq/jt808"
)

const (
	// DefaultIdleTimeout hangs up on a camera that stopped sending. A live stream that
	// goes quiet for this long is a stream nobody is watching any more.
	DefaultIdleTimeout = 30 * time.Second
	// DefaultReadBuffer is one read; frames arrive in packets far smaller than this.
	DefaultReadBuffer = 32 << 10
)

type Config struct {
	Addr        string
	IdleTimeout time.Duration
	MaxFrame    int
	// MaxChannels caps the channels one connection may reassemble at once; a packet
	// for a channel past it is dropped.
	MaxChannels int
	Logger      *slog.Logger

	// OnOpen is called once the first packet names the camera and channel: before it,
	// a connection is an anonymous socket with nothing to show on a screen.
	OnOpen func(*Stream)
	// OnFrame is called for every whole picture, in arrival order.
	OnFrame func(*Stream, *Frame)
	// OnClose is called once per connection, with the error that ended it or nil.
	OnClose func(*Stream, error)
}

// Stream is one camera's connection, as far as anything outside this package sees it.
type Stream struct {
	SIM     string
	Channel uint8
	// Version is the header layout the camera sends, read off its first packet.
	Version jt808.Version
	Remote  string
	Started time.Time

	mu      sync.Mutex
	packets int
	bytes   int64
	frames  int
}

// Counts reports what has come through: packets, bytes and whole frames.
func (s *Stream) Counts() (packets int, bytes int64, frames int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.packets, s.bytes, s.frames
}

type Server struct {
	cfg Config
	log *slog.Logger

	mu       sync.Mutex
	listener net.Listener
	conns    map[net.Conn]struct{}
	closed   bool
}

func New(cfg Config) *Server {
	if cfg.IdleTimeout == 0 {
		cfg.IdleTimeout = DefaultIdleTimeout
	}
	if cfg.MaxFrame == 0 {
		cfg.MaxFrame = DefaultMaxFrame
	}
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Server{cfg: cfg, log: log, conns: map[net.Conn]struct{}{}}
}

func (s *Server) ListenAndServe() error {
	l, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	return s.Serve(l)
}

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
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return nil
			}
			return err
		}
		s.track(conn, true)
		go func() {
			defer s.track(conn, false)
			s.guarded(conn, func() { s.read(conn) })
		}()
	}
}

// guarded runs fn and turns a panic, from this package or from a callback, into a
// closed connection: the process and every other camera stay up.
func (s *Server) guarded(conn net.Conn, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Error("stream connection panicked",
				slog.String("remote", conn.RemoteAddr().String()),
				slog.Any("panic", r),
				slog.String("stack", string(debug.Stack())))
			_ = conn.Close()
		}
	}()
	fn()
}

func (s *Server) track(c net.Conn, add bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if add {
		s.conns[c] = struct{}{}
		return
	}
	delete(s.conns, c)
	_ = c.Close()
}

// Close stops the listener and drops every camera with it: a media server that is
// going away has nothing to hand the streams over to.
func (s *Server) Close() error {
	s.mu.Lock()
	s.closed = true
	l := s.listener
	conns := make([]net.Conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()

	var err error
	if l != nil {
		err = l.Close()
	}
	for _, c := range conns {
		_ = c.Close()
	}
	return err
}

func (s *Server) read(conn net.Conn) {
	st := &Stream{Remote: conn.RemoteAddr().String(), Started: time.Now()}
	joiner := &Joiner{MaxFrame: s.cfg.MaxFrame, MaxChannels: s.cfg.MaxChannels}
	buf := make([]byte, 0, DefaultReadBuffer*2)
	chunk := make([]byte, DefaultReadBuffer)
	opened := false

	var fail error
	for {
		_ = conn.SetReadDeadline(time.Now().Add(s.cfg.IdleTimeout))
		n, err := conn.Read(chunk)
		if n > 0 {
			buf = append(buf, chunk[:n]...)
			used, perr := s.drain(st, joiner, buf, &opened)
			if used > 0 {
				buf = buf[:copy(buf, buf[used:])]
			}
			if perr != nil {
				fail = perr
				break
			}
			// A buffer this full without a whole packet in it means the length field
			// lied; nothing further on this connection can be trusted.
			if len(buf) > s.cfg.MaxFrame {
				fail = ErrMagic
				break
			}
		}
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				fail = err
			}
			break
		}
	}
	if s.cfg.OnClose != nil && opened {
		s.cfg.OnClose(st, fail)
	}
}

// drain parses every whole packet in buf and reports how many bytes it consumed.
func (s *Server) drain(st *Stream, j *Joiner, buf []byte, opened *bool) (int, error) {
	off := 0
	if !*opened {
		v, err := Detect(buf)
		if err != nil {
			return 0, nil
		}
		st.Version = v
	}
	for {
		p, used, err := ParseVersion(buf[off:], st.Version)
		if errors.Is(err, ErrShort) {
			return off, nil
		}
		if err != nil {
			return off, err
		}
		off += used

		if !*opened {
			st.SIM, st.Channel = p.Camera(), p.Channel
			*opened = true
			if s.cfg.OnOpen != nil {
				s.cfg.OnOpen(st)
			}
		}
		st.mu.Lock()
		st.packets++
		st.bytes += int64(used)
		st.mu.Unlock()

		if f := j.Push(p); f != nil {
			st.mu.Lock()
			st.frames++
			st.mu.Unlock()
			if s.cfg.OnFrame != nil {
				s.cfg.OnFrame(st, f)
			}
		}
	}
}
