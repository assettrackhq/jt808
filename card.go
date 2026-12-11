// ABOUTME: JT/T 1078 messages that steer what is already coming off the card: a playback,
// ABOUTME: an FTP upload, the month's calendar of recordings and the AOV event list.
package jt808

import "encoding/binary"

// PlaybackControl is 0x9202: pause, seek or speed up a playback 0x9201 started.
type PlaybackControl struct {
	Channel uint8
	Command uint8
	// Speed counts only for PlaybackFastForward and PlaybackRewind; see Speed1x.
	Speed uint8
	// Seek counts only for PlaybackSeek.
	Seek Time
}

// Values of PlaybackControl.Command, table 25.
const (
	PlaybackStart       uint8 = 0
	PlaybackPause       uint8 = 1
	PlaybackStop        uint8 = 2
	PlaybackFastForward uint8 = 3
	PlaybackRewind      uint8 = 4 // by key frame
	PlaybackSeek        uint8 = 5
	PlaybackKeyFrames   uint8 = 6
)

// Values of PlaybackControl.Speed and Playback.Speed. The field counts steps, not
// multiples: 3 is four times, and 0 means the speed does not apply.
const (
	SpeedNone uint8 = 0
	Speed1x   uint8 = 1
	Speed2x   uint8 = 2
	Speed4x   uint8 = 3
	Speed8x   uint8 = 4
	Speed16x  uint8 = 5
)

func (p PlaybackControl) AppendBody(dst []byte) []byte {
	dst = append(dst, p.Channel, p.Command, p.Speed)
	return p.Seek.AppendBCD(dst)
}

// Decode accepts the three-byte body some platforms send when the command is not a
// seek: the standard's own example in table 25 is one.
func (p *PlaybackControl) Decode(body []byte) error {
	if len(body) < 3 {
		return ErrBodyLength
	}
	p.Channel, p.Command, p.Speed = body[0], body[1], body[2]
	p.Seek, _ = DecodeTime(body[3:])
	return nil
}

// UploadControl is 0x9207: pause, resume or cancel the upload a 0x9206 started.
type UploadControl struct {
	Serial  uint16 // the 0x9206's serial
	Command uint8
}

// Values of UploadControl.Command, table 28.
const (
	UploadPause  uint8 = 0
	UploadResume uint8 = 1
	UploadCancel uint8 = 2
)

func (p UploadControl) AppendBody(dst []byte) []byte {
	return append(binary.BigEndian.AppendUint16(dst, p.Serial), p.Command)
}

func (p *UploadControl) Decode(body []byte) error {
	if len(body) < 3 {
		return ErrBodyLength
	}
	p.Serial = binary.BigEndian.Uint16(body)
	p.Command = body[2]
	return nil
}

// QueryCalendar is 0x920F: on which days of this month does the card hold recordings.
type QueryCalendar struct {
	// Media is 0 for all, 1 audio, 2 video — CardAudioAndVideo does not apply here.
	Media uint8
	Year  uint8 // years since 2000
	Month uint8
}

func (p QueryCalendar) AppendBody(dst []byte) []byte {
	return append(dst, p.Media, bcdByte(p.Year), bcdByte(p.Month))
}

func (p *QueryCalendar) Decode(body []byte) error {
	if len(body) < 3 {
		return ErrBodyLength
	}
	year, ok1 := decodeBCDByte(body[1])
	month, ok2 := decodeBCDByte(body[2])
	if !ok1 || !ok2 {
		return ErrBodyLength
	}
	p.Media, p.Year, p.Month = body[0], year, month
	return nil
}

// Calendar is 0x120F, the answer to a 0x920F. Unlike every other answer it carries the
// serial it answers last, after the days.
type Calendar struct {
	Days   uint32 // bit 0 is the 1st of the month
	Serial uint16
}

// Has reports whether the card holds recordings on day (1 to 31) of the month asked.
func (p Calendar) Has(day int) bool {
	return day >= 1 && day <= 32 && p.Days&(1<<(day-1)) != 0
}

func (p Calendar) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, p.Days)
	return binary.BigEndian.AppendUint16(dst, p.Serial)
}

func (p *Calendar) Decode(body []byte) error {
	if len(body) < 6 {
		return ErrBodyLength
	}
	p.Days = binary.BigEndian.Uint32(body)
	p.Serial = binary.BigEndian.Uint16(body[4:])
	return nil
}

// The 0x9215 query for an AOV (always-on video) camera has the body of 0x9205: build it
// with QueryResources and send it as MsgQueryAOV.

// AlarmAOV is the bit of a resource's 64-bit alarm flag that marks an AOV recording.
const AlarmAOV uint64 = 1 << 62

// EventAOVPriority is the bit of AOVEvent.Type the camera sets on a moment it thinks
// deserves attention.
const EventAOVPriority uint64 = 1

// AOVEvent is one marked moment of the 0x1215 answer: the console draws Duration
// seconds from At on the channel's timeline.
type AOVEvent struct {
	Channel  uint8
	Type     uint64
	At       Time
	Duration uint16 // seconds; the standard's default is 60
}

// AOVList is 0x1215, the answer to a 0x9215: the recordings, as in 0x1205 but four
// bytes longer each, followed by the marked events.
type AOVList struct {
	Serial uint16
	Items  []Resource
	Events []AOVEvent
}

const (
	aovResourceSize = resourceSize + 4
	aovEventSize    = 21
)

func (p *AOVList) Decode(body []byte) error {
	if len(body) < 6 {
		return ErrBodyLength
	}
	p.Serial = binary.BigEndian.Uint16(body)
	n := binary.BigEndian.Uint32(body[2:])
	if uint64(n)*aovResourceSize > uint64(len(body)-6) || uint64(len(body)-6)-uint64(n)*aovResourceSize < 4 {
		return ErrBodyLength
	}
	count := int(n)
	at := 6 + count*aovResourceSize
	p.Items = p.Items[:0]
	for i := range count {
		p.Items = append(p.Items, decodeResource(body[6+i*aovResourceSize:]))
	}
	ne := binary.BigEndian.Uint32(body[at:])
	at += 4
	if uint64(ne)*aovEventSize > uint64(len(body)-at) {
		return ErrBodyLength
	}
	events := int(ne)
	p.Events = p.Events[:0]
	for i := range events {
		e := body[at+i*aovEventSize:]
		var ev AOVEvent
		ev.Channel = e[0]
		ev.Type = binary.BigEndian.Uint64(e[1:])
		ev.At, _ = DecodeTime(e[9:])
		ev.Duration = binary.BigEndian.Uint16(e[15:])
		p.Events = append(p.Events, ev)
	}
	return nil
}

func (p AOVList) AppendBody(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, p.Serial)
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(p.Items)))
	for _, r := range p.Items {
		dst = appendResource(dst, r)
		dst = append(dst, 0, 0, 0, 0)
	}
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(p.Events)))
	for _, e := range p.Events {
		dst = append(dst, e.Channel)
		dst = binary.BigEndian.AppendUint64(dst, e.Type)
		dst = e.At.AppendBCD(dst)
		dst = binary.BigEndian.AppendUint16(dst, e.Duration)
		dst = append(dst, 0, 0, 0, 0)
	}
	return dst
}

func decodeResource(r []byte) Resource {
	var item Resource
	item.Channel = r[0]
	item.From, _ = DecodeTime(r[1:])
	item.To, _ = DecodeTime(r[7:])
	item.Alarm = binary.BigEndian.Uint64(r[13:])
	item.Media, item.Stream, item.Storage = r[21], r[22], r[23]
	item.Size = binary.BigEndian.Uint32(r[24:])
	return item
}

func appendResource(dst []byte, r Resource) []byte {
	dst = append(dst, r.Channel)
	dst = r.From.AppendBCD(dst)
	dst = r.To.AppendBCD(dst)
	dst = binary.BigEndian.AppendUint64(dst, r.Alarm)
	dst = append(dst, r.Media, r.Stream, r.Storage)
	return binary.BigEndian.AppendUint32(dst, r.Size)
}

func decodeBCDByte(b byte) (uint8, bool) {
	hi, lo := b>>4, b&0x0f
	if hi > 9 || lo > 9 {
		return 0, false
	}
	return hi*10 + lo, true
}
