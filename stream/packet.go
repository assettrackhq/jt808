// ABOUTME: JT/T 1078 media packets: the RTP-shaped envelope a camera pushes video in, and frame reassembly.
// ABOUTME: Three header layouts share one magic number — video carries frame intervals, audio does not,
// ABOUTME: pass-through carries no clock at all — and reading the wrong one shifts every field after it.
package stream

import (
	"encoding/binary"
	"errors"

	"github.com/assettrackhq/jt808"
)

// Magic is the four bytes every packet starts with. The standard calls it a frame
// header; the top bit is a version marker some cameras set, so it is masked off.
const Magic = 0x30316364

// MaxPayload is the most a packet may carry by the standard. Parse does not hold
// cameras to it, as some send more and the length field is all a reader needs.
const MaxPayload = 950

var (
	// ErrShort means the buffer holds a prefix of a packet, not a broken one: read more.
	ErrShort = errors.New("jt1078: packet is not whole yet")
	// ErrMagic means the reader is not aligned to a packet boundary. There is no
	// resynchronising from here — the stream is not what it claims to be.
	ErrMagic = errors.New("jt1078: no packet header where one was expected")
)

// Codecs, the payload type in the low seven bits of byte 5. The standard's table 12:
// audio is 1..28, video starts at 98. What a camera sends is a setting on the camera,
// so it is read rather than assumed.
const (
	CodecH264 uint8 = 98
	CodecH265 uint8 = 99
	CodecAVS  uint8 = 100
	CodecSVAC uint8 = 101
)

// Payload types, the high nibble of byte 15.
const (
	FrameI      uint8 = 0
	FrameP      uint8 = 1
	FrameB      uint8 = 2
	Audio       uint8 = 3
	Passthrough uint8 = 4
)

// Subpackage flags, the low nibble of byte 15. A frame larger than the network's
// appetite arrives as First, Middle… Last; anything that fits arrives Atomic.
const (
	Atomic uint8 = 0
	First  uint8 = 1
	Last   uint8 = 2
	Middle uint8 = 3
)

// Packet is one JT/T 1078 packet. Payload points into the buffer it was parsed from.
type Packet struct {
	// Version is the header layout: 2019 widened the SIM from six BCD bytes to ten,
	// which moves every field after it by four.
	Version jt808.Version
	Seq     uint16
	// SIM is the camera's number as the header carries it, BCD and right-aligned: a
	// 2013 header fills SIM[4:]. It stays raw because turning it into a string
	// allocates, and a stream sends this header a hundred times a second — the session
	// does it once, with Camera.
	SIM [10]byte
	// PT is the codec, one of the Codec constants.
	PT uint8
	// Mark is the RTP marker bit: the camera sets it on the packet that ends a frame.
	// The subpackage flag says the same thing, and cameras disagree about which they
	// fill in, so it is carried rather than relied on.
	Mark      bool
	Channel   uint8
	Type      uint8
	Subpacket uint8
	// Timestamp is the camera's own clock in milliseconds. Pass-through packets have
	// none, and it is zero for them.
	Timestamp uint64
	// LastIFrame and LastFrame are milliseconds since those, and only video has them.
	LastIFrame uint16
	LastFrame  uint16
	Payload    []byte
}

// Video says whether this packet carries a picture rather than sound or a tunnel.
func (p Packet) Video() bool { return p.Type <= FrameB }

// Camera is the digits of the SIM as a string, without the leading zeros. It
// allocates: call it once per connection and compare the raw bytes after that.
func (p Packet) Camera() string { return jt808.Phone(p.SIM[:]) }

// Number is the reverse, for anything that writes packets rather than reads them. It
// fits either layout as long as the number has no more than twelve digits.
func Number(digits string) (sim [10]byte) {
	copy(sim[:], jt808.AppendPhone(nil, digits, len(sim)))
	return sim
}

// fixedSize is the part of the header every packet has, up to the data type byte.
func fixedSize(v jt808.Version) int { return 10 + v.PhoneLen() }

// headerSize is where the body length sits, plus its own two bytes. The layouts differ
// by exactly the fields the standard leaves out, which is why this is arithmetic and
// not a constant.
func headerSize(dataType uint8, v jt808.Version) int {
	n := fixedSize(v) + 2
	if dataType != Passthrough {
		n += 8
	}
	if dataType <= FrameB {
		n += 4
	}
	return n
}

// Parse reads one 2013 packet from the front of b and says how many bytes it used.
func Parse(b []byte) (Packet, int, error) { return ParseVersion(b, jt808.V2013) }

// ParseVersion reads one packet in the layout of the given edition.
func ParseVersion(b []byte, v jt808.Version) (Packet, int, error) {
	fixed := fixedSize(v)
	if len(b) < fixed {
		return Packet{}, 0, ErrShort
	}
	if binary.BigEndian.Uint32(b)&0x7fffffff != Magic {
		return Packet{}, 0, ErrMagic
	}
	sim := v.PhoneLen()
	p := Packet{Version: v}
	p.Mark = b[5]&0x80 != 0
	p.PT = b[5] & 0x7f
	p.Seq = binary.BigEndian.Uint16(b[6:])
	copy(p.SIM[len(p.SIM)-sim:], b[8:8+sim])
	p.Channel = b[fixed-2]
	p.Type, p.Subpacket = b[fixed-1]>>4, b[fixed-1]&0x0f

	head := headerSize(p.Type, v)
	if len(b) < head {
		return Packet{}, 0, ErrShort
	}
	at := fixed
	if p.Type != Passthrough {
		p.Timestamp = binary.BigEndian.Uint64(b[at:])
		at += 8
	}
	if p.Type <= FrameB {
		p.LastIFrame = binary.BigEndian.Uint16(b[at:])
		p.LastFrame = binary.BigEndian.Uint16(b[at+2:])
		at += 4
	}
	size := int(binary.BigEndian.Uint16(b[at:]))
	at += 2
	if len(b) < at+size {
		return Packet{}, 0, ErrShort
	}
	p.Payload = b[at : at+size]
	return p, at + size, nil
}

// Detect tells the editions apart from the front of a connection's stream, as the
// header names none. Each layout is read, and one counts when its type and subpackage
// flag are ones the standard defines and its length lands on the end of b or on the
// next packet's magic. 2013 wins when both do, and the answer waits, with ErrShort,
// while the 2013 reading still needs more bytes: a 2019 packet that merely looks
// whole is not proof, and the 2013 length is at most 64 KiB away from settling it.
// When neither layout fits, the answer is 2013, and parsing reports what is wrong.
func Detect(b []byte) (jt808.Version, error) {
	verdict := func(v jt808.Version) error {
		p, n, err := ParseVersion(b, v)
		switch {
		case err != nil:
			return err
		case p.Type > Passthrough || p.Subpacket > Middle:
			return ErrMagic
		case n == len(b):
			return nil
		case len(b) < n+4:
			return ErrShort
		case binary.BigEndian.Uint32(b[n:])&0x7fffffff != Magic:
			return ErrMagic
		}
		return nil
	}
	old := verdict(jt808.V2013)
	if old == nil || errors.Is(old, ErrShort) {
		return jt808.V2013, old
	}
	switch err := verdict(jt808.V2019); {
	case err == nil:
		return jt808.V2019, nil
	case errors.Is(err, ErrShort):
		return jt808.V2013, err
	}
	return jt808.V2013, nil
}

// AppendTo writes the packet back onto dst, in the layout Version names. The camera simulator and the tests build
// their streams with it, so the reader is never checked against a hand-written buffer.
func (p Packet) AppendTo(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, Magic)
	pt := p.PT
	if pt == 0 {
		pt = CodecH264 // what every camera in the field sends, and a useful default
	}
	// Version 2, no padding, no extension, one source.
	if p.Mark {
		pt |= 0x80
	}
	dst = append(dst, 0x81, pt)
	dst = binary.BigEndian.AppendUint16(dst, p.Seq)
	dst = append(dst, p.SIM[len(p.SIM)-p.Version.PhoneLen():]...)
	dst = append(dst, p.Channel, p.Type<<4|p.Subpacket)
	if p.Type != Passthrough {
		dst = binary.BigEndian.AppendUint64(dst, p.Timestamp)
	}
	if p.Type <= FrameB {
		dst = binary.BigEndian.AppendUint16(dst, p.LastIFrame)
		dst = binary.BigEndian.AppendUint16(dst, p.LastFrame)
	}
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(p.Payload)))
	return append(dst, p.Payload...)
}

// Frame is one picture put back together from the packets that carried it.
//
// Data is not owned by the receiver: it aliases either the read buffer or the joiner's
// own, and both are reused by the next packet on that connection. Write it, or copy it,
// before the callback returns — the same rule the rest of this library follows.
type Frame struct {
	Channel   uint8
	Type      uint8
	Codec     uint8
	Timestamp uint64
	Key       bool
	Data      []byte
}

// DefaultMaxFrame caps reassembly. A 1080p key frame is a couple of hundred kilobytes;
// anything past this is a length field that arrived wrong.
const DefaultMaxFrame = 4 << 20

// DefaultMaxChannels is what a connection may reassemble at once. The channel is a
// byte, and each one can hold a frame of up to MaxFrame.
const DefaultMaxChannels = 64

// Joiner turns packets back into frames, one running frame per channel. A camera may
// interleave its channels on one connection, so the channel is part of the key.
//
// It allocates while it learns how big a camera's frames are and then stops: each
// channel keeps its own reassembly buffer, which is why a frame it returns is only
// valid until the next packet on that channel.
type Joiner struct {
	MaxFrame int
	// MaxChannels bounds how many channels are tracked; zero means DefaultMaxChannels.
	// A packet for a channel past it is dropped and counted.
	MaxChannels int
	channels    map[uint8]*channel
	// dropped counts fragments that arrived without their opening packet, which is
	// what a reconnect in the middle of a frame looks like.
	dropped int
}

// channel is one camera view: the frame handed to the caller and the buffer behind it.
type channel struct {
	frame    Frame
	buf      []byte
	building bool
}

// Dropped is how many fragments were thrown away for having no start.
func (j *Joiner) Dropped() int { return j.dropped }

// Push takes one packet and returns a frame when that packet completed one.
func (j *Joiner) Push(p Packet) *Frame {
	if p.Type == Passthrough {
		return nil
	}
	if j.channels == nil {
		j.channels = map[uint8]*channel{}
	}
	c := j.channels[p.Channel]
	if c == nil {
		limit := j.MaxChannels
		if limit == 0 {
			limit = DefaultMaxChannels
		}
		if len(j.channels) >= limit {
			j.dropped++
			return nil
		}
		c = &channel{}
		j.channels[p.Channel] = c
	}
	max := j.MaxFrame
	if max == 0 {
		max = DefaultMaxFrame
	}

	switch p.Subpacket {
	case Atomic:
		if c.building {
			j.dropped++ // a half-received frame that will never be finished
		}
		c.building = false
		c.frame.head(p)
		// A frame that arrived in one packet is already contiguous in the read buffer:
		// there is nothing to join and nothing to copy.
		c.frame.Data = p.Payload
		return &c.frame
	case First:
		if c.building {
			j.dropped++
		}
		c.frame.head(p)
		c.buf = append(c.buf[:0], p.Payload...)
		c.building = true
		return nil
	default:
		if !c.building {
			j.dropped++
			return nil
		}
		if len(c.buf)+len(p.Payload) > max {
			c.building = false
			j.dropped++
			return nil
		}
		c.buf = append(c.buf, p.Payload...)
		if p.Subpacket != Last {
			return nil
		}
		c.building = false
		c.frame.Data = c.buf
		return &c.frame
	}
}

// head copies the fields a frame takes from the packet that opened it.
func (f *Frame) head(p Packet) {
	f.Channel, f.Type, f.Codec = p.Channel, p.Type, p.PT
	f.Timestamp, f.Key = p.Timestamp, p.Type == FrameI
}
