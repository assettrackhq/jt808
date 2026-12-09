package jt808

import (
	"encoding/hex"
	"testing"
)

// The bodies below are the examples the vendor's JT/T 1078 document gives for each
// message, with the frame around them taken off.

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestThePlaybackControlExamplesRead(t *testing.T) {
	var seek PlaybackControl
	if err := seek.Decode(mustHex(t, "070500260515120000")); err != nil {
		t.Fatal(err)
	}
	want := PlaybackControl{Channel: 7, Command: PlaybackSeek, Seek: Time{Year: 26, Month: 5, Day: 15, Hour: 12}}
	if seek != want {
		t.Fatalf("read %+v", seek)
	}
	if got := hex.EncodeToString(seek.AppendBody(nil)); got != "070500260515120000" {
		t.Fatalf("wrote %s", got)
	}

	var short PlaybackControl
	if err := short.Decode(mustHex(t, "010000")); err != nil {
		t.Fatalf("the three-byte body of table 25's example: %v", err)
	}
	if short.Channel != 1 || short.Command != PlaybackStart || !short.Seek.IsZero() {
		t.Fatalf("read %+v", short)
	}
}

func TestTheSmallControlMessagesRoundTrip(t *testing.T) {
	var up UploadControl
	if err := up.Decode(mustHex(t, "000102")); err != nil {
		t.Fatal(err)
	}
	if up.Serial != 1 || up.Command != UploadCancel {
		t.Fatalf("upload control: %+v", up)
	}

	var status StreamStatus
	if err := status.Decode(mustHex(t, "0105")); err != nil {
		t.Fatal(err)
	}
	if status != (StreamStatus{Channel: 1, Loss: 5}) || hex.EncodeToString(status.AppendBody(nil)) != "0105" {
		t.Fatalf("stream status: %+v", status)
	}
}

func TestTheCalendarAsksInBCDAndAnswersWithItsSerialLast(t *testing.T) {
	q := QueryCalendar{Media: 0, Year: 26, Month: 5}
	if got := hex.EncodeToString(q.AppendBody(nil)); got != "002605" {
		t.Fatalf("query wrote %s", got)
	}
	var back QueryCalendar
	if err := back.Decode(mustHex(t, "002605")); err != nil || back != q {
		t.Fatalf("query read %+v, %v", back, err)
	}
	if err := back.Decode(mustHex(t, "00261a")); err == nil {
		t.Fatal("a month of 1a was read as a month")
	}

	var cal Calendar
	if err := cal.Decode(mustHex(t, "00007fff0001")); err != nil {
		t.Fatal(err)
	}
	if cal.Serial != 1 {
		t.Fatalf("serial %d", cal.Serial)
	}
	if !cal.Has(1) || !cal.Has(15) || cal.Has(16) || cal.Has(0) {
		t.Fatalf("days %032b", cal.Days)
	}
}

func TestTheAOVQueryIsAResourceQuery(t *testing.T) {
	body := mustHex(t, "012605150000002605152359590000000000000000000000")
	var q QueryResources
	if err := q.Decode(body); err != nil {
		t.Fatal(err)
	}
	if q.Channel != 1 || q.To != (Time{Year: 26, Month: 5, Day: 15, Hour: 23, Minute: 59, Second: 59}) {
		t.Fatalf("read %+v", q)
	}
}

func TestTheAOVListReadsBothListsAndWritesThemBack(t *testing.T) {
	const body = "0100" + "00000001" +
		"01" + "260515120000" + "260515121200" + "0000000000000000" + "020101" + "00000400" + "00000000" +
		"00000001" +
		"01" + "0000000000000001" + "260515120300" + "003c" + "00000000"
	var list AOVList
	if err := list.Decode(mustHex(t, body)); err != nil {
		t.Fatal(err)
	}
	if list.Serial != 0x0100 || len(list.Items) != 1 || len(list.Events) != 1 {
		t.Fatalf("read %+v", list)
	}
	if r := list.Items[0]; r.Size != 0x400 || r.Media != CardVideoOnly || r.To.Minute != 12 {
		t.Fatalf("resource %+v", r)
	}
	e := list.Events[0]
	if e.Type&EventAOVPriority == 0 || e.Duration != 60 || e.At.Minute != 3 {
		t.Fatalf("event %+v", e)
	}
	if got := hex.EncodeToString(list.AppendBody(nil)); got != body {
		t.Fatalf("wrote %s", got)
	}

	if err := list.Decode(mustHex(t, body[:len(body)-2])); err == nil {
		t.Fatal("an event cut short was read")
	}
}

func TestTheFTPUploadExampleReadsAndWritesBack(t *testing.T) {
	body := "0f" + hex.EncodeToString([]byte("192.168.130.193")) + "0015" +
		"09" + hex.EncodeToString([]byte("anonymous")) + "00" + "012f" +
		"07" + "260515000000" + "260515010000" + "0000000000000000" + "02010100"
	var up FTPUpload
	if err := up.Decode(mustHex(t, body)); err != nil {
		t.Fatal(err)
	}
	if up.Host != "192.168.130.193" || up.Port != 21 || up.User != "anonymous" || up.Password != "" ||
		up.Path != "/" || up.Channel != 7 || up.Media != CardVideoOnly || up.When != 0 {
		t.Fatalf("read %+v", up)
	}
	if got := hex.EncodeToString(up.AppendBody(nil)); got != body {
		t.Fatalf("wrote %s", got)
	}
}
