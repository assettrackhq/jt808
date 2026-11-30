// ABOUTME: The location report: hemispheres, additions, and the batch form that reuses its slices.
// ABOUTME: Reuse is the point of the design, so it is asserted rather than assumed.
package jt808

import "testing"

func report(alarm, status uint32, adds ...[]byte) []byte {
	l := Location{
		Alarm: alarm, Status: status,
		Lat: 59329300, Lon: 18068600, Altitude: 120, Speed: 624, Heading: 90,
		Time: Time{Year: 26, Month: 9, Day: 19, Hour: 20},
	}
	for _, a := range adds {
		l.Additions = append(l.Additions, Addition{ID: a[0], Data: a[1:]})
	}
	return l.AppendBody(nil)
}

func TestALocationComesBackAsItWentOut(t *testing.T) {
	var got Location
	if err := got.Decode(report(0, 0b11, []byte{AddMileage, 0, 18, 214, 135})); err != nil {
		t.Fatal(err)
	}
	if !got.Fix() || !got.ACC() {
		t.Fatalf("status bits: %032b", got.Status)
	}
	lat, lon := got.Degrees()
	if lat != 59.3293 || lon != 18.0686 {
		t.Fatalf("position: %v %v", lat, lon)
	}
	if got.Speed != 624 || got.Heading != 90 {
		t.Fatalf("speed and heading: %d %d", got.Speed, got.Heading)
	}
	if got.Time != (Time{Year: 26, Month: 9, Day: 19, Hour: 20}) {
		t.Fatalf("clock: %+v", got.Time)
	}
	if data, ok := got.Addition(AddMileage); !ok || len(data) != 4 {
		t.Fatalf("mileage addition: %x %t", data, ok)
	}
}

func TestTheHemisphereBitsFlipTheSign(t *testing.T) {
	var got Location
	// Bits 2 and 3 are south and west; without them a fix off Brazil lands in Sweden.
	if err := got.Decode(report(0, 0b1111)); err != nil {
		t.Fatal(err)
	}
	lat, lon := got.Degrees()
	if lat != -59.3293 || lon != -18.0686 {
		t.Fatalf("southern and western position came back as %v %v", lat, lon)
	}
}

func TestDecodingTwiceReusesTheAdditionSlice(t *testing.T) {
	body := report(0, 0b11,
		[]byte{AddMileage, 0, 18, 214, 135}, []byte{AddRSSI, 31}, []byte{AddSatellites, 11})

	var l Location
	if err := l.Decode(body); err != nil {
		t.Fatal(err)
	}
	first := &l.Additions[0]
	for range 100 {
		if err := l.Decode(body); err != nil {
			t.Fatal(err)
		}
	}
	if len(l.Additions) != 3 {
		t.Fatalf("additions accumulated across calls: %d", len(l.Additions))
	}
	if &l.Additions[0] != first {
		t.Fatal("the addition slice was reallocated, so every report allocates")
	}
}

func TestABatchKeepsEachItemsAdditions(t *testing.T) {
	var out Batch
	out.Items = []Location{{}, {}}
	for i := range out.Items {
		out.Items[i].Lat = uint32(59000000 + i)
		out.Items[i].Status = 0b11
		out.Items[i].Additions = []Addition{{ID: AddRSSI, Data: []byte{byte(20 + i)}}}
	}
	body := out.AppendBody(nil)

	var got Batch
	if err := got.Decode(body); err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 {
		t.Fatalf("items: %d", len(got.Items))
	}
	if got.Items[1].Lat != 59000001 {
		t.Fatalf("second item: %+v", got.Items[1])
	}
	if data, ok := got.Items[1].Addition(AddRSSI); !ok || data[0] != 21 {
		t.Fatalf("second item's addition: %x %t", data, ok)
	}

	// Decoding again must not grow anything: the batch is the hot path of a fleet
	// coming back online after a tunnel.
	before := &got.Items[0]
	if err := got.Decode(body); err != nil {
		t.Fatal(err)
	}
	if &got.Items[0] != before || len(got.Items) != 2 {
		t.Fatal("the batch reallocated its items on a second decode")
	}
}

func TestChannelsCountFromOne(t *testing.T) {
	got := Channels(0b101, nil)
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("channels: %v", got)
	}
	if Channels(0, nil) != nil {
		t.Fatal("a quiet mask named a channel")
	}
}

func TestAlarmNamesAreTheStandards(t *testing.T) {
	if AlarmName(AlarmEmergency) != "emergency" || AlarmName(AlarmCollision) != "collision" {
		t.Fatal("the two bits the product cares about are misnamed")
	}
	if AlarmName(32) != "" || AlarmName(-1) != "" {
		t.Fatal("a bit outside the word was given a name")
	}
}
