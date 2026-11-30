// ABOUTME: The link layer against the cases a real socket produces: split reads, escapes, rubbish between frames.
// ABOUTME: A gateway that resynchronises badly loses every message after the first bad byte, so this is checked hard.
package jt808

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestEscapingSurvivesTheBytesItExistsFor(t *testing.T) {
	// Both escape triggers, next to each other and at the edges.
	payload := []byte{0x7e, 0x01, 0x7d, 0x7d, 0x7e, 0x02, 0x7e}
	frame := AppendFrame(nil, payload)

	if bytes.Contains(frame[1:len(frame)-1], []byte{Delimiter}) {
		t.Fatalf("a delimiter survived into the frame: %x", frame)
	}
	got, err := Unescape(nil, frame)
	if err != nil {
		t.Fatalf("unescape: %v", err)
	}
	// The checksum byte rides at the end of the packet.
	if !bytes.Equal(got[:len(got)-1], payload) {
		t.Fatalf("round trip gave %x, want %x", got[:len(got)-1], payload)
	}
	if Checksum(got) != 0 {
		t.Fatal("the checksum does not verify its own packet")
	}
}

func TestACorruptedFrameIsRefusedNotGuessed(t *testing.T) {
	frame := AppendFrame(nil, []byte{0x02, 0x00, 0x00, 0x20, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08})
	bad := bytes.Clone(frame)
	bad[5] ^= 0xff
	if _, err := Unescape(nil, bad); !errors.Is(err, ErrChecksum) {
		t.Fatalf("a flipped bit passed the checksum: %v", err)
	}
	if _, err := Unescape(nil, []byte{Delimiter, 0x7d, 0x09, Delimiter}); !errors.Is(err, ErrEscape) {
		t.Fatalf("an unknown escape was accepted: %v", err)
	}
}

// slowReader hands out one or two bytes at a time, which is what a modem on a bad
// link looks like from this side.
type slowReader struct {
	data []byte
	at   int
}

func (r *slowReader) Read(p []byte) (int, error) {
	if r.at >= len(r.data) {
		return 0, io.EOF
	}
	n := min(len(p), 3, len(r.data)-r.at)
	copy(p, r.data[r.at:r.at+n])
	r.at += n
	return n, nil
}

func TestScannerReassemblesFramesSplitAcrossReads(t *testing.T) {
	var wire []byte
	for i := range 5 {
		frame, err := AppendPacket(nil, Header{
			ID: MsgLocation, Version: V2019, Phone: AppendPhone(nil, "869951030000001", 10),
			Serial: uint16(i),
		}, bytes.Repeat([]byte{0x7e}, 8)) // a body that is all escapes
		if err != nil {
			t.Fatal(err)
		}
		wire = append(wire, frame...)
	}

	s := NewScanner(&slowReader{data: wire}, 0)
	var got int
	for s.Scan() {
		m := s.Message()
		if m.Header.ID != MsgLocation || m.Header.Serial != uint16(got) {
			t.Fatalf("message %d came out as %+v", got, m.Header)
		}
		if len(m.Body) != 8 {
			t.Fatalf("body %d is %d bytes", got, len(m.Body))
		}
		got++
	}
	if err := s.Err(); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if got != 5 {
		t.Fatalf("read %d frames of 5", got)
	}
}

func TestScannerResynchronisesAfterRubbish(t *testing.T) {
	good, err := AppendPacket(nil, Header{ID: MsgHeartbeat, Phone: AppendPhone(nil, "1", 6)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Half a frame from a dropped connection, then a whole one.
	wire := append([]byte{Delimiter, 0x02, 0x00, 0x41}, good...)

	s := NewScanner(bytes.NewReader(wire), 0)
	if !s.Scan() {
		t.Fatalf("nothing came out: %v", s.Err())
	}
	if s.Message().Header.ID != MsgHeartbeat {
		t.Fatalf("resynchronised onto %s", s.Message().Header.ID)
	}
}
