// ABOUTME: The 0x0200 additions and the four ids the dialect shares with JT/T 1078,
// ABOUTME: checked against a real location report that carries both dialects at once.
package streamax

import (
	"testing"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/jsatl"
)

// The one captured location report. Its additions are 0x01, 0x03, 0xE4, 0x11, 0x2C, 0x2B,
// 0x30, 0x31, 0x16, 0x17, 0x18, 0x64 and 0x2D: the dialect's route code and service type,
// its speed limit, and a T/JSATL12 alarm block, in one body.
const captured = "000000020004000301661F1306A1424E002E01C2008A2205260822290104000AB72103020000" +
	"E40201B8110600000000002C2504000000002B040000000030010431010D16040000012C1701011804010C" +
	"0000642F0A36C44501020100000000002D002E01661F1306A1424E220526082228000138313500494F4E22" +
	"0526082228000200"

func location(t *testing.T, hex string) *jt808.Location {
	t.Helper()
	var l jt808.Location
	if err := l.Decode(unhex(t, hex)); err != nil {
		t.Fatalf("a captured location report should decode: %v", err)
	}
	return &l
}

func TestTheAdditionsTheDialectAddsToALocationReport(t *testing.T) {
	l := location(t, captured)

	if route, ok := Route(l); !ok || route != 300 {
		t.Errorf("the bus is on route 300, we read %d (ok=%v)", route, ok)
	}
	if service, ok := Service(l); !ok || service != TrafficOutbound {
		t.Errorf("the bus is outbound in service, we read %#02x (ok=%v)", service, ok)
	}
	if limit, ok := SpeedLimit(l); !ok || limit != 440 {
		t.Errorf("the limit in force is 44.0 km/h, we read %d (ok=%v)", limit, ok)
	}
	if _, ok := VideoAlarm(l); ok {
		t.Errorf("this report carries no 0x14, yet we read one")
	}
	if _, _, ok := Exception(l); ok {
		t.Errorf("this report carries no 0x15, yet we read one")
	}
}

// The same body carries a T/JSATL12 block under 0x64. Reading the dialect does not take
// the standard extensions away from the sibling package, because neither owns the report.
func TestOneReportCanCarryBothDialects(t *testing.T) {
	l := location(t, captured)
	b, ok := l.Addition(jsatl.ExtADAS)
	if !ok {
		t.Fatalf("the report carries a 0x64 block and we did not find it")
	}
	if len(b) != 47 {
		t.Errorf("T/JSATL12 fixes the ADAS block at 47 bytes, this one is %d", len(b))
	}
	if route, ok := Route(l); !ok || route != 300 {
		t.Errorf("the route is still 300 alongside it, we read %d (ok=%v)", route, ok)
	}
}

// Four of the five additions sit on ids JT/T 1078 also uses. Two of those collisions can
// be told apart by length, and these are they: a 1078 report must not read as a dialect
// one. The other two cannot, which is why the dialect is chosen per device.
func TestTheTwoCollisionsThatLengthCanSettle(t *testing.T) {
	// A location report in the shape 1078 sends: 0x15 is four bytes of channel mask,
	// 0x17 is two bytes of storage fault.
	l := location(t, "0000000000000000000000000000000000000000000020010100000015040000000717020007")

	if _, _, ok := Exception(l); ok {
		t.Errorf("four bytes under 0x15 are 1078's channel mask, not a driving exception")
	}
	if _, ok := Service(l); ok {
		t.Errorf("two bytes under 0x17 are 1078's storage faults, not a service type")
	}
}

func TestADateIsThreeBytesOfBCD(t *testing.T) {
	for _, d := range []Date{{Year: 26, Month: 12, Day: 1}, {Year: 0, Month: 1, Day: 1}, {Year: 99, Month: 12, Day: 31}} {
		b := d.AppendBCD(nil)
		if len(b) != 3 {
			t.Fatalf("a date is three bytes, %v took %d", d, len(b))
		}
		got, ok := DecodeDate(b)
		if !ok {
			t.Errorf("what we wrote, we cannot read: %x", b)
		}
		if got != d {
			t.Errorf("we wrote %v and read %v", d, got)
		}
	}
	if _, ok := DecodeDate([]byte{0x2a, 0x12, 0x01}); ok {
		t.Errorf("a nibble above nine is not a BCD digit, yet it decoded")
	}
	if _, ok := DecodeDate([]byte{0x26, 0x12}); ok {
		t.Errorf("two bytes are not a date, yet they decoded")
	}
	if !(Date{}).IsZero() {
		t.Errorf("the zero date should say so")
	}
}

func TestEveryMessageTheDialectDefinesHasAName(t *testing.T) {
	for _, id := range []jt808.MsgID{
		MsgSignon, MsgStationEvent, MsgPointEvent, MsgViolation, MsgAttendance,
		MsgTimeRequest, MsgPlanRequest, MsgRegistration, MsgServiceRequest,
		MsgUpdateResult, MsgDeviceFault, MsgInfoReply,
		MsgDeparture, MsgServiceChange, MsgPlanChange, MsgAttendanceReply, MsgTimeReply,
		MsgPlan, MsgServiceReply, MsgUpdateNotice, MsgInfoPost, MsgInfoQuery,
	} {
		if Name(id) == "" {
			t.Errorf("%#04x has no name", uint16(id))
		}
	}
	if Name(0x0200) != "" {
		t.Errorf("a message the dialect does not define should have no name here")
	}
}
