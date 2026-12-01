// ABOUTME: The terminal-side messages, read from the frames the vendor's own library ships
// ABOUTME: and written back out again byte for byte.

package streamax

import (
	"bytes"
	"encoding/hex"
	"reflect"
	"testing"

	"github.com/assettrackhq/jt808"
)

// unhex is a captured body. Only the frames that pass both their XOR checksum and their
// declared body length are fixtures here: the vendor's library ships ten more that are
// hand-written and malformed, and a malformed frame proves nothing about a layout.
func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("the fixture is not hex: %v", err)
	}
	return b
}

// wroteBack insists that what we write is what arrived. Every field of these bodies is
// named, so anything else is a field we are reading at the wrong width.
func wroteBack(t *testing.T, got, body []byte) {
	t.Helper()
	if !bytes.Equal(got, body) {
		t.Errorf("what we wrote is not what arrived:\n got %x\nwant %x", got, body)
	}
}

func TestASignonNamesTheRouteAndTheDriver(t *testing.T) {
	body := unhex(t, "000000DC656530343736643500")
	var got Signon
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	want := Signon{Route: 220, Worker: "ee0476d5"}
	if got != want {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

func TestAStationEventCarriesThePassengerCount(t *testing.T) {
	body := unhex(t, "000001EC03020000002505840166583406A25AB90023000000CC220527110205000D2EC1000101010000")
	var got StationEvent
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	want := StationEvent{
		Route: 492, Kind: StopFlow, Traffic: TrafficInbound,
		StationID: 37, StationNo: 5, Tag: 0x84,
		Latitude: 23484468, Longitude: 111303353, Altitude: 35,
		Speed: 0, Direction: 204,
		Time:    jt808.Time{Year: 22, Month: 5, Day: 27, Hour: 11, Minute: 2, Second: 5},
		Persons: 13, DoorCount: 46,
		Tail: []byte{0xc1, 0x00, 0x01, 0x01, 0x01, 0x00, 0x00},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

// The one published capture of a stop event declares more doors than its own body can
// hold. A count the body cannot satisfy is not a count, so no doors are invented from it
// and the remaining bytes are kept as they arrived.
func TestADoorCountTheBodyCannotHoldInventsNoDoors(t *testing.T) {
	body := unhex(t, "000001EC03020000002505840166583406A25AB90023000000CC220527110205000D2EC1000101010000")
	var got StationEvent
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	if got.DoorCount != 46 {
		t.Errorf("the device said 46 doors, we read %d", got.DoorCount)
	}
	if got.Doors != nil {
		t.Errorf("seven bytes cannot hold 46 doors, yet we read %d of them", len(got.Doors))
	}
	if len(got.Tail) != 7 {
		t.Errorf("the seven unnamed bytes should be kept, we kept %d", len(got.Tail))
	}
}

func TestAFixedPointEventKeepsTheBytesItsLayoutDoesNotName(t *testing.T) {
	body := unhex(t, "000000DC02010000001C04016635C206A28276002700C80111200927060933000000ED9A")
	var got PointEvent
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	want := PointEvent{
		Route: 220, Entering: StopLeave, Traffic: TrafficOutbound,
		StationID: 28, Tag: 4,
		Latitude: 23475650, Longitude: 111313526, Altitude: 39,
		Speed: 200, Direction: 273,
		Time: jt808.Time{Year: 20, Month: 9, Day: 27, Hour: 6, Minute: 9, Second: 33},
		Site: SiteTerminus,
		Tail: []byte{0x00, 0x00, 0xed, 0x9a},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

func TestAViolationCarriesWhatWasMeasuredAndWhatItShouldHaveBeen(t *testing.T) {
	body := unhex(t, "00000BFE0D125C11300165CC3406A14930002301900134200928092712007B2244223A32307D0A00")
	var got Violation
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	want := Violation{
		Route: 3070, Kind: ViolationOverLimit, Value: 4700, Standard: 4400,
		Latitude: 23448628, Longitude: 111233328, Altitude: 35,
		Speed: 400, Direction: 308,
		Time:       jt808.Time{Year: 20, Month: 9, Day: 28, Hour: 9, Minute: 27, Second: 12},
		Reissue:    0,
		Additional: "{\"D\":20}\n",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

// Which value fields a violation carries depends on its kind alone, and nothing in the
// body says so — read the wrong number of them and every field behind slides.
func TestOnlySomeViolationKindsCarryAValue(t *testing.T) {
	for _, c := range []struct {
		kind            uint8
		value, standard bool
	}{
		{ViolationSpeeding, true, true},
		{ViolationOverloaded, true, true},
		{ViolationOverLimit, true, true},
		{ViolationStatus, true, false},
		{ViolationOffRoute, false, false},
		{0x7f, false, false},
	} {
		value, standard := Carries(c.kind)
		if value != c.value || standard != c.standard {
			t.Errorf("kind %#02x carries value=%v standard=%v, we say value=%v standard=%v",
				c.kind, c.value, c.standard, value, standard)
		}
	}
}

// The driver id in an attendance report has no length in front of it, so its width is the
// body minus the eight bytes of clock and codes behind it.
func TestAnAttendanceReportMeasuresTheDriverIdFromTheEnd(t *testing.T) {
	body := unhex(t, "0000000A6636396566613464002009270609340301")
	var got Attendance
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	want := Attendance{
		Route: 10, Worker: "f69efa4d",
		Time: jt808.Time{Year: 20, Month: 9, Day: 27, Hour: 6, Minute: 9, Second: 34},
		Kind: AttendCheckIn, How: AttendByCard,
	}
	if got != want {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

func TestAServiceRequestWithNoDriverIdIsStillAServiceRequest(t *testing.T) {
	body := unhex(t, "0000082A0006200927062036")
	var got ServiceRequest
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	want := ServiceRequest{
		Route: 2090, Worker: "", Code: RequestRepair,
		Time: jt808.Time{Year: 20, Month: 9, Day: 27, Hour: 6, Minute: 20, Second: 36},
	}
	if got != want {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

// The fault capture reports an address and an error code that the vendor's own tables do
// not list, which is why those tables are names for the values you will see and not a
// closed set the decoder enforces.
func TestADeviceFaultIsNotHeldToTheVendorsOwnTables(t *testing.T) {
	body := unhex(t, "01000006200927060557")
	var got DeviceFault
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	want := DeviceFault{
		Device: DeviceTerminal, Address: 0x00, Version: "", Fault: 0x06,
		Time: jt808.Time{Year: 20, Month: 9, Day: 27, Hour: 6, Minute: 5, Second: 57},
	}
	if got != want {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

// The five terminal messages with no trustworthy capture are held to the only thing that
// can be checked without one: what we write, we can read back.
func TestTheReportsWithoutACaptureRoundTrip(t *testing.T) {
	clock := jt808.Time{Year: 26, Month: 12, Day: 1, Hour: 9, Minute: 15, Second: 30}
	for _, c := range []struct {
		name  string
		value interface {
			AppendBody([]byte) []byte
		}
		into interface{ Decode([]byte) error }
	}{
		{"time request", TimeRequest{Time: clock}, &TimeRequest{}},
		{"plan request", PlanRequest{Day: Date{Year: 26, Month: 12, Day: 1}, Worker: "ee0476d5"}, &PlanRequest{}},
		{"registration", Registration{Route: 220, Worker: "ee0476d5", Kind: RegisterDeparture, Time: clock}, &Registration{}},
		{"update result", UpdateResult{Route: 220, Code: UpdateNotNeeded, Time: clock, File: "v1.0.0.bin"}, &UpdateResult{}},
		{"passenger info reply", InfoReply{Kind: InfoPreset, Items: []Info{
			{No: 1, Content: "next stop", Expires: clock, Priority: InfoUrgent, Show: ShowScrollLeft, Position: 2},
			{No: 2, Content: "", Expires: jt808.Time{}, Priority: InfoLow, Show: ShowDefault, Position: 0},
		}}, &InfoReply{}},
	} {
		body := c.value.AppendBody(nil)
		if err := c.into.Decode(body); err != nil {
			t.Errorf("%s: what we wrote, we cannot read: %v", c.name, err)
			continue
		}
		again := reflect.ValueOf(c.into).Elem().Interface().(interface {
			AppendBody([]byte) []byte
		}).AppendBody(nil)
		if !bytes.Equal(again, body) {
			t.Errorf("%s: a round trip changed the bytes:\n got %x\nwant %x", c.name, again, body)
		}
	}
}

// A body that ends before its named fields do is a length error, not a struct full of
// zeros. Past them nothing can be checked: six of these layouts end in text the dialect
// gives no length, so a body cut inside that text is a shorter string and nothing more.
func TestABodyCutShortOfItsNamedFieldsIsALengthError(t *testing.T) {
	for _, c := range []struct {
		name  string
		named int
		body  string
		into  func() interface{ Decode([]byte) error }
	}{
		{"signon", 4, "000000DC656530343736643500",
			func() interface{ Decode([]byte) error } { return &Signon{} }},
		{"station event", 35, "000001EC03020000002505840166583406A25AB90023000000CC220527110205000D2EC1000101010000",
			func() interface{ Decode([]byte) error } { return &StationEvent{} }},
		{"point event", 32, "000000DC02010000001C04016635C206A28276002700C80111200927060933000000ED9A",
			func() interface{ Decode([]byte) error } { return &PointEvent{} }},
		{"violation", 30, "00000BFE0D125C11300165CC3406A14930002301900134200928092712007B2244223A32307D0A00",
			func() interface{ Decode([]byte) error } { return &Violation{} }},
		{"attendance", 12, "0000000A6636396566613464002009270609340301",
			func() interface{ Decode([]byte) error } { return &Attendance{} }},
		{"service request", 11, "0000082A0006200927062036",
			func() interface{ Decode([]byte) error } { return &ServiceRequest{} }},
		{"device fault", 9, "01000006200927060557",
			func() interface{ Decode([]byte) error } { return &DeviceFault{} }},
	} {
		body := unhex(t, c.body)
		for n := 0; n < c.named; n++ {
			if err := c.into().Decode(body[:n]); err != jt808.ErrBodyLength {
				t.Errorf("%s in %d bytes should be ErrBodyLength, we got %v", c.name, n, err)
			}
		}
		if err := c.into().Decode(body[:c.named]); err != nil {
			t.Errorf("%s names %d bytes and should read that many: %v", c.name, c.named, err)
		}
	}
}
