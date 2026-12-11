// ABOUTME: The attachment channel: a second listener a camera dials after a 0x9208 to upload an alarm's files.
// ABOUTME: It is not a JT/T 808 channel — file bytes travel raw between messages, so the reader handles both.
package attach

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"runtime/debug"
	"sync"
	"time"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/jsatl"
)

const (
	DefaultIdleTimeout  = 2 * time.Minute
	DefaultWriteTimeout = 10 * time.Second
	// DefaultMaxPacket is well past the 64 KiB runs cameras send, and short of a
	// length field that arrived corrupted.
	DefaultMaxPacket = 1 << 20
	// DefaultMaxFile caps one file. A minute of 1080p is a few megabytes.
	DefaultMaxFile = 64 << 20
	// DefaultMaxFiles is the most files one connection may open; the 0x1210 list
	// counts them in a byte.
	DefaultMaxFiles = 256
	// DefaultMaxUpload caps the buffers of all files in one connection together.
	DefaultMaxUpload = 256 << 20
	// DefaultMaxRuns caps the separate runs of one file that have arrived but do not
	// touch. A camera that lost a few packets leaves a few; hundreds is not a camera.
	DefaultMaxRuns = 4096
)

type Config struct {
	Addr         string
	IdleTimeout  time.Duration
	WriteTimeout time.Duration
	MaxPacket    int
	MaxFile      uint32
	// MaxFiles, MaxUpload and MaxRuns bound what one connection may hold: files opened,
	// bytes buffered across them, and disjoint runs inside one file.
	MaxFiles  int
	MaxUpload uint64
	MaxRuns   int
	Logger    *slog.Logger

	// OnStart is called when a camera names the alarm it is about to upload for.
	OnStart func(*Upload)
	// OnFile is called as soon as a file is whole, which is before the session ends.
	// Waiting for the socket to close would delay evidence for no reason.
	OnFile func(*Upload, *File)
	// OnDone is called once per session, with whatever never finished.
	OnDone func(*Upload, error)
}

type Server struct {
	cfg Config
	log *slog.Logger

	mu       sync.Mutex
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
	if cfg.MaxPacket == 0 {
		cfg.MaxPacket = DefaultMaxPacket
	}
	if cfg.MaxFile == 0 {
		cfg.MaxFile = DefaultMaxFile
	}
	if cfg.MaxFiles == 0 {
		cfg.MaxFiles = DefaultMaxFiles
	}
	if cfg.MaxUpload == 0 {
		cfg.MaxUpload = DefaultMaxUpload
	}
	if cfg.MaxRuns == 0 {
		cfg.MaxRuns = DefaultMaxRuns
	}
	log := cfg.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Server{cfg: cfg, log: log}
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
		go s.serve(conn)
	}
}

func (s *Server) Addr() net.Addr {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return nil
	}
	return s.listener.Addr()
}

func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.listener != nil {
		return s.listener.Close()
	}
	return nil
}

// session is one camera's upload connection.
type session struct {
	srv    *Server
	conn   net.Conn
	up     Upload
	opened bool
	serial uint16
	wbuf   []byte
	// current is the file the last 0x1211 opened, for cameras that send packets
	// without repeating the name they already gave.
	current *File
}

func (s *Server) serve(conn net.Conn) {
	sess := &session{srv: s, conn: conn, wbuf: make([]byte, 0, 256)}
	sess.up.limits = limits{file: s.cfg.MaxFile, files: s.cfg.MaxFiles, bytes: s.cfg.MaxUpload, runs: s.cfg.MaxRuns}
	err := sess.guarded(sess.run)
	_ = conn.Close()

	if sess.opened {
		// Whatever is still unfinished goes out now: half a clip is still evidence,
		// and the platform can see the size against what was promised.
		if s.cfg.OnDone != nil {
			_ = sess.guarded(func() error { s.cfg.OnDone(&sess.up, err); return nil })
		}
	}
}

// guarded runs fn and turns a panic, from this package or from a callback, into an
// error: one camera's connection ends, the process and every other camera stay up.
func (s *session) guarded(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			s.srv.log.Error("attachment connection panicked",
				slog.String("ident", s.up.Ident),
				slog.Any("panic", r),
				slog.String("stack", string(debug.Stack())))
			err = fmt.Errorf("attach: panic: %v", r)
		}
	}()
	return fn()
}

func (s *session) run() error {
	r := newReader(s.conn, s.srv.cfg.MaxPacket)
	for {
		if err := s.conn.SetReadDeadline(time.Now().Add(s.srv.cfg.IdleTimeout)); err != nil {
			return err
		}
		msg, pkt, err := r.next()
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return err
		case pkt != nil:
			if err := s.data(pkt); err != nil {
				s.srv.log.Warn("attachment packet refused, closing",
					slog.String("ident", s.up.Ident),
					slog.String("file", string(pkt.Name)),
					slog.Any("err", err))
				return err
			}
		case msg != nil:
			if err := s.message(msg); err != nil {
				s.srv.log.Warn("attachment message dropped",
					slog.String("ident", s.up.Ident),
					slog.String("command", msg.Header.ID.String()),
					slog.Any("err", err))
			}
		}
	}
}

func (s *session) message(msg *jt808.Message) error {
	switch msg.Header.ID {
	case jt808.MsgAlarmFiles:
		var list jsatl.FileList
		if err := list.Decode(msg.Body); err != nil {
			return err
		}
		s.up.Ident = jt808.Phone(msg.Header.Phone)
		s.up.Terminal, s.up.AlarmID, s.up.Sign = list.Terminal, list.AlarmID, list.Sign
		s.up.Declared = append(s.up.Declared[:0], list.Files...)
		s.opened = true
		if s.srv.cfg.OnStart != nil {
			s.srv.cfg.OnStart(&s.up)
		}
		return s.ack(msg)

	case jt808.MsgFileInfo:
		var info jsatl.FileInfo
		if err := info.Decode(msg.Body); err != nil {
			return err
		}
		if info.Size > s.srv.cfg.MaxFile {
			return errors.New("attach: file past the configured limit")
		}
		f, err := s.up.file(info.Name, info.Type, info.Size)
		if err != nil {
			return err
		}
		s.current = f
		return s.ack(msg)

	case jt808.MsgFileDone:
		var info jsatl.FileInfo
		if err := info.Decode(msg.Body); err != nil {
			return err
		}
		f, err := s.up.file(info.Name, info.Type, info.Size)
		if err != nil {
			return err
		}
		missing := f.Missing()
		reply := jsatl.FileReply{Name: f.Name, Type: f.Type, Missing: missing}
		if len(missing) > 0 {
			reply.Result = 1
		} else if s.srv.cfg.OnFile != nil {
			s.srv.cfg.OnFile(&s.up, f)
		}
		return s.send(msg.Header, jt808.MsgFileDoneReply, reply.AppendBody(nil))
	}
	return s.ack(msg)
}

func (s *session) data(p *jsatl.Packet) error {
	name := string(p.Name)
	f := s.current
	if f == nil || f.Name != name {
		var err error
		if f, err = s.up.file(name, 0, 0); err != nil {
			return err
		}
	}
	return f.write(p.Offset, p.Data)
}

func (s *session) ack(msg *jt808.Message) error {
	return s.send(msg.Header, jt808.MsgPlatformReply, jt808.GeneralReply{
		Serial: msg.Header.Serial,
		ID:     msg.Header.ID,
		Result: jt808.ResultOK,
	}.AppendBody(nil))
}

func (s *session) send(to jt808.Header, id jt808.MsgID, body []byte) error {
	s.serial++
	var err error
	s.wbuf, err = jt808.AppendPacket(s.wbuf[:0], to.Reply(id, s.serial), body)
	if err != nil {
		return err
	}
	if err := s.conn.SetWriteDeadline(time.Now().Add(s.srv.cfg.WriteTimeout)); err != nil {
		return err
	}
	_, err = s.conn.Write(s.wbuf)
	return err
}

// reader splits the attachment channel into its two kinds of traffic: framed JT/T 808
// messages and raw file packets, which are told apart by what a boundary starts with.
type reader struct {
	r      io.Reader
	buf    []byte
	packet []byte
	msg    jt808.Message
	pkt    jsatl.Packet
	max    int
	// consume is how much of buf the last call handed out, dropped at the next one.
	consume int
}

func newReader(r io.Reader, max int) *reader {
	return &reader{r: r, max: max, buf: make([]byte, 0, 64<<10), packet: make([]byte, 0, 1024)}
}

// next returns whichever comes first. Both point into the reader's buffer and are
// overwritten by the following call — which is also when the bytes they used are
// dropped, because compacting the buffer any earlier would pull the ground out from
// under the packet just handed over.
func (r *reader) next() (*jt808.Message, *jsatl.Packet, error) {
	if r.consume > 0 {
		r.buf = r.shift(r.buf[r.consume:])
		r.consume = 0
	}
	for {
		switch {
		case len(r.buf) == 0:
			// nothing to look at yet

		case r.buf[0] == jt808.Delimiter && len(r.buf) >= 5 && bytes.Equal(r.buf[1:5], jsatl.Magic[:]):
			// A frame's closing delimiter is left in place because it may open the
			// next one — but here what follows is file data, which is not framed
			// at all. Drop it rather than hunting for a delimiter inside a clip.
			r.buf = r.shift(r.buf[1:])
			continue

		case r.buf[0] == jt808.Delimiter:
			frame, rest := jt808.Frame(r.buf)
			if frame != nil {
				var err error
				r.packet, err = jt808.Unescape(r.packet[:0], frame)
				r.consume = len(r.buf) - len(rest)
				if err != nil || r.msg.Decode(r.packet) != nil {
					return nil, nil, nil // a bad frame is not a dead connection
				}
				return &r.msg, nil, nil
			}

		case len(r.buf) >= 4 && bytes.Equal(r.buf[:4], jsatl.Magic[:]):
			if used, _ := jsatl.DecodePacket(r.buf, &r.pkt); used > 0 {
				r.consume = used
				return nil, &r.pkt, nil
			}

		case len(r.buf) >= 4:
			// Neither a frame nor a packet: resynchronise on whichever comes next.
			r.buf = r.shift(r.buf[r.resync():])
			continue
		}
		if err := r.fill(); err != nil {
			return nil, nil, err
		}
	}
}

// resync finds where the next frame or packet could start, or the end of the buffer
// when nothing in it could.
func (r *reader) resync() int {
	for i := 1; i < len(r.buf); i++ {
		if r.buf[i] == jt808.Delimiter || r.buf[i] == jsatl.Magic[0] {
			return i
		}
	}
	return len(r.buf)
}

// shift moves the tail to the front so the buffer stops growing.
func (r *reader) shift(rest []byte) []byte {
	if len(rest) == 0 {
		return r.buf[:0]
	}
	return append(r.buf[:0], rest...)
}

func (r *reader) fill() error {
	if len(r.buf) >= r.max {
		return errors.New("attach: packet past the configured limit")
	}
	if len(r.buf) == cap(r.buf) {
		r.buf = append(r.buf, 0)[:len(r.buf)]
	}
	n, err := r.r.Read(r.buf[len(r.buf):cap(r.buf)])
	r.buf = r.buf[:len(r.buf)+n]
	if err != nil && n == 0 {
		return err
	}
	return nil
}
