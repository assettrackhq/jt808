// ABOUTME: The 0xE8 addition: its sub-types, the telemetry they carry, and the alarm
// ABOUTME: codes that stand in a sub-type's place.

package jimi

import (
	"encoding/binary"
	"encoding/hex"

	"github.com/assettrackhq/jt808"
)

// AddExtended is the one addition the dialect defines. Its first two bytes say what the
// rest of it is: one of the Sub values, each followed by a length and a payload, or an
// alarm code standing alone.
const AddExtended uint8 = 0xe8

// The sub-types that carry telemetry.
const (
	SubUpload uint16 = 0x2002 // how the report reached the platform
	SubPower  uint16 = 0x2003 // battery, signal and the supply the vehicle feeds in
	SubStatus uint16 = 0x2005 // a list of device status items
)

// Speaks reports whether a terminal model is one of the JC cameras that send the
// addition. JC400 and JC261 are deliberately absent: they speak GT06, not 808.
func Speaks(model string) bool {
	switch model {
	case "JC181", "JC182", "JC371", "JC450", "JC451":
		return true
	}
	return false
}

// Sub says what a 0xE8 addition carries: one of the Sub values, or an alarm code.
func Sub(l *jt808.Location) (uint16, bool) {
	b, ok := l.Addition(AddExtended)
	if !ok || len(b) < 2 {
		return 0, false
	}
	return binary.BigEndian.Uint16(b), true
}

// payload is one sub-type's bytes, with the declared length believed only as far as the
// addition itself goes.
func payload(l *jt808.Location, sub uint16) ([]byte, bool) {
	b, ok := l.Addition(AddExtended)
	if !ok || len(b) < 3 || binary.BigEndian.Uint16(b) != sub {
		return nil, false
	}
	n := int(b[2])
	if len(b) < 3+n {
		return nil, false
	}
	return b[3 : 3+n], true
}

// Upload is how the report reached the platform, sub-type 0x2002: the mode the terminal is
// in, and whether this report sat on the device before it was sent. A buffered report is
// the reason an event can arrive hours after it happened, which is worth telling apart
// from one that happened now.
func Upload(l *jt808.Location) (mode uint8, buffered, ok bool) {
	b, found := payload(l, SubUpload)
	if !found || len(b) < 2 {
		return 0, false, false
	}
	return b[0], b[1] == 1, true
}

// Supply is the power side of a report, sub-type 0x2003.
type Supply struct {
	Charging bool
	// Bars is the battery as the terminal grades it, 1 to 6, and zero when it graded it
	// outside that. It is not a percentage: nothing says the six steps are evenly
	// spaced, so turning it into one is the caller's decision.
	Bars uint8
	// Battery is the internal cell and External the supply the vehicle feeds in, both
	// in volts, both read in hundredths. Status reports External in tenths instead.
	Battery, External float64
	// RSSI is the signal as the modem grades it, in the modem's own units.
	RSSI uint8
}

// Power reads sub-type 0x2003.
func Power(l *jt808.Location) (Supply, bool) {
	b, ok := payload(l, SubPower)
	if !ok || len(b) < 7 {
		return Supply{}, false
	}
	s := Supply{
		Charging: b[0] == 1,
		Battery:  float64(binary.BigEndian.Uint16(b[2:])) / 100,
		RSSI:     b[4],
		External: float64(binary.BigEndian.Uint16(b[5:])) / 100,
	}
	if b[1] >= 1 && b[1] <= 6 {
		s.Bars = b[1]
	}
	return s, true
}

// The status items of sub-type 0x2005. Each is a two-byte id, a length, and a value.
const (
	ItemBattery  uint16 = 0x0001 // the cell in hundredths of a volt
	ItemData     uint16 = 0x0002 // bytes sent over the mobile network
	ItemLevel    uint16 = 0x0003 // the cell as a percentage
	ItemCharging uint16 = 0x0004 // zero means charging; see the package comment
	ItemICCID    uint16 = 0x0005 // ten bytes of packed SIM identifier
	ItemHDOP     uint16 = 0x0007 // in tenths
	ItemExternal uint16 = 0x2001 // the vehicle's supply in tenths of a volt
)

// Carried is the set of status items one report held.
type Carried uint8

// The bits of Carried, one per item Device names.
const (
	GotBattery Carried = 1 << iota
	GotData
	GotLevel
	GotCharging
	GotICCID
	GotHDOP
	GotExternal
)

// Device is the status list of sub-type 0x2005. Every item in it is optional, and Got says
// which of them arrived — without it a missing item and a zero reading are the same thing.
type Device struct {
	Got Carried
	// Battery and External are volts. External is read in tenths here against Supply's
	// hundredths, so the two are not interchangeable.
	Battery, External float64
	Level             uint8 // percent
	Charging          bool
	Data              uint32 // bytes over the mobile network
	HDOP              float64
	ICCID             string
}

// Status reads sub-type 0x2005. An item whose length does not fit what the id means is
// skipped rather than failing the list: the items after it are still worth having.
func Status(l *jt808.Location) (Device, bool) {
	b, ok := payload(l, SubStatus)
	if !ok {
		return Device{}, false
	}
	var d Device
	for len(b) >= 3 {
		id, n := binary.BigEndian.Uint16(b), int(b[2])
		if len(b) < 3+n {
			break
		}
		v := b[3 : 3+n]
		switch {
		case id == ItemBattery && n >= 2:
			d.Battery, d.Got = float64(binary.BigEndian.Uint16(v))/100, d.Got|GotBattery
		case id == ItemData && n >= 4:
			d.Data, d.Got = binary.BigEndian.Uint32(v), d.Got|GotData
		case id == ItemLevel && n >= 1:
			d.Level, d.Got = v[0], d.Got|GotLevel
		case id == ItemCharging && n >= 1:
			d.Charging, d.Got = v[0] == 0, d.Got|GotCharging
		case id == ItemICCID && n >= 10:
			// Twenty digits packed into ten bytes, of which the identifier is the
			// first nineteen; the twentieth is padding on most SIMs.
			d.ICCID, d.Got = hex.EncodeToString(v[:10])[:19], d.Got|GotICCID
		case id == ItemHDOP && n >= 2:
			d.HDOP, d.Got = float64(binary.BigEndian.Uint16(v))/10, d.Got|GotHDOP
		case id == ItemExternal && n >= 2:
			d.External, d.Got = float64(binary.BigEndian.Uint16(v))/10, d.Got|GotExternal
		}
		b = b[3+n:]
	}
	return d, true
}

// Alarm is the event a 0xE8 addition carries in place of telemetry: the sub-type is itself
// the code, with nothing behind it. IgnitionOn and IgnitionOff arrive the same way and are
// states rather than alarms, so a caller that forwards everything Alarm returns as an
// event will forward those two as well.
func Alarm(l *jt808.Location) (uint16, bool) {
	sub, ok := Sub(l)
	if !ok {
		return 0, false
	}
	switch sub {
	case SubUpload, SubPower, SubStatus:
		return 0, false
	}
	return sub, true
}

// The alarm codes. Six behaviours carry two codes each; what separates the pair is
// unconfirmed, so both are named and neither is preferred.
const (
	AlarmFault uint16 = 0x0001

	AlarmAcceleration    uint16 = 0x0400
	AlarmAccelerationAlt uint16 = 0x0412
	AlarmBraking         uint16 = 0x0401
	AlarmBrakingAlt      uint16 = 0x0413
	AlarmCornering       uint16 = 0x0402
	AlarmCorneringAlt    uint16 = 0x0414
	AlarmOverspeed       uint16 = 0x0403
	AlarmAccident        uint16 = 0x0405
	AlarmAccidentAlt     uint16 = 0x0416
	AlarmAccidentAlt2    uint16 = 0x0417
	AlarmVibration       uint16 = 0x0406
	AlarmTow             uint16 = 0x0407
	AlarmFenceEnter      uint16 = 0x0408
	AlarmFenceExit       uint16 = 0x0409
	AlarmDoor            uint16 = 0x040c
	AlarmLaneChange      uint16 = 0x0415

	AlarmSOS        uint16 = 0x0c01
	AlarmLowPower   uint16 = 0x0c02
	IgnitionOn      uint16 = 0x0c03
	IgnitionOff     uint16 = 0x0c04
	AlarmGeneral    uint16 = 0x0c05
	AlarmPowerCut   uint16 = 0x0c0e
	AlarmLowBattery uint16 = 0x0c0f
)
