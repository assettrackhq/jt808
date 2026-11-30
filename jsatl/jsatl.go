// ABOUTME: T/JSATL12 — the active-safety standard every Chinese AI dashcam speaks over JT/T 808.
// ABOUTME: Its five location extensions share a tail; this reads them into one struct the caller owns.
//
// The standard is a provincial one (Jiangsu) that the industry adopted nationally. It
// defines what an ADAS or driver-monitoring camera reports when it sees something, and
// how the platform then asks for the photos and clips behind that alarm.
package jsatl

import (
	"encoding/binary"
	"strconv"

	"github.com/assettrackhq/jt808"
)

// Extension ids of the standard, carried as additions of a 0x0200 location report.
const (
	ExtADAS  = 0x64 // table 17 — what the camera sees on the road
	ExtDMS   = 0x65 // table 20 — what the camera sees in the cab
	ExtTPMS  = 0x66 // table 21 — tyre pressure
	ExtBSD   = 0x67 // table 23 — lane-change assistance
	ExtHarsh = 0x70 // table 24 — harsh driving
)

// Flag values: an alarm that lasts is reported twice, once each way.
const (
	FlagUnavailable uint8 = 0x00
	FlagStart       uint8 = 0x01
	FlagEnd         uint8 = 0x02
)

// Alarm levels. The standard has two and calls the first one severe.
const (
	LevelSevere uint8 = 0x01
	LevelMinor  uint8 = 0x02
)

// ADAS alarm types, table 17.
const (
	ADASForwardCollision uint8 = 0x01
	ADASLaneDeparture    uint8 = 0x02
	ADASTailgating       uint8 = 0x03
	ADASPedestrian       uint8 = 0x04
	ADASFrequentChange   uint8 = 0x05
	ADASRoadSign         uint8 = 0x06
	ADASObstacle         uint8 = 0x07
	ADASModuleFault      uint8 = 0x08
)

// Driver-monitoring alarm types, table 20.
const (
	DMSFatigue     uint8 = 0x01
	DMSPhone       uint8 = 0x02
	DMSSmoking     uint8 = 0x03
	DMSDistraction uint8 = 0x04
	DMSNoDriver    uint8 = 0x05
	DMSHandsOff    uint8 = 0x06
	DMSModuleFault uint8 = 0x07
)

// Blind-spot alarm types, table 23.
const (
	BSDRear      uint8 = 0x01
	BSDRearLeft  uint8 = 0x02
	BSDRearRight uint8 = 0x03
)

// Harsh-driving alarm types, table 24.
const (
	HarshAccel    uint8 = 0x01
	HarshBrake    uint8 = 0x02
	HarshCorner   uint8 = 0x03
	HarshIdle     uint8 = 0x04
	HarshStall    uint8 = 0x05
	HarshCoasting uint8 = 0x06
	HarshOverRev  uint8 = 0x07
)

// Deviation values of an ADAS lane-departure alarm.
const (
	DeviationLeft  uint8 = 0x01
	DeviationRight uint8 = 0x02
)

// signLen is the sixteen-byte alarm number of T/JSATL12. Other provinces made it longer,
// which is why the standard is named on the type rather than assumed.
const signLen = 16

// terminalIDLen is the width of the terminal id inside a T/JSATL12 alarm number.
const terminalIDLen = 7

// baseLen is the tail every extension shares: speed, altitude, position, clock,
// vehicle status and the alarm number.
const baseLen = 1 + 2 + 4 + 4 + 6 + 2 + signLen

// Alarm is any of the five extensions, read into one shape. Which fields mean anything
// depends on Ext and Type; the standard leaves the rest zero and so does this.
type Alarm struct {
	// Ext is the addition id the alarm arrived in, one of the Ext constants.
	Ext  uint8
	ID   uint32
	Flag uint8
	Type uint8
	// Level is set by ADAS and driver-monitoring alarms only.
	Level uint8

	// FrontSpeed and Headway come from an ADAS alarm. The standard calls the second a
	// distance and measures it in 100 ms, so it is a headway.
	FrontSpeed uint8
	Headway    uint8
	Deviation  uint8
	SignType   uint8
	SignData   uint8

	// Fatigue is 1 to 10 on a driver-monitoring fatigue alarm, zero otherwise.
	Fatigue uint8

	// Seconds and Threshold come from a harsh-driving alarm. Threshold is 1/100 g for
	// acceleration, braking and cornering, and km/h for the rest.
	Seconds   uint16
	Threshold uint16
	// Threshold2 is the engine speed for the alarms Threshold measures in km/h.
	Threshold2 uint16

	// The tail every extension carries: where and when, and what the vehicle was doing.
	Speed    uint8 // km/h, not tenths
	Altitude uint16
	Lat, Lon uint32
	Time     jt808.Time
	Status   uint16

	Sign Sign
}

// Vehicle status bits of table 18, which is not the status word of a location report.
const (
	statusACC = 1 << iota
	statusLeftTurn
	statusRightTurn
	statusWipers
	statusBrake
	statusCard
)

func (a *Alarm) ACC() bool   { return a.Status&statusACC != 0 }
func (a *Alarm) Brake() bool { return a.Status&statusBrake != 0 }

// Sign is the alarm number: the identifier the platform quotes back to ask for the
// files behind an alarm, and the one the camera files them under.
type Sign struct {
	Terminal [terminalIDLen]byte
	Time     jt808.Time
	Serial   uint8
	// Count is how many photos and clips the camera is holding for this alarm.
	Count    uint8
	Reserved uint8
}

// headLen is the part before the shared tail, per extension. Zero means the id is not
// one of the standard's.
func headLen(ext uint8) int {
	switch ext {
	case ExtADAS:
		return 4 + 1 + 1 + 1 + 1 + 1 + 1 + 1 + 1
	case ExtDMS:
		return 4 + 1 + 1 + 1 + 1 + 4
	case ExtBSD:
		return 4 + 1 + 1
	case ExtHarsh:
		return 4 + 1 + 1 + 2 + 2 + 2
	case ExtTPMS:
		return 4 + 1
	}
	return 0
}

// Decode reads one extension. False means the id is not the standard's or the length
// disagrees with it — a vendor addition that happens to share an id, most likely, and
// the caller's own dialect gets a turn at it.
func (a *Alarm) Decode(ext uint8, data []byte) bool {
	head := headLen(ext)
	if head == 0 || len(data) < head+baseLen {
		return false
	}
	*a = Alarm{Ext: ext}
	a.ID = binary.BigEndian.Uint32(data)
	a.Flag = data[4]

	switch ext {
	case ExtADAS:
		a.Type, a.Level = data[5], data[6]
		a.FrontSpeed, a.Headway = data[7], data[8]
		a.Deviation, a.SignType, a.SignData = data[9], data[10], data[11]
	case ExtDMS:
		a.Type, a.Level, a.Fatigue = data[5], data[6], data[7]
	case ExtBSD:
		a.Type = data[5]
	case ExtHarsh:
		a.Type = data[5]
		a.Seconds = binary.BigEndian.Uint16(data[6:])
		a.Threshold = binary.BigEndian.Uint16(data[8:])
		a.Threshold2 = binary.BigEndian.Uint16(data[10:])
	case ExtTPMS:
		// The tyre list follows the tail; nothing here needs it, and inventing a
		// reading for a wheel is worse than reporting none.
	}

	tail := data[head : head+baseLen]
	a.Speed = tail[0]
	a.Altitude = binary.BigEndian.Uint16(tail[1:])
	a.Lat = binary.BigEndian.Uint32(tail[3:])
	a.Lon = binary.BigEndian.Uint32(tail[7:])
	a.Time, _ = jt808.DecodeTime(tail[11:17])
	a.Status = binary.BigEndian.Uint16(tail[17:])
	a.Sign.Decode(tail[19:])
	return true
}

// AppendData writes the extension back out, without the addition's id and length.
func (a *Alarm) AppendData(dst []byte) []byte {
	dst = binary.BigEndian.AppendUint32(dst, a.ID)
	dst = append(dst, a.Flag)
	switch a.Ext {
	case ExtADAS:
		dst = append(dst, a.Type, a.Level, a.FrontSpeed, a.Headway, a.Deviation, a.SignType, a.SignData)
	case ExtDMS:
		dst = append(dst, a.Type, a.Level, a.Fatigue, 0, 0, 0, 0)
	case ExtBSD:
		dst = append(dst, a.Type)
	case ExtHarsh:
		dst = append(dst, a.Type)
		dst = binary.BigEndian.AppendUint16(dst, a.Seconds)
		dst = binary.BigEndian.AppendUint16(dst, a.Threshold)
		dst = binary.BigEndian.AppendUint16(dst, a.Threshold2)
	}
	dst = append(dst, a.Speed)
	dst = binary.BigEndian.AppendUint16(dst, a.Altitude)
	dst = binary.BigEndian.AppendUint32(dst, a.Lat)
	dst = binary.BigEndian.AppendUint32(dst, a.Lon)
	dst = a.Time.AppendBCD(dst)
	dst = binary.BigEndian.AppendUint16(dst, a.Status)
	return a.Sign.Append(dst)
}

// Decode reads the sixteen bytes of an alarm number.
func (s *Sign) Decode(data []byte) bool {
	if len(data) < signLen {
		return false
	}
	s.Terminal = [terminalIDLen]byte(data[:terminalIDLen])
	s.Time, _ = jt808.DecodeTime(data[terminalIDLen : terminalIDLen+6])
	s.Serial = data[terminalIDLen+6]
	s.Count = data[terminalIDLen+7]
	s.Reserved = data[terminalIDLen+8]
	return true
}

func (s Sign) Append(dst []byte) []byte {
	dst = append(dst, s.Terminal[:]...)
	dst = s.Time.AppendBCD(dst)
	return append(dst, s.Serial, s.Count, s.Reserved)
}

// AppendNo writes the printed form of the alarm number: terminal, clock and serial,
// which is what the platform files an alarm and its clips under. The shape has to stay
// stable across restarts, so it is spelled out here rather than left to a formatter.
func (s Sign) AppendNo(dst []byte) []byte {
	id := s.Terminal[:]
	for len(id) > 0 && (id[len(id)-1] == 0 || id[len(id)-1] == ' ') {
		id = id[:len(id)-1]
	}
	dst = append(dst, id...)
	dst = append(dst, '-')
	dst = s.Time.AppendString(dst)
	dst = append(dst, '-')
	if s.Serial < 10 {
		dst = append(dst, '0')
	}
	return strconv.AppendUint(dst, uint64(s.Serial), 10)
}

// No is the printed alarm number. It allocates, so it belongs on the alarm path and
// not on the position path.
func (s Sign) No() string {
	// The number is 28 bytes at its longest, so it is built on the stack and copied once.
	var buf [32]byte
	return string(s.AppendNo(buf[:0]))
}
