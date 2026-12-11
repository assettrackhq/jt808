// ABOUTME: The attachment messages, checked against frames a real device once sent.
// ABOUTME: Our own round trips would agree with our own mistakes; a capture will not.
package jsatl

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/assettrackhq/jt808"
)

func body(t *testing.T, frame string) *jt808.Message {
	t.Helper()
	raw, err := hex.DecodeString(frame)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := jt808.Unescape(nil, raw)
	if err != nil {
		t.Fatal(err)
	}
	var m jt808.Message
	if err := m.Decode(packet); err != nil {
		t.Fatal(err)
	}
	return &m
}

func TestARealFileListDecodes(t *testing.T) {
	m := body(t, "7e1210005a00000000100100013132333463642e3132333463642e250219204100"+
		"010100323032342d31312d32325f31305f30305f30305f00000000000000000000000000011c"+
		"323032342d31312d32325f31305f30305f30305f646174612e7478740000000c407e")

	var list FileList
	if err := list.Decode(m.Body); err != nil {
		t.Fatalf("a real 0x1210 was refused: %v", err)
	}
	if list.Terminal != "1234cd." {
		t.Fatalf("terminal: %q", list.Terminal)
	}
	if list.AlarmID != "2024-11-22_10_00_00_" {
		t.Fatalf("alarm id: %q", list.AlarmID)
	}
	if list.Sign.Serial != 1 || list.Sign.Count != 1 {
		t.Fatalf("alarm number: %+v", list.Sign)
	}
	if want := (jt808.Time{Year: 25, Month: 2, Day: 19, Hour: 20, Minute: 41}); list.Sign.Time != want {
		t.Fatalf("alarm clock: %+v", list.Sign.Time)
	}
	if len(list.Files) != 1 || list.Files[0].Name != "2024-11-22_10_00_00_data.txt" {
		t.Fatalf("files: %+v", list.Files)
	}
	if list.Files[0].Size != 12 {
		t.Fatalf("size: %d", list.Files[0].Size)
	}
}

func TestARealFileInfoDecodes(t *testing.T) {
	m := body(t, "7e1211002200000000100100021c323032342d31312d32325f31305f30305f30305f"+
		"646174612e747874040000000c657e")

	var info FileInfo
	if err := info.Decode(m.Body); err != nil {
		t.Fatalf("a real 0x1211 was refused: %v", err)
	}
	// The device called a .txt "other" rather than text. Its byte, its word: the type
	// is reported as it arrived, not corrected against the extension.
	if info.Name != "2024-11-22_10_00_00_data.txt" || info.Type != FileOther || info.Size != 12 {
		t.Fatalf("file info: %+v", info)
	}
	if got := info.AppendBody(nil); !bytes.Equal(got, m.Body) {
		t.Fatalf("re-encoding changed the bytes:\n got %x\nwant %x", got, m.Body)
	}
}

func TestARealDataPacketDecodes(t *testing.T) {
	// The third packet of the capture: four bytes of the file at offset zero.
	raw, err := hex.DecodeString("30316364323032342d31312d32325f31305f30305f30305f646174612e747874" +
		"000000000000000000000000000000000000000000000000000000000004" + "68656c6c")
	if err != nil {
		t.Fatal(err)
	}
	var p Packet
	used, ok := DecodePacket(raw, &p)
	if !ok {
		t.Fatal("the magic of a real packet was not recognised")
	}
	if used != len(raw) {
		t.Fatalf("used %d bytes of %d", used, len(raw))
	}
	if string(p.Name) != "2024-11-22_10_00_00_data.txt" {
		t.Fatalf("file name: %q", p.Name)
	}
	if p.Offset != 0 || string(p.Data) != "hell" {
		t.Fatalf("payload: offset %d %q", p.Offset, p.Data)
	}

	again := AppendPacket(nil, string(p.Name), p.Offset, p.Data)
	if !bytes.Equal(again, raw) {
		t.Fatalf("re-encoding changed the bytes:\n got %x\nwant %x", again, raw)
	}
}

func TestAnIncompletePacketAsksForMoreRatherThanGuessing(t *testing.T) {
	whole := AppendPacket(nil, "clip.mp4", 0, bytes.Repeat([]byte{7}, 100))
	var p Packet
	for _, n := range []int{0, 3, StreamHeader - 1, StreamHeader, StreamHeader + 99} {
		if used, ok := DecodePacket(whole[:n], &p); used != 0 || !ok {
			t.Fatalf("%d bytes in: used %d, magic %t", n, used, ok)
		}
	}
	if used, _ := DecodePacket(whole, &p); used != len(whole) {
		t.Fatalf("the whole packet used %d of %d", used, len(whole))
	}
	if _, ok := DecodePacket([]byte{0x7e, 0x12, 0x10, 0x00, 0x05}, &p); ok {
		t.Fatal("a framed message was taken for file data")
	}
}

func TestTheAttachmentRequestCarriesEverythingTheCameraMatchesOn(t *testing.T) {
	want := Request{
		Host: "10.0.0.1", TCPPort: 8809,
		Sign:    Sign{Terminal: [7]byte{'0', '0', '0', '0', '0', '0', '1'}, Time: clock, Serial: 7, Count: 2},
		AlarmID: "0000001-20260919200000-07",
	}
	data := want.AppendBody(nil)
	var got Request
	if err := got.Decode(data); err != nil {
		t.Fatal(err)
	}
	if got.Host != want.Host || got.TCPPort != want.TCPPort || got.Sign != want.Sign {
		t.Fatalf("round trip: %+v", got)
	}
	if got.AlarmID != want.AlarmID {
		t.Fatalf("alarm id: %q", got.AlarmID)
	}
}

func TestMissingSegmentsAreAskedForAgain(t *testing.T) {
	want := FileReply{
		Name: "clip.mp4", Type: FileVideo, Result: 1,
		Missing: []Segment{{Offset: 0, Length: 64}, {Offset: 512, Length: 128}},
	}
	var got FileReply
	if err := got.Decode(want.AppendBody(nil)); err != nil {
		t.Fatal(err)
	}
	if got.Name != want.Name || got.Result != 1 || len(got.Missing) != 2 {
		t.Fatalf("round trip: %+v", got)
	}
	if got.Missing[1] != (Segment{Offset: 512, Length: 128}) {
		t.Fatalf("second segment: %+v", got.Missing[1])
	}
}

// A length field the camera filled with 0xFFFFFFFF is more than any buffer holds: the
// reader must ask for more, not slice past the end or go negative on a 32-bit build.
func TestAPacketLengthPastTheBufferWaitsForMoreInsteadOfSlicing(t *testing.T) {
	raw := AppendPacket(nil, "clip", 0, []byte("x"))
	raw[58], raw[59], raw[60], raw[61] = 0xFF, 0xFF, 0xFF, 0xFF
	var p Packet
	if used, ok := DecodePacket(raw, &p); used != 0 || !ok {
		t.Fatalf("used %d, ok %v", used, ok)
	}
}
