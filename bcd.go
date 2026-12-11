// ABOUTME: The two encodings JT/T 808 carries text in: BCD clocks and BCD terminal numbers.
// ABOUTME: A clock is kept as six small integers rather than a string — parsing one is on the hot path.
package jt808

import "time"

// Time is the six-byte BCD clock of the standard: YYMMDDhhmmss in the device's zone,
// which the standard fixes at GMT+8 and most vendors leave configurable. It is a value,
// not a time.Time, because a report carries two of them and most are never looked at.
type Time struct {
	Year   uint8 // years since 2000
	Month  uint8
	Day    uint8
	Hour   uint8
	Minute uint8
	Second uint8
}

// DecodeTime reads six BCD bytes. A nibble above nine is a device writing rubbish into
// its clock, which happens before the GNSS fix lands, so it is reported rather than
// silently turned into a date in the year 20-something.
func DecodeTime(b []byte) (Time, bool) {
	if len(b) < 6 {
		return Time{}, false
	}
	var t Time
	fields := [6]*uint8{&t.Year, &t.Month, &t.Day, &t.Hour, &t.Minute, &t.Second}
	for i, f := range fields {
		hi, lo := b[i]>>4, b[i]&0x0f
		if hi > 9 || lo > 9 {
			return Time{}, false
		}
		*f = hi*10 + lo
	}
	return t, true
}

// AppendBCD writes the clock back in the standard's six bytes.
func (t Time) AppendBCD(dst []byte) []byte {
	return append(dst,
		bcdByte(t.Year), bcdByte(t.Month), bcdByte(t.Day),
		bcdByte(t.Hour), bcdByte(t.Minute), bcdByte(t.Second))
}

// IsZero reports the all-zero clock a device sends before it knows what time it is.
func (t Time) IsZero() bool { return t == Time{} }

// In turns the device's reading into an instant. A field outside its range, a day the
// month does not have or a clock past 23:59:59 is not a date, so the zero time comes
// back instead of an instant that time.Date would have normalised into another one;
// the same goes for month or day zero. The caller decides what to put in its place and the caller decides what to put in its place. A nil
// location means UTC rather than a panic: a clock is read in places where the zone is
// a setting somebody forgot to pass.
func (t Time) In(loc *time.Location) time.Time {
	if t.Month == 0 || t.Month > 12 || t.Day == 0 || t.Hour > 23 || t.Minute > 59 || t.Second > 59 {
		return time.Time{}
	}
	year := 2000 + int(t.Year)
	if int(t.Day) > daysIn(time.Month(t.Month), year) {
		return time.Time{}
	}
	if loc == nil {
		loc = time.UTC
	}
	return time.Date(2000+int(t.Year), time.Month(t.Month), int(t.Day),
		int(t.Hour), int(t.Minute), int(t.Second), 0, loc)
}

func daysIn(m time.Month, year int) int {
	// day 0 of the next month is the last day of this one
	return time.Date(year, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// AppendString writes the clock as YYYYMMDDhhmmss, which is how alarm numbers spell it.
func (t Time) AppendString(dst []byte) []byte {
	dst = append(dst, '2', '0')
	for _, v := range [6]uint8{t.Year, t.Month, t.Day, t.Hour, t.Minute, t.Second} {
		dst = append(dst, '0'+v/10, '0'+v%10)
	}
	return dst
}

func (t Time) String() string {
	var buf [16]byte
	return string(t.AppendString(buf[:0]))
}

func bcdByte(v uint8) byte { return (v/10)<<4 | (v % 10) }

// Phone decodes the terminal number: BCD nibbles, left-padded with zeros to fill the
// field. Leading zeros are the padding, not part of the number, so they go.
//
// A nibble above nine is out of spec but real — some terminals pad with 0xf — so it is
// rendered as a hex digit instead of being rejected: the number's only job is to be a
// stable key, and refusing the device would lose its data.
func Phone(bcd []byte) string {
	var buf [32]byte
	out := buf[:0]
	for _, b := range bcd {
		out = append(out, hexDigit(b>>4), hexDigit(b&0x0f))
	}
	i := 0
	for i < len(out)-1 && out[i] == '0' {
		i++
	}
	return string(out[i:])
}

// AppendPhone writes a terminal number back as BCD in size bytes, left-padded.
func AppendPhone(dst []byte, phone string, size int) []byte {
	pad := 2*size - len(phone)
	if pad < 0 {
		phone, pad = phone[len(phone)-2*size:], 0
	}
	var buf [40]byte
	digits := buf[:0]
	for range pad {
		digits = append(digits, '0')
	}
	digits = append(digits, phone...)
	for i := 0; i < len(digits); i += 2 {
		dst = append(dst, hexValue(digits[i])<<4|hexValue(digits[i+1]))
	}
	return dst
}

func hexDigit(n byte) byte {
	if n < 10 {
		return '0' + n
	}
	return 'a' + n - 10
}

func hexValue(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	}
	return 0
}
