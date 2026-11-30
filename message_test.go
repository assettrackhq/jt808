// ABOUTME: Headers of both editions, the terminal number, and the fields a fragment adds.
// ABOUTME: Getting a header wrong makes every message unreadable, so it is checked byte for byte.
package jt808

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestHeadersOfBothEditionsSurviveARoundTrip(t *testing.T) {
	for _, c := range []struct {
		name    string
		version Version
		ident   string
	}{
		{"2013", V2013, "13800138000"},
		{"2019", V2019, "869951030000001"},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := Header{
				ID:      MsgLocation,
				Version: c.version,
				Phone:   AppendPhone(nil, c.ident, c.version.PhoneLen()),
				Serial:  0x1234,
			}
			frame, err := AppendPacket(nil, want, []byte{1, 2, 3})
			if err != nil {
				t.Fatal(err)
			}
			packet, err := Unescape(nil, frame)
			if err != nil {
				t.Fatal(err)
			}
			var got Message
			if err := got.Decode(packet); err != nil {
				t.Fatal(err)
			}
			if got.Header.ID != want.ID || got.Header.Serial != want.Serial {
				t.Fatalf("header: %+v", got.Header)
			}
			if got.Header.Version != c.version {
				t.Fatalf("edition came back as %s", got.Header.Version)
			}
			if Phone(got.Header.Phone) != c.ident {
				t.Fatalf("terminal number came back as %q", Phone(got.Header.Phone))
			}
			if !bytes.Equal(got.Body, []byte{1, 2, 3}) {
				t.Fatalf("body: %x", got.Body)
			}
		})
	}
}

func TestFragmentFieldsAreReadAndWritten(t *testing.T) {
	frame, err := AppendPacket(nil, Header{
		ID: MsgResourceList, Phone: AppendPhone(nil, "1", 6), Serial: 9, Total: 3, Index: 2,
	}, []byte{0xaa})
	if err != nil {
		t.Fatal(err)
	}
	packet, err := Unescape(nil, frame)
	if err != nil {
		t.Fatal(err)
	}
	var m Message
	if err := m.Decode(packet); err != nil {
		t.Fatal(err)
	}
	if m.Header.Total != 3 || m.Header.Index != 2 {
		t.Fatalf("fragment: %+v", m.Header)
	}
}

func TestABodyLongerThanItsHeaderSaysIsRefused(t *testing.T) {
	frame, err := AppendPacket(nil, Header{ID: MsgHeartbeat, Phone: AppendPhone(nil, "1", 6)}, []byte{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	packet, err := Unescape(nil, frame)
	if err != nil {
		t.Fatal(err)
	}
	var m Message
	if err := m.Decode(append(packet, 0x00)); err == nil {
		t.Fatal("an extra byte slipped past the length check")
	}
}

// A capture from a real device: the message that opens an attachment upload. The
// header is what matters here — a 2013 header with a six-byte number.
func TestARealFrameFromADeviceDecodes(t *testing.T) {
	raw, err := hex.DecodeString("7e1210005a00000000100100013132333463642e3132333463642e250219204100" +
		"010100323032342d31312d32325f31305f30305f30305f00000000000000000000000000011c" +
		"323032342d31312d32325f31305f30305f30305f646174612e7478740000000c407e")
	if err != nil {
		t.Fatal(err)
	}
	packet, err := Unescape(nil, raw)
	if err != nil {
		t.Fatalf("a frame a device really sent was refused: %v", err)
	}
	var m Message
	if err := m.Decode(packet); err != nil {
		t.Fatal(err)
	}
	if m.Header.ID != MsgAlarmFiles || m.Header.Version != V2013 {
		t.Fatalf("header: %+v", m.Header)
	}
	if got := Phone(m.Header.Phone); got != "1001" {
		t.Fatalf("terminal number: %q", got)
	}
	if len(m.Body) != 90 {
		t.Fatalf("body is %d bytes, the header said 90", len(m.Body))
	}
}

func TestTheClockAndTheTerminalNumberRoundTrip(t *testing.T) {
	want := Time{Year: 26, Month: 9, Day: 19, Hour: 20, Minute: 0, Second: 0}
	got, ok := DecodeTime(want.AppendBCD(nil))
	if !ok || got != want {
		t.Fatalf("clock came back as %+v (ok=%t)", got, ok)
	}
	if s := want.String(); s != "20260919200000" {
		t.Fatalf("printed clock: %q", s)
	}
	if _, ok := DecodeTime([]byte{0x2a, 0x09, 0x19, 0x20, 0x00, 0x00}); ok {
		t.Fatal("a nibble above nine was accepted as a date")
	}
	if got := Phone(AppendPhone(nil, "869951030000001", 10)); got != "869951030000001" {
		t.Fatalf("terminal number: %q", got)
	}
}
