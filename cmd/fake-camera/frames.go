// ABOUTME: The bytes a camera puts on the wire: a position report, a T/JSATL12 alarm, a card listing.
// ABOUTME: Built with the same library the gateway reads them with, which is the point of shipping both halves of the protocol.
package main

import (
	"math/rand/v2"
	"time"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/jsatl"
)

// deviceClock is the zone the standard puts terminal clocks in, and the one the gateway
// reads by default.
var deviceClock = time.FixedZone("GMT+8", 8*3600)

func now() jt808.Time {
	t := time.Now().In(deviceClock)
	return jt808.Time{
		Year: uint8(t.Year() % 100), Month: uint8(t.Month()), Day: uint8(t.Day()),
		Hour: uint8(t.Hour()), Minute: uint8(t.Minute()), Second: uint8(t.Second()),
	}
}

// odometer is what this camera has driven, in tenths of a kilometre — the unit the standard
// puts on the wire. A real one only ever counts up, and the platform reads a fleet's distance
// from the first and last value in a window: an odometer that jumps around does not report a
// slightly wrong distance, it reports a different one every time it is asked.
var odometer = 1_000_000.0

func report(lat, lon float64, alarm *jt808.Addition, every time.Duration) []byte {
	speed := uint16(400 + rand.IntN(400)) // 40–80 km/h
	l := jt808.Location{
		Status:   0b11, // positioned, ACC on
		Lat:      uint32(lat * 1e6),
		Lon:      uint32(lon * 1e6),
		Altitude: 120,
		Speed:    speed,
		Heading:  uint16(rand.IntN(360)),
		Time:     now(),
	}
	// One interval of driving at the speed just reported. Both are in tenths, so the hours
	// are the whole conversion.
	odometer += float64(speed) * every.Hours()
	// Odometer, signal strength, satellites: what a real report carries alongside.
	mileage := uint32(odometer)
	l.Additions = []jt808.Addition{
		{ID: jt808.AddMileage, Data: []byte{
			byte(mileage >> 24), byte(mileage >> 16), byte(mileage >> 8), byte(mileage)}},
		{ID: jt808.AddRSSI, Data: []byte{byte(20 + rand.IntN(11))}},
		{ID: jt808.AddSatellites, Data: []byte{byte(8 + rand.IntN(5))}},
	}
	if alarm != nil {
		l.Additions = append(l.Additions, *alarm)
	}
	return l.AppendBody(nil)
}

// jsatlAlarm builds a T/JSATL12 alarm with two attachments waiting, so the gateway
// answers with a 0x9208 and the whole conversation can be watched end to end.
func jsatlAlarm(serial uint8) *jt808.Addition {
	a := jsatl.Alarm{
		ID: uint32(serial), Flag: jsatl.FlagStart, Level: jsatl.LevelSevere,
		Speed: 62, Altitude: 120, Lat: 59329300, Lon: 18068600, Time: now(), Status: 0b11,
		Sign: jsatl.Sign{
			Terminal: [7]byte{'0', '0', '0', '0', '0', '0', '1'},
			Time:     now(), Serial: serial, Count: 2,
		},
	}
	// Only the fields the standard says are valid for this alarm are filled; the rest
	// stay zero, exactly as a camera leaves them.
	if rand.IntN(2) == 0 {
		a.Ext, a.Type = jsatl.ExtADAS, uint8(1+rand.IntN(4))
		switch a.Type {
		case jsatl.ADASForwardCollision, jsatl.ADASTailgating:
			a.FrontSpeed, a.Headway = 60, 8
		case jsatl.ADASLaneDeparture:
			a.Deviation = jsatl.DeviationLeft
		case jsatl.ADASPedestrian:
			a.Headway = 5
		}
	} else {
		a.Ext, a.Type = jsatl.ExtDMS, uint8(1+rand.IntN(4))
		if a.Type == jsatl.DMSFatigue {
			a.Fatigue = 7
		}
	}
	return &jt808.Addition{ID: a.Ext, Data: a.AppendData(nil)}
}

// resourceList is what the card is pretending to hold: one minute of channel 1.
func resourceList(serial uint16) []byte {
	from := time.Now().In(deviceClock).Add(-time.Hour)
	to := from.Add(time.Minute)
	stamp := func(t time.Time) jt808.Time {
		return jt808.Time{
			Year: uint8(t.Year() % 100), Month: uint8(t.Month()), Day: uint8(t.Day()),
			Hour: uint8(t.Hour()), Minute: uint8(t.Minute()), Second: uint8(t.Second()),
		}
	}
	return jt808.ResourceList{
		Serial: serial,
		Items: []jt808.Resource{{
			Channel: 1, From: stamp(from), To: stamp(to),
			Stream: jt808.SubStream, Storage: 1, Size: 7_340_032,
		}},
	}.AppendBody(nil)
}
