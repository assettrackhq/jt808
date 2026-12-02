// ABOUTME: The 0xE8 addition's four shapes, each against a body built by hand from the
// ABOUTME: reading in the package comment — no JC capture was available.
package jimi

import (
	"encoding/hex"
	"testing"

	"github.com/assettrackhq/jt808"
)

// The 28 bytes every 0x0200 report begins with. Which position it is does not matter to
// the dialect, so one base serves every case below.
const base = "0000000000000002" + "01661F13" + "06A1424E" + "002E" + "01C2" + "008A" + "220526082229"

func location(t *testing.T, additions string) *jt808.Location {
	t.Helper()
	b, err := hex.DecodeString(base + additions)
	if err != nil {
		t.Fatalf("the fixture is not hex: %v", err)
	}
	var l jt808.Location
	if err := l.Decode(b); err != nil {
		t.Fatalf("the fixture should decode as a location report: %v", err)
	}
	return &l
}

func TestHowTheReportReachedThePlatform(t *testing.T) {
	l := location(t, "E805"+"2002"+"02"+"01"+"01")

	if sub, ok := Sub(l); !ok || sub != SubUpload {
		t.Errorf("the addition carries 0x2002, we read %#04x (ok=%v)", sub, ok)
	}
	mode, buffered, ok := Upload(l)
	if !ok {
		t.Fatal("0x2002 is there and we did not read it")
	}
	if mode != 1 || !buffered {
		t.Errorf("mode 1, held on the device; we read mode %d, buffered=%v", mode, buffered)
	}
	if _, ok := Alarm(l); ok {
		t.Error("a telemetry sub-type is not an alarm code, yet Alarm claimed one")
	}
}

func TestTheBatteryAndTheSupply(t *testing.T) {
	l := location(t, "E80A"+"2003"+"07"+"01"+"04"+"0190"+"1A"+"04B0")

	s, ok := Power(l)
	if !ok {
		t.Fatal("0x2003 is there and we did not read it")
	}
	if !s.Charging {
		t.Error("the first byte is 1, which is charging")
	}
	if s.Bars != 4 {
		t.Errorf("the terminal graded the cell 4 of 6, we read %d", s.Bars)
	}
	if s.Battery != 4 {
		t.Errorf("0x0190 hundredths is 4.00 V, we read %v", s.Battery)
	}
	if s.RSSI != 26 {
		t.Errorf("the modem graded the signal 26, we read %d", s.RSSI)
	}
	if s.External != 12 {
		t.Errorf("0x04B0 hundredths is 12.00 V, we read %v", s.External)
	}
}

// A grade outside 1–6 is not a grade, and must not pass through as one.
func TestABatteryGradeOutsideItsScaleIsNoGrade(t *testing.T) {
	l := location(t, "E80A"+"2003"+"07"+"00"+"09"+"0190"+"1A"+"04B0")

	s, ok := Power(l)
	if !ok {
		t.Fatal("0x2003 is there and we did not read it")
	}
	if s.Bars != 0 {
		t.Errorf("a grade of 9 is off the 1–6 scale and should read 0, we read %d", s.Bars)
	}
	if s.Charging {
		t.Error("the first byte is 0, which is not charging")
	}
}

func TestTheDeviceStatusList(t *testing.T) {
	l := location(t, "E823"+"2005"+"20"+
		"000102"+"0190"+
		"000301"+"55"+
		"00050A"+"89014103211118510720"+
		"000702"+"000F"+
		"200102"+"0078")

	d, ok := Status(l)
	if !ok {
		t.Fatal("0x2005 is there and we did not read it")
	}
	if d.Battery != 4 {
		t.Errorf("0x0190 hundredths is 4.00 V, we read %v", d.Battery)
	}
	if d.Level != 85 {
		t.Errorf("0x55 percent is 85, we read %d", d.Level)
	}
	if d.ICCID != "8901410321111851072" {
		t.Errorf("nineteen digits of the packed SIM identifier, we read %q", d.ICCID)
	}
	if d.HDOP != 1.5 {
		t.Errorf("0x000F tenths is 1.5, we read %v", d.HDOP)
	}
	if d.External != 12 {
		t.Errorf("0x0078 tenths is 12.0 V, here, against hundredths in 0x2003; we read %v", d.External)
	}
	want := GotBattery | GotLevel | GotICCID | GotHDOP | GotExternal
	if d.Got != want {
		t.Errorf("five items arrived and no charging item; Got is %08b, want %08b", d.Got, want)
	}
	if d.Got&GotCharging != 0 {
		t.Error("no 0x0004 item arrived, so Charging means nothing and must not be claimed")
	}
}

// Every item is optional, so a list is read as far as it goes and an item nobody here
// names is stepped over by its own length.
func TestAnUnknownStatusItemIsSteppedOver(t *testing.T) {
	l := location(t, "E80D"+"2005"+"0A"+"7FFF03"+"AABBCC"+"000301"+"55")

	d, ok := Status(l)
	if !ok {
		t.Fatal("0x2005 is there and we did not read it")
	}
	if d.Level != 85 || d.Got != GotLevel {
		t.Errorf("the item after the unknown one is 85 percent, we read %d (Got %08b)", d.Level, d.Got)
	}
}

func TestAnAlarmCodeStandsInASubTypesPlace(t *testing.T) {
	l := location(t, "E802"+"0C01")

	code, ok := Alarm(l)
	if !ok {
		t.Fatal("0x0C01 is an alarm code and we did not read it")
	}
	if code != AlarmSOS {
		t.Errorf("0x0C01 is the panic button, we read %#04x", code)
	}
	if _, ok := Power(l); ok {
		t.Error("an alarm code carries no payload, yet Power read one")
	}
	if _, ok := Status(l); ok {
		t.Error("an alarm code carries no payload, yet Status read one")
	}
}

// A length that claims more than the addition holds is a short read, not a panic.
func TestALengthThatOverrunsTheAdditionReadsNothing(t *testing.T) {
	l := location(t, "E804"+"2003"+"20"+"01")

	if _, ok := Power(l); ok {
		t.Error("the payload claims 32 bytes and one arrived, yet Power read it")
	}
	if sub, ok := Sub(l); !ok || sub != SubPower {
		t.Errorf("the sub-type itself is still readable, we read %#04x (ok=%v)", sub, ok)
	}
}

func TestOnlyTheJTModelsSpeakIt(t *testing.T) {
	for _, m := range []string{"JC181", "JC182", "JC371", "JC450", "JC451"} {
		if !Speaks(m) {
			t.Errorf("%s is a JT/T 808 camera and should speak the dialect", m)
		}
	}
	for _, m := range []string{"JC400", "JC261", "", "AD Plus 2.0"} {
		if Speaks(m) {
			t.Errorf("%s is not in the 808 family and must not claim the dialect", m)
		}
	}
}

// Nothing here is wired into the root decoder, so reading the dialect must leave the
// report's own additions alone.
func TestReadingTheDialectLeavesTheReportAlone(t *testing.T) {
	l := location(t, "0104000AB721"+"E805"+"2002"+"02"+"01"+"01")

	if _, _, ok := Upload(l); !ok {
		t.Fatal("0x2002 is there and we did not read it")
	}
	b, ok := l.Addition(0x01)
	if !ok || len(b) != 4 {
		t.Errorf("the standard's own 0x01 mileage item is still a four-byte item, we got %d (ok=%v)", len(b), ok)
	}
}
