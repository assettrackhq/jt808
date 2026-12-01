// ABOUTME: The small conventions the dialect adds to JT/T 808 — NUL-terminated GBK text,
// ABOUTME: a three-byte BCD date, and a body that is read strictly in order.

package streamax

import (
	"bytes"
	"encoding/binary"

	"github.com/assettrackhq/jt808"
)

// Date is the three-byte BCD date the plan messages carry: a day with no clock, because a
// day's roster is a day and not an instant. Year counts from 2000, as everywhere in the
// standard.
type Date struct {
	Year  uint8
	Month uint8
	Day   uint8
}

// DecodeDate reads three BCD bytes. It reports false if the slice is short or holds a
// nibble above nine, which is how a device that has never had its clock set reads.
func DecodeDate(b []byte) (Date, bool) {
	if len(b) < 3 {
		return Date{}, false
	}
	var d Date
	for i, f := range [3]*uint8{&d.Year, &d.Month, &d.Day} {
		hi, lo := b[i]>>4, b[i]&0x0f
		if hi > 9 || lo > 9 {
			return Date{}, false
		}
		*f = hi*10 + lo
	}
	return d, true
}

// AppendBCD writes the date as its three BCD bytes.
func (d Date) AppendBCD(dst []byte) []byte {
	return append(dst, bcdByte(d.Year), bcdByte(d.Month), bcdByte(d.Day))
}

// IsZero reports the date a terminal sends when it has none to send.
func (d Date) IsZero() bool { return d == Date{} }

// String writes the date as YYYY-MM-DD.
func (d Date) String() string {
	var b [10]byte
	return string(append(b[:0],
		'2', '0', '0'+d.Year/10, '0'+d.Year%10, '-',
		'0'+d.Month/10, '0'+d.Month%10, '-',
		'0'+d.Day/10, '0'+d.Day%10))
}

func bcdByte(v uint8) byte { return (v/10)<<4 | v%10 }

// reader walks a body in order. The dialect mixes fixed-width fields with strings that
// carry no length in front of them, so a body cannot be addressed by offset: it is read
// field by field, and the first read that runs past the end leaves the reader short. Every
// later read inherits that, and the decoder asks once, at the end, with err.
type reader struct {
	b     []byte
	short bool
}

func (r *reader) take(n int) []byte {
	if r.short || len(r.b) < n {
		r.short = true
		return nil
	}
	b := r.b[:n]
	r.b = r.b[n:]
	return b
}

func (r *reader) u8() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u16() uint16 {
	if b := r.take(2); b != nil {
		return binary.BigEndian.Uint16(b)
	}
	return 0
}

func (r *reader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.BigEndian.Uint32(b)
	}
	return 0
}

// time reads the six-byte BCD clock. An unreadable one comes back as the zero Time rather
// than failing the body, as in the root package's own extensions.
func (r *reader) time() jt808.Time {
	if b := r.take(6); b != nil {
		t, _ := jt808.DecodeTime(b)
		return t
	}
	return jt808.Time{}
}

func (r *reader) date() Date {
	if b := r.take(3); b != nil {
		d, _ := DecodeDate(b)
		return d
	}
	return Date{}
}

// z reads a NUL-terminated string. No byte of a GBK sequence is zero, so the terminator is
// unambiguous; text that reaches the end of the body without one leaves the reader short.
func (r *reader) z() string {
	if r.short {
		return ""
	}
	i := bytes.IndexByte(r.b, 0)
	if i < 0 {
		r.short = true
		return ""
	}
	s := string(r.b[:i])
	r.b = r.b[i+1:]
	return s
}

// rest takes the text the body ends with. The layout gives it no length, but every capture
// terminates it anyway, so the NUL comes off here and appendRest puts it back.
func (r *reader) rest() string {
	if r.short {
		return ""
	}
	b := r.b
	r.b = nil
	return string(bytes.TrimRight(b, "\x00"))
}

// cut takes the text in front of a fixed tail, which is how the dialect's three width-less
// strings are measured: the tail behind them has a known width, so the text is whatever is
// left of the body once the tail is counted off the end.
func (r *reader) cut(tail int) string {
	if r.short || len(r.b) < tail {
		r.short = true
		return ""
	}
	at := len(r.b) - tail
	s := bytes.TrimRight(r.b[:at], "\x00")
	r.b = r.b[at:]
	return string(s)
}

// tail is whatever the named fields did not claim. Two of the published captures carry
// bytes the layout does not name, and they are kept rather than guessed at.
func (r *reader) tail() []byte {
	if r.short {
		return nil
	}
	b := r.b
	r.b = nil
	if len(b) == 0 {
		return nil
	}
	return b
}

// left is how much of the body has not been read.
func (r *reader) left() int {
	if r.short {
		return 0
	}
	return len(r.b)
}

// err reports a body that ended before its fields did.
func (r *reader) err() error {
	if r.short {
		return jt808.ErrBodyLength
	}
	return nil
}

// appendZ writes text and its terminator.
func appendZ(dst []byte, s string) []byte { return append(append(dst, s...), 0) }
