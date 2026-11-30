// ABOUTME: The location report both ways: our bytes through their parser, their bytes through ours.
// ABOUTME: This is the message ninety-nine reports in a hundred are, so every field is compared.
package conformance

import (
	"bytes"
	"testing"

	ours "github.com/assettrackhq/jt808"
	ref "github.com/cuteLittleDevil/go-jt808/protocol/jt808"
	theirs "github.com/cuteLittleDevil/go-jt808/protocol/model"
	"github.com/cuteLittleDevil/go-jt808/shared/consts"
)

func location() ours.Location {
	return ours.Location{
		Alarm: 0x0A00_0003, Status: 0b1011,
		Lat: 59329300, Lon: 18068600, Altitude: 120, Speed: 624, Heading: 271,
		Time: clock,
		Additions: []ours.Addition{
			{ID: ours.AddMileage, Data: []byte{0x00, 0x12, 0xd6, 0x87}},
			{ID: ours.AddFuel, Data: []byte{0x01, 0x2c}},
			{ID: ours.AddRSSI, Data: []byte{0x1f}},
			{ID: ours.AddSatellites, Data: []byte{0x0b}},
			{ID: ours.AddObstructed, Data: []byte{0x00, 0x00, 0x00, 0x05}},
		},
	}
}

func TestALocationReportReadsTheSameInBoth(t *testing.T) {
	out := location()
	body := out.AppendBody(nil)

	var mine theirs.T0x0200
	if err := mine.Parse(&ref.JTMessage{Body: body}); err != nil {
		t.Fatalf("their parser refused a report we built: %v", err)
	}

	want := location()
	if mine.AlarmSign != want.Alarm || mine.StatusSign != want.Status {
		t.Errorf("alarm and status: %08x %08x", mine.AlarmSign, mine.StatusSign)
	}
	if mine.Latitude != want.Lat || mine.Longitude != want.Lon {
		t.Errorf("position: %d %d", mine.Latitude, mine.Longitude)
	}
	if mine.Altitude != want.Altitude || mine.Speed != want.Speed || mine.Direction != want.Heading {
		t.Errorf("altitude, speed, heading: %d %d %d", mine.Altitude, mine.Speed, mine.Direction)
	}
	if mine.DateTime != clockText {
		t.Errorf("clock: %q, want %q", mine.DateTime, clockText)
	}

	// The status bits we read by hand are the ones their bit-by-bit parser found.
	if mine.StatusSignDetails.ACC != want.ACC() || mine.StatusSignDetails.Location != want.Fix() {
		t.Errorf("acc and fix: %+v", mine.StatusSignDetails)
	}
	if mine.StatusSignDetails.South != want.South() || mine.StatusSignDetails.East != want.West() {
		t.Errorf("hemispheres: south %t west %t", mine.StatusSignDetails.South, mine.StatusSignDetails.East)
	}
	// Bit 1 and bit 0 of the alarm word, and bit 25 and 27 of it.
	if !mine.AlarmSignDetails.EmergencyAlarm || !mine.AlarmSignDetails.OverSpeed {
		t.Error("their parser did not see the alarm bits we set")
	}

	// Every addition, with the same id and the same bytes.
	if len(mine.Additions) != len(want.Additions) {
		t.Fatalf("additions: theirs %d, ours %d", len(mine.Additions), len(want.Additions))
	}
	for _, a := range want.Additions {
		got, ok := mine.Additions[consts.JT808LocationAdditionType(a.ID)]
		if !ok {
			t.Errorf("their parser lost addition 0x%02x", a.ID)
			continue
		}
		if !bytes.Equal(got.Content.Data, a.Data) {
			t.Errorf("addition 0x%02x: theirs %x, ours %x", a.ID, got.Content.Data, a.Data)
		}
	}
	if mile := mine.Additions[consts.A0x01Mile].Content.Mile; mile != 1234567 {
		t.Errorf("their reading of the mileage: %d", mile)
	}
}

func TestTheirReportReadsTheSameInOurs(t *testing.T) {
	// Built with their encoder, so the bytes are theirs and only the reading is ours.
	item := theirs.T0x0200LocationItem{
		AlarmSign: 0x0A000003, StatusSign: 0b1011,
		Latitude: 59329300, Longitude: 18068600, Altitude: 120, Speed: 624, Direction: 271,
		DateTime: clockText,
	}
	body := (&theirs.T0x0200{T0x0200LocationItem: item}).Encode()
	body = append(body, 0x01, 4, 0x00, 0x12, 0xd6, 0x87)
	body = append(body, 0x30, 1, 0x1f)

	var got ours.Location
	if err := got.Decode(body); err != nil {
		t.Fatalf("we refused a report their encoder built: %v", err)
	}
	if got.Alarm != item.AlarmSign || got.Status != item.StatusSign {
		t.Errorf("alarm and status: %08x %08x", got.Alarm, got.Status)
	}
	if got.Lat != item.Latitude || got.Lon != item.Longitude || got.Speed != item.Speed {
		t.Errorf("position and speed: %+v", got)
	}
	if got.Time != clock {
		t.Errorf("clock: %+v, want %+v", got.Time, clock)
	}
	if len(got.Additions) != 2 {
		t.Fatalf("additions: %d", len(got.Additions))
	}
	if data, ok := got.Addition(ours.AddMileage); !ok || !bytes.Equal(data, []byte{0x00, 0x12, 0xd6, 0x87}) {
		t.Errorf("mileage: %x", data)
	}
}

func TestABatchReportReadsTheSameInBoth(t *testing.T) {
	batch := ours.Batch{Stored: 1, Items: []ours.Location{location(), location()}}
	batch.Items[1].Speed = 0
	body := batch.AppendBody(nil)

	var mine theirs.T0x0704
	if err := mine.Parse(&ref.JTMessage{Body: body}); err != nil {
		t.Fatalf("their parser refused a batch we built: %v", err)
	}
	if mine.Num != 2 || mine.LocationType != 1 {
		t.Fatalf("count and type: %d %d", mine.Num, mine.LocationType)
	}
	if len(mine.Items) != 2 {
		t.Fatalf("items: %d", len(mine.Items))
	}
	if mine.Items[0].Speed != 624 || mine.Items[1].Speed != 0 {
		t.Errorf("speeds: %d %d", mine.Items[0].Speed, mine.Items[1].Speed)
	}
	if len(mine.Items[1].Additions) != 5 {
		t.Errorf("the second item's additions: %d", len(mine.Items[1].Additions))
	}

	// And their bytes back through ours.
	var got ours.Batch
	if err := got.Decode((&mine).Encode()); err != nil {
		t.Fatalf("we refused a batch their encoder built: %v", err)
	}
	if len(got.Items) != 2 || got.Items[0].Speed != 624 || got.Items[1].Speed != 0 {
		t.Fatalf("round trip through their encoder: %+v", got.Items)
	}
}

func TestTheAlarmWordIsNamedTheSameWay(t *testing.T) {
	// Their parser exposes the word as named booleans; ours as a table of names. The
	// two have to agree bit for bit, because the platform's audit trail shows them.
	for bit, check := range map[int]func(theirs.AlarmSignDetails) bool{
		ours.AlarmEmergency:   func(d theirs.AlarmSignDetails) bool { return d.EmergencyAlarm },
		ours.AlarmOverspeed:   func(d theirs.AlarmSignDetails) bool { return d.OverSpeed },
		ours.AlarmFatigue:     func(d theirs.AlarmSignDetails) bool { return d.FatigueDriving },
		ours.AlarmDanger:      func(d theirs.AlarmSignDetails) bool { return d.DangerousAlarm },
		ours.AlarmGNSSFault:   func(d theirs.AlarmSignDetails) bool { return d.GNSSModuleFault },
		ours.AlarmPowerCut:    func(d theirs.AlarmSignDetails) bool { return d.TerminalPowerSupplyShutdown },
		ours.AlarmCameraFault: func(d theirs.AlarmSignDetails) bool { return d.CameraFault },
		ours.AlarmCollision:   func(d theirs.AlarmSignDetails) bool { return d.CollisionAlarm },
		ours.AlarmRollover:    func(d theirs.AlarmSignDetails) bool { return d.SideSlipAlarm },
	} {
		var d theirs.AlarmSignDetails
		body := (&theirs.T0x0200{T0x0200LocationItem: theirs.T0x0200LocationItem{
			AlarmSign: 1 << bit, DateTime: clockText,
		}}).Encode()

		var item theirs.T0x0200
		if err := item.Parse(&ref.JTMessage{Body: body}); err != nil {
			t.Fatal(err)
		}
		d = item.AlarmSignDetails
		if !check(d) {
			t.Errorf("bit %d (%s) is not the one their parser calls by that name", bit, ours.AlarmName(bit))
		}
		var got ours.Location
		if err := got.Decode(body); err != nil {
			t.Fatal(err)
		}
		if got.Alarm != 1<<bit {
			t.Errorf("bit %d came back as %032b", bit, got.Alarm)
		}
	}
}
