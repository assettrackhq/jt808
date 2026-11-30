// ABOUTME: The five T/JSATL12 extensions, each checked at the length the standard fixes it at.
// ABOUTME: A field read one byte off still decodes, which is why the values are asserted and not just the lengths.
package jsatl

import (
	"testing"

	"github.com/assettrackhq/jt808"
)

var clock = jt808.Time{Year: 26, Month: 9, Day: 19, Hour: 20}

func sample(ext, kind uint8) Alarm {
	return Alarm{
		Ext: ext, ID: 42, Flag: FlagStart, Type: kind, Level: LevelSevere,
		Speed: 62, Altitude: 120, Lat: 59329300, Lon: 18068600, Time: clock, Status: 0b11,
		Sign: Sign{Terminal: [7]byte{'0', '0', '0', '0', '0', '0', '1'}, Time: clock, Serial: 7, Count: 2},
	}
}

func TestEveryExtensionRoundTripsAtTheStandardsLength(t *testing.T) {
	cases := []struct {
		ext    uint8
		length int
		fill   func(*Alarm)
		check  func(*testing.T, *Alarm)
	}{
		{ExtADAS, 47, func(a *Alarm) {
			a.Type, a.FrontSpeed, a.Headway, a.Deviation = ADASForwardCollision, 40, 8, DeviationLeft
		}, func(t *testing.T, a *Alarm) {
			if a.FrontSpeed != 40 || a.Headway != 8 || a.Deviation != DeviationLeft {
				t.Fatalf("adas fields: %+v", a)
			}
		}},
		{ExtDMS, 47, func(a *Alarm) { a.Type, a.Fatigue = DMSFatigue, 7 },
			func(t *testing.T, a *Alarm) {
				if a.Fatigue != 7 {
					t.Fatalf("fatigue level: %d", a.Fatigue)
				}
			}},
		{ExtBSD, 41, func(a *Alarm) { a.Type, a.Level = BSDRearLeft, 0 },
			func(t *testing.T, a *Alarm) {
				if a.Type != BSDRearLeft {
					t.Fatalf("approach: %d", a.Type)
				}
			}},
		{ExtHarsh, 47, func(a *Alarm) {
			a.Type, a.Level, a.Seconds, a.Threshold, a.Threshold2 = HarshBrake, 0, 3, 45, 0
		}, func(t *testing.T, a *Alarm) {
			if a.Seconds != 3 || a.Threshold != 45 {
				t.Fatalf("harsh thresholds: %+v", a)
			}
		}},
	}

	for _, c := range cases {
		t.Run(jt808.MsgID(c.ext).String(), func(t *testing.T) {
			want := sample(c.ext, 1)
			c.fill(&want)
			data := want.AppendData(nil)
			if len(data) != c.length {
				t.Fatalf("the standard fixes this at %d bytes, we wrote %d", c.length, len(data))
			}

			var got Alarm
			if !got.Decode(c.ext, data) {
				t.Fatal("what we wrote, we cannot read")
			}
			if got != want {
				t.Fatalf("round trip\n got %+v\nwant %+v", got, want)
			}
			c.check(t, &got)
			if got.Lat != 59329300 || got.Time != clock || !got.ACC() {
				t.Fatalf("shared tail: %+v", got)
			}
		})
	}
}

func TestAnExtensionOfTheWrongLengthIsNotOurs(t *testing.T) {
	want := sample(ExtDMS, DMSFatigue)
	data := want.AppendData(nil)

	var got Alarm
	if got.Decode(ExtDMS, data[:len(data)-1]) {
		t.Fatal("a truncated extension was accepted")
	}
	// 0x69 is not the standard's; a vendor may use it for anything at all.
	if got.Decode(0x69, data) {
		t.Fatal("an id outside the standard was claimed")
	}
}

func TestTheAlarmNumberIsTheOneTheCameraFilesUnder(t *testing.T) {
	s := Sign{Terminal: [7]byte{'0', '0', '0', '0', '0', '0', '1'}, Time: clock, Serial: 7, Count: 2}
	if got := s.No(); got != "0000001-20260919200000-07" {
		t.Fatalf("alarm number: %q", got)
	}
	s.Serial = 123
	if got := s.No(); got != "0000001-20260919200000-123" {
		t.Fatalf("a serial past ninety-nine: %q", got)
	}
}

func TestSignRoundTripsThroughItsSixteenBytes(t *testing.T) {
	want := Sign{Terminal: [7]byte{'1', '2', '3', '4', 'c', 'd', '.'}, Time: clock, Serial: 1, Count: 1}
	data := want.Append(nil)
	if len(data) != 16 {
		t.Fatalf("an alarm number is sixteen bytes, we wrote %d", len(data))
	}
	var got Sign
	if !got.Decode(data) || got != want {
		t.Fatalf("round trip: %+v", got)
	}
}
