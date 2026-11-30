// ABOUTME: The media channel checked against the reference: same bytes out, same fields in, both ways.
// ABOUTME: Including the reference's own capture vectors, because those came off cameras and ours did not.
package conformance

import (
	"bytes"
	"encoding/hex"
	"testing"

	ours "github.com/assettrackhq/jt808/stream"
	theirs "github.com/cuteLittleDevil/go-jt808/protocol/jt1078"
)

const camera = "295696659617"

// layouts are the three shapes of a 1078 header. The body length sits at a different
// offset in each, and everything after a wrong offset is garbage.
var layouts = []struct {
	name      string
	ourType   uint8
	theirType theirs.DataType
	sub       uint8
	theirSub  theirs.SubcontractType
	mark      bool
}{
	{"video I, atomic", ours.FrameI, theirs.DataTypeI, ours.Atomic, theirs.SubcontractTypeAtomic, true},
	{"video P, first of a frame", ours.FrameP, theirs.DataTypeP, ours.First, theirs.SubcontractTypeFirst, false},
	{"video B, middle of a frame", ours.FrameB, theirs.DataTypeB, ours.Middle, theirs.SubcontractTypeMiddle, false},
	{"audio", ours.Audio, theirs.DataTypeA, ours.Atomic, theirs.SubcontractTypeAtomic, true},
	{"pass-through", ours.Passthrough, theirs.DataTypePenetrate, ours.Atomic, theirs.SubcontractTypeAtomic, false},
}

func theirPacket(l int, body []byte) *theirs.Packet {
	c := layouts[l]
	p := theirs.NewCustomPacket(camera, 1, func(p *theirs.Packet) {
		p.DataType = c.theirType
		p.SubcontractType = c.theirSub
		p.Flag.PT = theirs.PTH264
		p.Flag.M = 0
		p.Seq = 42
		p.Timestamp = 1700000000000
		p.LastIFrameInterval = 40
		p.LastFrameInterval = 20
		p.Body = body
	})
	if c.mark {
		p.Flag.M = 1
	}
	return p
}

func ourPacket(l int, body []byte) ours.Packet {
	c := layouts[l]
	return ours.Packet{
		Seq: 42, SIM: ours.Number(camera), PT: ours.CodecH264, Mark: c.mark,
		Channel: 1, Type: c.ourType, Subpacket: c.sub,
		Timestamp: 1700000000000, LastIFrame: 40, LastFrame: 20,
		Payload: body,
	}
}

func TestMediaPacketsEncodeIdentically(t *testing.T) {
	body := []byte("a picture, or a piece of one")
	for i, c := range layouts {
		t.Run(c.name, func(t *testing.T) {
			want, err := theirPacket(i, body).Encode()
			if err != nil {
				t.Fatal(err)
			}
			same(t, c.name, ourPacket(i, body).AppendTo(nil), want)
		})
	}
}

func TestWhatTheyWriteWeRead(t *testing.T) {
	body := []byte("a picture, or a piece of one")
	for i, c := range layouts {
		t.Run(c.name, func(t *testing.T) {
			raw, err := theirPacket(i, body).Encode()
			if err != nil {
				t.Fatal(err)
			}
			got, used, err := ours.Parse(raw)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if used != len(raw) {
				t.Fatalf("read %d bytes of %d", used, len(raw))
			}
			if got.Camera() != camera || got.Channel != 1 || got.Seq != 42 {
				t.Fatalf("header: %+v", got)
			}
			if got.Type != c.ourType || got.Subpacket != c.sub || got.Mark != c.mark {
				t.Fatalf("type %d/%d mark %v", got.Type, got.Subpacket, got.Mark)
			}
			if !bytes.Equal(got.Payload, body) {
				t.Fatalf("body is %q", got.Payload)
			}
			if c.ourType != ours.Passthrough && got.Timestamp != 1700000000000 {
				t.Fatalf("timestamp is %d", got.Timestamp)
			}
		})
	}
}

func TestWhatWeWriteTheyRead(t *testing.T) {
	body := []byte("a picture, or a piece of one")
	for i, c := range layouts {
		t.Run(c.name, func(t *testing.T) {
			raw := ourPacket(i, body).AppendTo(nil)
			p := theirs.NewPacket()
			rest, err := p.Decode(raw)
			if err != nil {
				t.Fatalf("the reference could not read it: %v", err)
			}
			if len(rest) != 0 {
				t.Fatalf("%d bytes left over", len(rest))
			}
			if p.Sim != camera || p.LogicChannel != 1 || p.Seq != 42 {
				t.Fatalf("header: sim %q channel %d seq %d", p.Sim, p.LogicChannel, p.Seq)
			}
			if p.DataType != c.theirType || p.SubcontractType != c.theirSub {
				t.Fatalf("type %v/%v", p.DataType, p.SubcontractType)
			}
			if !bytes.Equal(p.Body, body) {
				t.Fatalf("body is %q", p.Body)
			}
		})
	}
}

// Their own decode vectors. These are the shapes that came off cameras, including the
// two-packet buffer that a reader has to split rather than swallow whole.
func TestTheirCaptureVectorsReadTheSame(t *testing.T) {
	// One atomic video I frame, straight out of the reference's own decode table.
	const vector = "3031636481060000295696659617010000000000000000000000000000020000"
	vectors := []string{
		vector,
		// and two of them in one buffer, which is what a read off a socket looks like:
		// the reader has to stop at the end of the first, not swallow both.
		vector + vector,
	}
	for _, v := range vectors {
		raw, err := hex.DecodeString(v)
		if err != nil {
			t.Fatal(err)
		}
		for at := 0; at < len(raw); {
			got, used, err := ours.Parse(raw[at:])
			if err != nil {
				t.Fatalf("parse at %d: %v", at, err)
			}
			p := theirs.NewPacket()
			if _, err := p.Decode(raw[at:]); err != nil {
				t.Fatalf("the reference at %d: %v", at, err)
			}
			if got.Camera() != p.Sim || got.Channel != p.LogicChannel || got.Seq != p.Seq {
				t.Fatalf("headers disagree: ours %+v, theirs sim %q channel %d seq %d",
					got, p.Sim, p.LogicChannel, p.Seq)
			}
			if !bytes.Equal(got.Payload, p.Body) {
				t.Fatalf("bodies disagree: %q against %q", got.Payload, p.Body)
			}
			at += used
		}
	}
}
