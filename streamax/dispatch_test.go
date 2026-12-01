// ABOUTME: The platform-side messages, read from the frames the vendor's own library ships
// ABOUTME: and written back out again byte for byte.

package streamax

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/assettrackhq/jt808"
)

func TestADepartureNoticeCarriesOneTripAndTheDispatchersNote(t *testing.T) {
	body := unhex(t, "0000000000003131350002010000000021042907000000000000000000000000000000000000C7EBD3DA37B5E330B7D6B7A2B3B53B7B54533A332C4F54533A312C4F543A36307D00210429070009")
	var got Departure
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	want := Departure{
		Trip: Trip{
			VehicleNo: "115",
			Traffic:   TrafficInbound,
			Dispatch:  DispatchFull,
			Start:     jt808.Time{Year: 21, Month: 4, Day: 29, Hour: 7},
		},
		// GBK: 请于7点0分发车, then the dispatcher's own key-value tail.
		Additional: string([]byte{0xc7, 0xeb, 0xd3, 0xda, '7', 0xb5, 0xe3, '0', 0xb7, 0xd6, 0xb7, 0xa2, 0xb3, 0xb5}) +
			";{TS:3,OTS:1,OT:60}",
		Time: jt808.Time{Year: 21, Month: 4, Day: 29, Hour: 7, Second: 9},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

// A clock of twelve zero digits is no date, and the trip in this notice has one where its
// end time should be. It decodes to the zero time rather than failing the body.
func TestAnUnreadableClockDecodesToTheZeroTime(t *testing.T) {
	body := unhex(t, "0000000000003131350002010000000021042907000000000000000000000000000000000000C7EBD3DA37B5E330B7D6B7A2B3B53B7B54533A332C4F54533A312C4F543A36307D00210429070009")
	var got Departure
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	if got.Trip.End != (jt808.Time{}) {
		t.Errorf("twelve zero digits are no date, we read %v", got.Trip.End)
	}
}

func TestAServiceChangeIsThreeFieldsAndOneOfThemIsOptional(t *testing.T) {
	body := unhex(t, "000000000200")
	var got ServiceChange
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	want := ServiceChange{Route: 0, Traffic: TrafficInbound, Additional: ""}
	if got != want {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

func TestAnAttendanceReplyAnswersWithACodeAndAClock(t *testing.T) {
	body := unhex(t, "01210429070150343641303039344500")
	var got AttendanceReply
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	want := AttendanceReply{
		Response:   1,
		Time:       jt808.Time{Year: 21, Month: 4, Day: 29, Hour: 7, Minute: 1, Second: 50},
		Additional: "46A0094E",
	}
	if got != want {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

func TestAServiceReplyNamesTheRequestItAnswers(t *testing.T) {
	body := unhex(t, "006601210429071030000001680000000101000000002104290710302104290710300000000000000000000000")
	var got ServiceReply
	if err := got.Decode(body); err != nil {
		t.Fatalf("a captured frame should decode: %v", err)
	}
	clock := jt808.Time{Year: 21, Month: 4, Day: 29, Hour: 7, Minute: 10, Second: 30}
	want := ServiceReply{
		Serial:   102,
		Response: 1,
		Time:     clock,
		Trip: Trip{
			Route:    360,
			Traffic:  TrafficOutbound,
			Dispatch: DispatchFull,
			Start:    clock,
			End:      clock,
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the frame says %+v, we read %+v", want, got)
	}
	wroteBack(t, got.AppendBody(nil), body)
}

// The commands with no trustworthy capture are held to the only thing that can be checked
// without one: what we write, we can read back.
func TestTheCommandsWithoutACaptureRoundTrip(t *testing.T) {
	clock := jt808.Time{Year: 26, Month: 12, Day: 1, Hour: 9, Minute: 15, Second: 30}
	trip := Trip{
		Route: 220, Board: "7", Run: "12", VehicleNo: "115",
		Traffic: TrafficInbound, Dispatch: DispatchPartial,
		DriverID: "ee0476d5", DriverName: "driver", Attendant1: "a1", Attendant2: "",
		Start: clock, End: jt808.Time{Year: 26, Month: 12, Day: 1, Hour: 10},
		FromID: 28, From: "depot", ToID: 37, To: "terminus",
	}
	for _, c := range []struct {
		name  string
		value interface{ AppendBody([]byte) []byte }
		into  interface{ Decode([]byte) error }
	}{
		{"plan change", PlanChange{Kind: PlanAdjust, Trips: []Trip{trip, {}}}, &PlanChange{}},
		{"time reply", TimeReply{Time: clock}, &TimeReply{}},
		{"plan", Plan{Day: Date{Year: 26, Month: 12, Day: 1}, Start: clock, End: clock, Trips: []Trip{trip}}, &Plan{}},
		{"plan with a note", Plan{Day: Date{Year: 26, Month: 12, Day: 1}, Start: clock, End: clock,
			Trips: []Trip{trip}, Additional: "{TS:3}"}, &Plan{}},
		{"update notice", UpdateNotice{Host: "ota.example.com", Port: 8080, User: "bus", Password: "secret"}, &UpdateNotice{}},
		{"passenger info", InfoPost{Kind: InfoInstant, Items: []Info{
			{No: 1, Content: "next stop", Expires: clock, Priority: InfoUrgent, Show: ShowScrollLeft, Position: 2},
		}}, &InfoPost{}},
		{"passenger info query", InfoQuery{Kind: InfoPreset}, &InfoQuery{}},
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

// A trip is sixteen fields of which six have no width, so a list of them is only readable
// front to back. Two trips in and two trips out is the whole of that claim.
func TestATripListSurvivesMoreThanOneTrip(t *testing.T) {
	in := []Trip{
		{Route: 1, Board: "a", VehicleNo: "115", Traffic: TrafficInbound, From: "depot"},
		{Route: 2, Run: "7", DriverName: "driver", To: "terminus", ToID: 9},
	}
	var got PlanChange
	body := PlanChange{Kind: PlanAdd, Trips: in}.AppendBody(nil)
	if err := got.Decode(body); err != nil {
		t.Fatalf("what we wrote, we cannot read: %v", err)
	}
	if !reflect.DeepEqual(got.Trips, in) {
		t.Errorf("we sent %+v and read back %+v", in, got.Trips)
	}
}

// A command cut short of its named fields is a length error, not a struct full of zeros.
func TestACommandCutShortOfItsNamedFieldsIsALengthError(t *testing.T) {
	for _, c := range []struct {
		name  string
		named int
		body  string
		into  func() interface{ Decode([]byte) error }
	}{
		{"departure notice", 41, "0000000000003131350002010000000021042907000000000000000000000000000000000000C7EBD3DA37B5E330B7D6B7A2B3B53B7B54533A332C4F54533A312C4F543A36307D00210429070009",
			func() interface{ Decode([]byte) error } { return &Departure{} }},
		{"service change", 5, "000000000200",
			func() interface{ Decode([]byte) error } { return &ServiceChange{} }},
		{"attendance reply", 7, "01210429070150343641303039344500",
			func() interface{ Decode([]byte) error } { return &AttendanceReply{} }},
		{"service reply", 44, "006601210429071030000001680000000101000000002104290710302104290710300000000000000000000000",
			func() interface{ Decode([]byte) error } { return &ServiceReply{} }},
	} {
		body := unhex(t, c.body)
		for n := 0; n < c.named; n++ {
			if err := c.into().Decode(body[:n]); err != jt808.ErrBodyLength {
				t.Errorf("%s in %d bytes should be ErrBodyLength, we got %v", c.name, n, err)
			}
		}
	}
}
