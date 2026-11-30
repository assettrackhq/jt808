// ABOUTME: What the protocol costs per message, which is the whole reason for the buffer discipline.
// ABOUTME: A thousand cameras reporting every five seconds is two hundred of these a second, forever.
package jt808

import "testing"

func benchLocation() Location {
	return Location{
		Alarm: 0, Status: 0b11,
		Lat: 59329300, Lon: 18068600, Altitude: 120, Speed: 624, Heading: 271,
		Time: Time{Year: 26, Month: 9, Day: 19, Hour: 20, Minute: 30, Second: 15},
		Additions: []Addition{
			{ID: AddMileage, Data: []byte{0x00, 0x12, 0xd6, 0x87}},
			{ID: AddRSSI, Data: []byte{0x1f}},
			{ID: AddSatellites, Data: []byte{0x0b}},
		},
	}
}

func BenchmarkLocationDecode(b *testing.B) {
	out := benchLocation()
	body := out.AppendBody(nil)
	var l Location

	b.ReportAllocs()
	for b.Loop() {
		if err := l.Decode(body); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLocationEncode(b *testing.B) {
	l := benchLocation()
	buf := make([]byte, 0, 128)

	b.ReportAllocs()
	for b.Loop() {
		buf = l.AppendBody(buf[:0])
	}
}

func BenchmarkFrameRoundTrip(b *testing.B) {
	out := benchLocation()
	body := out.AppendBody(nil)
	h := Header{ID: MsgLocation, Version: V2019, Phone: AppendPhone(nil, "869951030000001", 10)}
	frame := make([]byte, 0, 256)
	packet := make([]byte, 0, 256)
	var m Message

	b.ReportAllocs()
	for b.Loop() {
		var err error
		if frame, err = AppendPacket(frame[:0], h, body); err != nil {
			b.Fatal(err)
		}
		if packet, err = Unescape(packet[:0], frame); err != nil {
			b.Fatal(err)
		}
		if err := m.Decode(packet); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBatchDecode(b *testing.B) {
	out := Batch{Stored: 1, Items: make([]Location, 50)}
	for i := range out.Items {
		out.Items[i] = benchLocation()
	}
	body := out.AppendBody(nil)
	var batch Batch

	b.ReportAllocs()
	for b.Loop() {
		if err := batch.Decode(body); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPhone(b *testing.B) {
	bcd := AppendPhone(nil, "869951030000001", 10)
	b.ReportAllocs()
	for b.Loop() {
		_ = Phone(bcd)
	}
}
