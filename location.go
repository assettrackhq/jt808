// ABOUTME: The location report (0x0200) and its batch form (0x0704) — the message a fleet sends all day.
// ABOUTME: Decoding reuses the caller's struct and never copies an addition, so a steady fleet allocates nothing.
package jt808

import "encoding/binary"

// locationBase is the fixed part of a report: alarms, status, position, clock.
const locationBase = 28

// Status word bits, table 25. Only the ones that change how a position is read are
// named; the rest of the word is on Status for whoever needs it.
const (
	statusACC = 1 << iota
	statusFix
	statusSouth
	statusWest
)

// Location is one position report. Additions alias the message body, and Decode reuses
// the slice, so one Location per connection decodes a whole session without allocating.
type Location struct {
	Alarm     uint32
	Status    uint32
	Lat, Lon  uint32 // degrees × 1e6, unsigned — the hemisphere is in Status
	Altitude  uint16 // metres
	Speed     uint16 // 1/10 km/h
	Heading   uint16 // degrees clockwise from north
	Time      Time
	TimeValid bool
	Additions []Addition
}

// Addition is one entry of the variable part: an id and its bytes, untouched. What
// they mean depends on the id, the edition and sometimes the vendor, so the decision
// is left to the caller instead of being guessed here.
type Addition struct {
	ID   uint8
	Data []byte
}

// Fix reports whether the position is a GNSS fix. Without it the row still carries the
// alarms and the clock, and its coordinates mean nothing.
func (l *Location) Fix() bool   { return l.Status&statusFix != 0 }
func (l *Location) ACC() bool   { return l.Status&statusACC != 0 }
func (l *Location) South() bool { return l.Status&statusSouth != 0 }
func (l *Location) West() bool  { return l.Status&statusWest != 0 }

// Degrees returns the signed position the hemisphere bits describe.
func (l *Location) Degrees() (lat, lon float64) {
	lat, lon = float64(l.Lat)/1e6, float64(l.Lon)/1e6
	if l.South() {
		lat = -lat
	}
	if l.West() {
		lon = -lon
	}
	return lat, lon
}

// Addition returns the bytes of one addition, or false when the report has none.
func (l *Location) Addition(id uint8) ([]byte, bool) {
	for i := range l.Additions {
		if l.Additions[i].ID == id {
			return l.Additions[i].Data, true
		}
	}
	return nil, false
}

// Decode reads a 0x0200 body. A malformed addition ends the list rather than the
// message: the position itself is already known and is worth keeping.
func (l *Location) Decode(body []byte) error {
	if len(body) < locationBase {
		return ErrBodyLength
	}
	l.Alarm = binary.BigEndian.Uint32(body)
	l.Status = binary.BigEndian.Uint32(body[4:])
	l.Lat = binary.BigEndian.Uint32(body[8:])
	l.Lon = binary.BigEndian.Uint32(body[12:])
	l.Altitude = binary.BigEndian.Uint16(body[16:])
	l.Speed = binary.BigEndian.Uint16(body[18:])
	l.Heading = binary.BigEndian.Uint16(body[20:])
	l.Time, l.TimeValid = DecodeTime(body[22:28])

	l.Additions = l.Additions[:0]
	rest := body[locationBase:]
	for len(rest) >= 2 {
		size := int(rest[1])
		if len(rest) < 2+size {
			return ErrBodyLength
		}
		l.Additions = append(l.Additions, Addition{ID: rest[0], Data: rest[2 : 2+size]})
		rest = rest[2+size:]
	}
	return nil
}

// AppendBody writes the report back out, additions included.
func (l *Location) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, l.Alarm)
	dst = binary.BigEndian.AppendUint32(dst, l.Status)
	dst = binary.BigEndian.AppendUint32(dst, l.Lat)
	dst = binary.BigEndian.AppendUint32(dst, l.Lon)
	dst = binary.BigEndian.AppendUint16(dst, l.Altitude)
	dst = binary.BigEndian.AppendUint16(dst, l.Speed)
	dst = binary.BigEndian.AppendUint16(dst, l.Heading)
	dst = l.Time.AppendBCD(dst)
	for _, a := range l.Additions {
		dst = append(dst, a.ID, uint8(len(a.Data)))
		dst = append(dst, a.Data...)
	}
	return dst
}

// Batch is 0x0704: what a terminal buffered while it had no network.
type Batch struct {
	// Stored is 1 when these are blind-spot reports rather than live ones.
	Stored byte
	Items  []Location
}

// Decode reads a batch, reusing each item's addition slice from the previous call.
func (b *Batch) Decode(body []byte) error {
	if len(body) < 3 {
		return ErrBodyLength
	}
	count := int(binary.BigEndian.Uint16(body))
	b.Stored = body[2]
	// Every item is a length prefix and at least the fixed part of a report, so the
	// count in the header cannot be believed past what the body could hold.
	if count > (len(body)-3)/(2+locationBase) {
		return ErrBodyLength
	}

	if cap(b.Items) < count {
		items := make([]Location, count)
		copy(items, b.Items)
		b.Items = items
	}
	b.Items = b.Items[:0]

	rest := body[3:]
	for range count {
		if len(rest) < 2 {
			return ErrBodyLength
		}
		size := int(binary.BigEndian.Uint16(rest))
		if len(rest) < 2+size {
			return ErrBodyLength
		}
		// Extending rather than appending keeps the item that was there, and with it
		// the addition slice it already grew.
		b.Items = b.Items[:len(b.Items)+1]
		if err := b.Items[len(b.Items)-1].Decode(rest[2 : 2+size]); err != nil {
			return err
		}
		rest = rest[2+size:]
	}
	return nil
}

// AppendBody writes a batch back out.
func (b *Batch) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(b.Items)))
	dst = append(dst, b.Stored)
	for i := range b.Items {
		at := len(dst)
		dst = append(dst, 0, 0)
		dst = b.Items[i].AppendBody(dst)
		binary.BigEndian.PutUint16(dst[at:], uint16(len(dst)-at-2))
	}
	return dst
}
