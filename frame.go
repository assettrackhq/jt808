// ABOUTME: The link layer: 0x7e delimiters, the two escape sequences and the XOR checksum.
// ABOUTME: Everything here appends into a buffer the caller owns, so a busy socket stops allocating.
package jt808

import (
	"bytes"
	"errors"
	"io"
)

// Delimiter opens and closes every frame on the wire.
const Delimiter = 0x7e

const (
	escape     = 0x7d
	escape7d   = 0x01 // 0x7d 0x01 stands for 0x7d
	escape7e   = 0x02 // 0x7d 0x02 stands for 0x7e
	defaultMax = 64 << 10
)

var (
	ErrShortFrame  = errors.New("jt808: frame shorter than a header")
	ErrEscape      = errors.New("jt808: unknown escape sequence")
	ErrChecksum    = errors.New("jt808: checksum mismatch")
	ErrBodyLength  = errors.New("jt808: body length disagrees with the frame")
	ErrFrameTooBig = errors.New("jt808: frame past the configured limit")
)

// Frame takes the next complete frame off the front of buf, delimiters included.
// A nil frame means buf does not hold a whole one yet; rest is what to keep and
// read more into.
//
// rest begins at the closing delimiter, because terminals are allowed to let one
// delimiter both close a frame and open the next. Leading rubbish — a half frame from
// a reconnect, a stray keep-alive byte — is dropped: the delimiter is the only
// synchronisation this protocol has.
func Frame(buf []byte) (frame, rest []byte) {
	start := bytes.IndexByte(buf, Delimiter)
	if start < 0 {
		return nil, buf[:0]
	}
	// A run of delimiters between frames is legal padding.
	for start+1 < len(buf) && buf[start+1] == Delimiter {
		start++
	}
	end := bytes.IndexByte(buf[start+1:], Delimiter)
	if end < 0 {
		return nil, buf[start:]
	}
	end += start + 1
	return buf[start : end+1], buf[end:]
}

// Unescape appends the payload of one frame to dst and verifies its checksum. The
// returned slice is the packet: header, body and the checksum byte are all in it.
func Unescape(dst, frame []byte) ([]byte, error) {
	if len(frame) < 2 || frame[0] != Delimiter || frame[len(frame)-1] != Delimiter {
		return dst, ErrShortFrame
	}
	body := frame[1 : len(frame)-1]

	start := len(dst)
	if i := bytes.IndexByte(body, escape); i < 0 {
		dst = append(dst, body...) // nothing to undo, which is the usual case
	} else {
		dst = append(dst, body[:i]...)
		for ; i < len(body); i++ {
			if body[i] != escape {
				dst = append(dst, body[i])
				continue
			}
			i++
			if i == len(body) {
				return dst, ErrEscape
			}
			switch body[i] {
			case escape7d:
				dst = append(dst, escape)
			case escape7e:
				dst = append(dst, Delimiter)
			default:
				return dst, ErrEscape
			}
		}
	}

	packet := dst[start:]
	if len(packet) == 0 {
		return dst, ErrShortFrame
	}
	if Checksum(packet) != 0 {
		return dst, ErrChecksum
	}
	return packet, nil
}

// Checksum is the XOR of every byte. Run over a packet that already carries its own
// checksum it comes out zero, which is how a frame is verified.
func Checksum(b []byte) byte {
	var c byte
	for _, v := range b {
		c ^= v
	}
	return c
}

// AppendFrame escapes packet, appends its checksum and wraps the result in delimiters.
func AppendFrame(dst, packet []byte) []byte {
	dst = append(dst, Delimiter)
	dst = appendEscaped(dst, packet)
	dst = appendEscaped(dst, []byte{Checksum(packet)})
	return append(dst, Delimiter)
}

func appendEscaped(dst, src []byte) []byte {
	for {
		i := bytes.IndexAny(src, "\x7d\x7e")
		if i < 0 {
			return append(dst, src...)
		}
		dst = append(dst, src[:i]...)
		if src[i] == escape {
			dst = append(dst, escape, escape7d)
		} else {
			dst = append(dst, escape, escape7e)
		}
		src = src[i+1:]
	}
}

// Scanner reads frames off a stream and decodes them one at a time.
//
// The message a Scan produces points into the scanner's own buffer and is overwritten
// by the next Scan. That is the point: a camera reporting every few seconds forever
// should not make the platform allocate.
type Scanner struct {
	r       io.Reader
	raw     []byte // bytes read, not yet framed
	packet  []byte // the current frame, unescaped
	msg     Message
	err     error
	max     int
	dropped int64
	last    error
}

// NewScanner reads from r, refusing frames larger than max bytes (zero means 64 KiB).
func NewScanner(r io.Reader, max int) *Scanner {
	if max <= 0 {
		max = defaultMax
	}
	return &Scanner{r: r, max: max, raw: make([]byte, 0, 4096), packet: make([]byte, 0, 1024)}
}

// Scan reads until one whole message is decoded. It returns false at the end of the
// stream and on a read error.
//
// A frame that fails its checksum, or a header that makes no sense, is skipped and
// counted rather than ending the scan: one corrupted frame on a bad link must not
// cost a camera its session and everything it had left to say.
func (s *Scanner) Scan() bool {
	for {
		frame, rest := Frame(s.raw)
		if frame == nil {
			s.raw = s.compact(rest)
			if !s.fill() {
				return false
			}
			continue
		}
		packet, err := Unescape(s.packet[:0], frame)
		s.packet, s.raw = packet, rest
		if err == nil {
			err = s.msg.Decode(packet)
		}
		if err != nil {
			s.dropped++
			s.last = err
			continue
		}
		return true
	}
}

// Dropped counts the frames this scanner could not read. A steady stream of them is a
// link problem, and the number is the only way anyone finds out.
func (s *Scanner) Dropped() int64 { return s.dropped }

// LastDropped is why the last dropped frame was dropped.
func (s *Scanner) LastDropped() error { return s.last }

// Message is the last message decoded, valid until the next Scan.
func (s *Scanner) Message() *Message { return &s.msg }

// Err is why Scan stopped: nil at a clean end of stream, io.EOF never surfaces here.
func (s *Scanner) Err() error {
	if errors.Is(s.err, io.EOF) {
		return nil
	}
	return s.err
}

// Buffered is what has been read but not yet framed. The attachment channel needs it:
// it carries raw file data between messages, which is not framed at all.
func (s *Scanner) Buffered() []byte { return s.raw }

// compact moves the unconsumed tail to the front so the buffer stops growing.
func (s *Scanner) compact(rest []byte) []byte {
	if len(rest) == 0 {
		return s.raw[:0]
	}
	if &rest[0] == &s.raw[0] {
		return rest
	}
	return append(s.raw[:0], rest...)
}

func (s *Scanner) fill() bool {
	if len(s.raw) >= s.max {
		s.err = ErrFrameTooBig
		return false
	}
	if len(s.raw) == cap(s.raw) {
		s.raw = append(s.raw, 0)[:len(s.raw)]
	}
	n, err := s.r.Read(s.raw[len(s.raw):cap(s.raw)])
	s.raw = s.raw[:len(s.raw)+n]
	if err != nil && n == 0 {
		s.err = err
		return false
	}
	return true
}
