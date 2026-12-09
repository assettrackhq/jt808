// ABOUTME: The 32-bit alarm word of table 24, bit by bit, and the additions every edition defines.
// ABOUTME: Names are the standard's, in English — a platform has to put something in its audit trail.
package jt808

// Additions of table 23 that carry plain telemetry, and the JT/T 1078 video ones.
const (
	AddMileage     = 0x01 // 1/10 km, uint32
	AddFuel        = 0x02 // 1/10 L, uint16
	AddSpeed       = 0x03 // 1/10 km/h from the tachograph, uint16
	AddAlarmEvent  = 0x04 // the alarm's ordinal, uint16
	AddExtStatus   = 0x25 // extended vehicle status, uint32
	AddIOStatus    = 0x2a // input/output status, uint16
	AddAnalog      = 0x2b // two analog inputs, uint32
	AddRSSI        = 0x30 // network signal strength, uint8
	AddSatellites  = 0x31 // satellites in the fix, uint8
	AddVideoFaults = 0x14 // JT/T 1078: video fault word, uint32
	AddSignalLost  = 0x15 // JT/T 1078: channels with no signal, uint32 mask
	AddObstructed  = 0x16 // JT/T 1078: channels whose lens is covered, uint32 mask
	AddStorageBad  = 0x17 // JT/T 1078: storage unit faults, uint16 mask; see StorageMain
	// JT/T 1078: what the driver was doing, uint16; see BehaviorFatigue. Table 15
	// also lists a fatigue level after the word, but the addition is two bytes long, so
	// no camera that follows the length can send it.
	AddDrivingBehavior = 0x18
)

// Bits of the AddVideoFaults word, table 14. The same bits sit at 32 to 38 of the
// 64-bit alarm flag the card messages carry.
const (
	VideoSignalLost      uint32 = 1 << 0
	VideoObstructed      uint32 = 1 << 1
	VideoStorageFault    uint32 = 1 << 2
	VideoOtherFault      uint32 = 1 << 3
	VideoOvercrowded     uint32 = 1 << 4
	VideoDrivingBehavior uint32 = 1 << 5
	VideoRecordingIsFull uint32 = 1 << 6 // special recordings reached their share of the card
)

// StorageMain and StorageBackup split the AddStorageBad mask: bits 0 to 11 are the main
// storage units, 12 to 15 the disaster backup ones. Channels numbers either from one.
const (
	StorageMain   uint16 = 0x0fff
	StorageBackup uint16 = 0xf000
)

// Bits of the AddDrivingBehavior word, table 15. Bits 11 to 15 are the vendor's own.
const (
	BehaviorFatigue uint16 = 1 << 0
	BehaviorPhone   uint16 = 1 << 1
	BehaviorSmoking uint16 = 1 << 2
)

// Alarm bits of table 24, with the 2019 additions.
const (
	AlarmEmergency = iota
	AlarmOverspeed
	AlarmFatigue
	AlarmDanger
	AlarmGNSSFault
	AlarmGNSSAntenna
	AlarmGNSSAntennaShort
	AlarmPowerLow
	AlarmPowerCut
	AlarmLCDFault
	AlarmTTSFault
	AlarmCameraFault
	AlarmICCardFault
	AlarmOverspeedWarning
	AlarmFatigueWarning
	AlarmViolation
	AlarmTyrePressure
	AlarmRightTurnBlindSpot
	AlarmDrivingTimeout
	AlarmParkingTimeout
	AlarmArea
	AlarmRoute
	AlarmSectionTime
	AlarmRouteDeviation
	AlarmVSSFault
	AlarmFuelAbnormal
	AlarmStolen
	AlarmIllegalIgnition
	AlarmIllegalMove
	AlarmCollision
	AlarmRollover
	AlarmIllegalDoor
)

var alarmNames = [32]string{
	AlarmEmergency: "emergency", AlarmOverspeed: "overspeed", AlarmFatigue: "fatigue",
	AlarmDanger: "danger", AlarmGNSSFault: "gnss_fault", AlarmGNSSAntenna: "gnss_antenna",
	AlarmGNSSAntennaShort: "gnss_antenna_short", AlarmPowerLow: "power_low",
	AlarmPowerCut: "power_cut", AlarmLCDFault: "lcd_fault", AlarmTTSFault: "tts_fault",
	AlarmCameraFault: "camera_fault", AlarmICCardFault: "ic_card_fault",
	AlarmOverspeedWarning: "overspeed_warning", AlarmFatigueWarning: "fatigue_warning",
	AlarmViolation: "violation", AlarmTyrePressure: "tyre_pressure",
	AlarmRightTurnBlindSpot: "right_turn_blind_spot", AlarmDrivingTimeout: "driving_timeout",
	AlarmParkingTimeout: "parking_timeout", AlarmArea: "area", AlarmRoute: "route",
	AlarmSectionTime: "section_time", AlarmRouteDeviation: "route_deviation",
	AlarmVSSFault: "vss_fault", AlarmFuelAbnormal: "fuel_abnormal", AlarmStolen: "stolen",
	AlarmIllegalIgnition: "illegal_ignition", AlarmIllegalMove: "illegal_move",
	AlarmCollision: "collision", AlarmRollover: "rollover", AlarmIllegalDoor: "illegal_door",
}

// AlarmName is the standard's name for one bit of the alarm word.
func AlarmName(bit int) string {
	if bit < 0 || bit >= len(alarmNames) {
		return ""
	}
	return alarmNames[bit]
}

// Channels turns one of the JT/T 1078 channel masks into channel numbers, which the
// standard counts from one.
func Channels(mask uint32, dst []int) []int {
	for i := range 32 {
		if mask&(1<<i) != 0 {
			dst = append(dst, i+1)
		}
	}
	return dst
}
