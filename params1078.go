// ABOUTME: The JT/T 1078 terminal settings, ids 0x0075 to 0x007C: stream encoding, channels, alarms, sleep.
// ABOUTME: Each is a structure carried as one Param, so each type builds its Param and reads one back.
package jt808

import "encoding/binary"

const (
	ParamAVSettings       uint32 = 0x0075 // AVSettings
	ParamChannels         uint32 = 0x0076 // ChannelList
	ParamChannelVideo     uint32 = 0x0077 // ChannelVideoList
	ParamSpecialRecording uint32 = 0x0079 // SpecialRecording
	// ParamVideoAlarmMask is a DWORD of the AddVideoFaults bits; a set bit silences
	// that alarm.
	ParamVideoAlarmMask uint32 = 0x007A
	ParamImageAnalysis  uint32 = 0x007B // ImageAnalysis
	ParamSleepWake      uint32 = 0x007C // SleepWake
)

// Values of StreamSettings.Mode; 100 to 127 are the vendor's own.
const (
	EncodeCBR uint8 = 0
	EncodeVBR uint8 = 1
	EncodeABR uint8 = 2
)

// Values of StreamSettings.Resolution; 100 to 127 are the vendor's own.
const (
	ResolutionQCIF  uint8 = 0
	ResolutionCIF   uint8 = 1
	ResolutionWCIF  uint8 = 2
	ResolutionD1    uint8 = 3
	ResolutionWD1   uint8 = 4
	Resolution720P  uint8 = 5
	Resolution1080P uint8 = 6
)

// Bits of the OSD word: what the camera draws over its picture. Bits 11 to 15 are
// the vendor's own.
const (
	OSDDateTime  uint16 = 1 << 0
	OSDPlate     uint16 = 1 << 1
	OSDChannel   uint16 = 1 << 2
	OSDPosition  uint16 = 1 << 3
	OSDRecorder  uint16 = 1 << 4 // speed from the driving recorder
	OSDGNSSSpeed uint16 = 1 << 5
	OSDDriveTime uint16 = 1 << 6 // continuous driving time
)

const streamSetSize = 9

// StreamSettings is one stream's encoding, the half of tables 2 and 6 that repeats
// for the live and the stored stream.
type StreamSettings struct {
	Mode       uint8
	Resolution uint8
	KeyFrame   uint16 // frames between key frames, 1 to 1000
	FPS        uint8  // 1 to 120
	Kbps       uint32
}

func (s StreamSettings) append(dst []byte) []byte {
	dst = append(dst, s.Mode, s.Resolution)
	dst = binary.BigEndian.AppendUint16(dst, s.KeyFrame)
	dst = append(dst, s.FPS)
	return binary.BigEndian.AppendUint32(dst, s.Kbps)
}

func decodeStreamSettings(b []byte) StreamSettings {
	return StreamSettings{
		Mode: b[0], Resolution: b[1],
		KeyFrame: binary.BigEndian.Uint16(b[2:]),
		FPS:      b[4],
		Kbps:     binary.BigEndian.Uint32(b[5:]),
	}
}

// AVSettings is 0x0075, table 2: the encoding every channel uses unless 0x0077 gives
// it its own.
type AVSettings struct {
	Live, Store StreamSettings
	OSD         uint16
	AudioOut    bool
}

func (s AVSettings) Param() Param {
	v := make([]byte, 0, 21)
	v = s.Live.append(v)
	v = s.Store.append(v)
	v = binary.BigEndian.AppendUint16(v, s.OSD)
	return Param{ID: ParamAVSettings, Value: append(v, boolByte(s.AudioOut))}
}

func (s *AVSettings) Decode(v []byte) error {
	if len(v) < 21 {
		return ErrBodyLength
	}
	s.Live = decodeStreamSettings(v)
	s.Store = decodeStreamSettings(v[streamSetSize:])
	s.OSD = binary.BigEndian.Uint16(v[18:])
	s.AudioOut = v[20] != 0
	return nil
}

// Values of Channel.Kind.
const (
	ChannelKindAV    uint8 = 0
	ChannelKindAudio uint8 = 1
	ChannelKindVideo uint8 = 2
)

// Channel is one row of table 4: which logical channel a physical input is.
type Channel struct {
	Physical uint8 // from 1
	Logical  uint8
	Kind     uint8
	// PTZ says a pan-tilt-zoom head is attached. Table 4 of this document lists three
	// fields yet sizes the row at four bytes; the fourth is this one, from JT/T 1076.
	PTZ bool
}

// ChannelList is 0x0076, table 3. The standard counts audio-video, audio-only and
// video-only channels separately ahead of the rows; Param counts them from Kind.
type ChannelList struct {
	Items []Channel
}

func (l ChannelList) Param() Param {
	var counts [3]uint8
	for _, c := range l.Items {
		if c.Kind < 3 {
			counts[c.Kind]++
		}
	}
	v := make([]byte, 0, 3+4*len(l.Items))
	v = append(v, counts[ChannelKindAV], counts[ChannelKindAudio], counts[ChannelKindVideo])
	for _, c := range l.Items {
		v = append(v, c.Physical, c.Logical, c.Kind, boolByte(c.PTZ))
	}
	return Param{ID: ParamChannels, Value: v}
}

func (l *ChannelList) Decode(v []byte) error {
	if len(v) < 3 {
		return ErrBodyLength
	}
	n := int(v[0]) + int(v[1]) + int(v[2])
	if len(v) < 3+4*n {
		return ErrBodyLength
	}
	l.Items = l.Items[:0]
	for i := range n {
		r := v[3+4*i:]
		l.Items = append(l.Items, Channel{Physical: r[0], Logical: r[1], Kind: r[2], PTZ: r[3] != 0})
	}
	return nil
}

// ChannelVideo is one row of table 6: a channel that does not follow 0x0075.
type ChannelVideo struct {
	Channel     uint8
	Live, Store StreamSettings
	OSD         uint16
}

// ChannelVideoList is 0x0077, table 5.
type ChannelVideoList struct {
	Items []ChannelVideo
}

func (l ChannelVideoList) Param() Param {
	v := make([]byte, 0, 1+21*len(l.Items))
	v = append(v, uint8(len(l.Items)))
	for _, c := range l.Items {
		v = append(v, c.Channel)
		v = c.Live.append(v)
		v = c.Store.append(v)
		v = binary.BigEndian.AppendUint16(v, c.OSD)
	}
	return Param{ID: ParamChannelVideo, Value: v}
}

func (l *ChannelVideoList) Decode(v []byte) error {
	if len(v) < 1 || len(v) < 1+21*int(v[0]) {
		return ErrBodyLength
	}
	l.Items = l.Items[:0]
	for i := range int(v[0]) {
		r := v[1+21*i:]
		l.Items = append(l.Items, ChannelVideo{
			Channel: r[0],
			Live:    decodeStreamSettings(r[1:]),
			Store:   decodeStreamSettings(r[1+streamSetSize:]),
			OSD:     binary.BigEndian.Uint16(r[19:]),
		})
	}
	return nil
}

// SpecialRecording is 0x0079, table 7: how much of the card alarm recordings may
// take, and how long each runs. The standard's defaults are 20, 5 and 1.
type SpecialRecording struct {
	Percent     uint8 // of the main storage, 1 to 99
	Minutes     uint8 // longest recording
	LeadMinutes uint8 // kept from before the alarm
}

func (s SpecialRecording) Param() Param {
	return Param{ID: ParamSpecialRecording, Value: []byte{s.Percent, s.Minutes, s.LeadMinutes}}
}

func (s *SpecialRecording) Decode(v []byte) error {
	if len(v) < 3 {
		return ErrBodyLength
	}
	s.Percent, s.Minutes, s.LeadMinutes = v[0], v[1], v[2]
	return nil
}

// ImageAnalysis is 0x007B, table 8: the thresholds the camera's own video analysis
// raises VideoOvercrowded and the fatigue alarm at.
type ImageAnalysis struct {
	Passengers uint8 // rated capacity
	Fatigue    uint8 // fatigue level that counts
}

func (s ImageAnalysis) Param() Param {
	return Param{ID: ParamImageAnalysis, Value: []byte{s.Passengers, s.Fatigue}}
}

func (s *ImageAnalysis) Decode(v []byte) error {
	if len(v) < 2 {
		return ErrBodyLength
	}
	s.Passengers, s.Fatigue = v[0], v[1]
	return nil
}

// Bits of SleepWake.Mode and SleepWake.Wake, table 9. Days is bit 0 Monday to bit 6
// Sunday.
const (
	WakeOnCondition uint8 = 1 << 0
	WakeOnTimer     uint8 = 1 << 1
	WakeByHand      uint8 = 1 << 2

	WakeOnEmergency uint8 = 1 << 0
	WakeOnCollision uint8 = 1 << 1
	WakeOnDoor      uint8 = 1 << 2
)

// WakePeriod is one of table 10's four daily periods, in the camera's local time.
type WakePeriod struct {
	FromHour, FromMinute uint8
	ToHour, ToMinute     uint8
}

// SleepWake is 0x007C, tables 9 and 10. Bit i of Enabled turns Periods[i] on.
type SleepWake struct {
	Mode    uint8
	Wake    uint8 // read only when Mode has WakeOnCondition
	Days    uint8
	Enabled uint8
	Periods [4]WakePeriod
}

func (s SleepWake) Param() Param {
	v := make([]byte, 0, 20)
	v = append(v, s.Mode, s.Wake, s.Days, s.Enabled)
	for _, p := range s.Periods {
		v = append(v, bcdByte(p.FromHour), bcdByte(p.FromMinute), bcdByte(p.ToHour), bcdByte(p.ToMinute))
	}
	return Param{ID: ParamSleepWake, Value: v}
}

func (s *SleepWake) Decode(v []byte) error {
	if len(v) < 20 {
		return ErrBodyLength
	}
	s.Mode, s.Wake, s.Days, s.Enabled = v[0], v[1], v[2], v[3]
	for i := range s.Periods {
		var b [4]uint8
		for j := range b {
			d, ok := decodeBCDByte(v[4+4*i+j])
			if !ok {
				return ErrBodyLength
			}
			b[j] = d
		}
		s.Periods[i] = WakePeriod{FromHour: b[0], FromMinute: b[1], ToHour: b[2], ToMinute: b[3]}
	}
	return nil
}

func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}
