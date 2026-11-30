// ABOUTME: Framing and headers: the same frames off the wire, read the same way by both.
// ABOUTME: Their terminal builds the frames, because that is the code real cameras were tested against.
package conformance

import (
	"bytes"
	"testing"

	ours "github.com/assettrackhq/jt808"
	ref "github.com/cuteLittleDevil/go-jt808/protocol/jt808"
	"github.com/cuteLittleDevil/go-jt808/shared/consts"
	"github.com/cuteLittleDevil/go-jt808/terminal"
)

const ident = "869951030000001"

func TestTheirFramesDecodeToTheSameHeader(t *testing.T) {
	for _, c := range []struct {
		name   string
		theirs consts.ProtocolVersionType
		ours   ours.Version
	}{
		{"2013", consts.JT808Protocol2013, ours.V2013},
		{"2019", consts.JT808Protocol2019, ours.V2019},
	} {
		t.Run(c.name, func(t *testing.T) {
			device := terminal.New(terminal.WithHeader(c.theirs, ident))
			// A body full of bytes that have to be escaped, so framing is exercised too.
			body := bytes.Repeat([]byte{0x7e, 0x7d, 0x01, 0x02}, 8)
			frame := device.CreateCommandData(consts.T0200LocationReport, body)

			packet, err := ours.Unescape(nil, frame)
			if err != nil {
				t.Fatalf("we refused a frame their terminal built: %v", err)
			}
			var got ours.Message
			if err := got.Decode(packet); err != nil {
				t.Fatalf("we refused their packet: %v", err)
			}

			want := ref.NewJTMessage()
			if err := want.Decode(frame); err != nil {
				t.Fatalf("their own decoder refused it: %v", err)
			}

			if uint16(got.Header.ID) != want.Header.ID {
				t.Errorf("message id: ours 0x%04x, theirs 0x%04x", got.Header.ID, want.Header.ID)
			}
			if got.Header.Serial != want.Header.SerialNumber {
				t.Errorf("serial: ours %d, theirs %d", got.Header.Serial, want.Header.SerialNumber)
			}
			if p := ours.Phone(got.Header.Phone); p != want.Header.TerminalPhoneNo {
				t.Errorf("terminal number: ours %q, theirs %q", p, want.Header.TerminalPhoneNo)
			}
			if got.Header.Version != c.ours {
				t.Errorf("edition: ours %s, theirs %s", got.Header.Version, c.theirs)
			}
			if !bytes.Equal(got.Body, want.Body) {
				t.Errorf("body\n ours %x\ntheirs %x", got.Body, want.Body)
			}

			// And the other way: what we build, their decoder has to accept unchanged.
			mine, err := ours.AppendPacket(nil, got.Header, body)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(mine, frame) {
				t.Errorf("the same message frames differently\n ours %x\ntheirs %x", mine, frame)
			}
		})
	}
}

func TestEscapingAgreesOnEveryByte(t *testing.T) {
	// Every byte value, so neither escape rule can be missed.
	body := make([]byte, 256)
	for i := range body {
		body[i] = byte(i)
	}
	device := terminal.New(terminal.WithHeader(consts.JT808Protocol2019, ident))
	frame := device.CreateCommandData(consts.T0200LocationReport, body)

	packet, err := ours.Unescape(nil, frame)
	if err != nil {
		t.Fatalf("unescape: %v", err)
	}
	var m ours.Message
	if err := m.Decode(packet); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.Body, body) {
		t.Fatalf("a body of every byte came back changed:\n got %x\nwant %x", m.Body, body)
	}
}

func TestAFragmentedMessageIsSplitTheSameWay(t *testing.T) {
	// Their library splits a long body into packets of a thousand bytes. Ours does not
	// split at all — the platform never sends a body that long — so what is checked is
	// that we read each of their packets and see the fragment fields they wrote.
	device := terminal.New(terminal.WithHeader(consts.JT808Protocol2019, ident))
	body := bytes.Repeat([]byte{0x33}, 2500)
	frames := device.CreateCommandData(consts.T0200LocationReport, body)

	var (
		total, index []uint16
		assembled    []byte
		rest         = frames
	)
	for {
		frame, tail := ours.Frame(rest)
		if frame == nil {
			break
		}
		rest = tail
		packet, err := ours.Unescape(nil, frame)
		if err != nil {
			t.Fatalf("fragment: %v", err)
		}
		var m ours.Message
		if err := m.Decode(packet); err != nil {
			t.Fatalf("fragment: %v", err)
		}
		total = append(total, m.Header.Total)
		index = append(index, m.Header.Index)
		assembled = append(assembled, m.Body...)
	}

	if len(total) != 3 {
		t.Fatalf("2500 bytes came out as %d packets", len(total))
	}
	for i, n := range total {
		if n != 3 || index[i] != uint16(i+1) {
			t.Fatalf("packet %d says %d of %d", i, index[i], n)
		}
	}
	if !bytes.Equal(assembled, body) {
		t.Fatal("the fragments do not reassemble into what was sent")
	}
}

func TestTheChecksumIsTheSameFunction(t *testing.T) {
	device := terminal.New(terminal.WithHeader(consts.JT808Protocol2019, ident))
	frame := device.CreateDefaultCommandData(consts.T0002HeartBeat)
	if _, err := ours.Unescape(nil, frame); err != nil {
		t.Fatalf("their checksum does not satisfy ours: %v", err)
	}
	// And a frame of ours satisfies theirs, which the round trip above already
	// covers for the body — this covers the empty one.
	packet, _ := ours.Unescape(nil, frame)
	var m ours.Message
	if err := m.Decode(packet); err != nil {
		t.Fatal(err)
	}
	mine, err := ours.AppendPacket(nil, m.Header, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ref.NewJTMessage().Decode(mine) != nil {
		t.Fatal("their decoder refused a frame of ours")
	}
}
