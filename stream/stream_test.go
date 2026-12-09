// ABOUTME: The media channel read the way a camera writes it: split frames, both editions' header layouts, a reconnect.
// ABOUTME: Every buffer here is built with AppendTo, so a mistake in the writer cannot hide one in the reader.
package stream_test

import (
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/stream"
)

func packet(t uint8, sub uint8, seq uint16, payload string) stream.Packet {
	return stream.Packet{
		Seq: seq, SIM: stream.Number("951030000001"), Channel: 1, Type: t, Subpacket: sub, PT: stream.CodecH264,
		Timestamp: 1700000000000, Payload: []byte(payload),
	}
}

// The three layouts differ by the fields the standard leaves out. If the reader picks
// the wrong one, the body length is read out of the middle of the timestamp.
func TestEachHeaderLayoutIsReadWhereTheStandardPutsIt(t *testing.T) {
	cases := []struct {
		name string
		kind uint8
		size int
	}{
		{"video carries both frame intervals", stream.FrameI, 30},
		{"audio carries the clock but no intervals", stream.Audio, 26},
		{"pass-through carries no clock at all", stream.Passthrough, 18},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := packet(c.kind, stream.Atomic, 7, "payload").AppendTo(nil)
			got, used, err := stream.Parse(raw)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if used != c.size+len("payload") {
				t.Fatalf("header is %d bytes, want %d", used-len("payload"), c.size)
			}
			if string(got.Payload) != "payload" || got.Seq != 7 || got.Channel != 1 {
				t.Fatalf("packet: %+v", got)
			}
			// Six BCD bytes hold twelve digits: the media channel carries the tail of
			// a longer ident, never the whole of it.
			if got.Camera() != "951030000001" {
				t.Fatalf("camera is %q", got.Camera())
			}
		})
	}
}

// 2019 widened the SIM to ten BCD bytes and changed nothing else, so every field after
// it sits four bytes later and a 2013 reader takes the SIM's tail for the channel.
func TestThe2019HeaderCarriesTwentyDigitsAndShiftsTheRest(t *testing.T) {
	p := packet(stream.FrameI, stream.Atomic, 7, "payload")
	p.Version = jt808.V2019
	p.SIM = stream.Number("12345678901234567890")
	raw := p.AppendTo(nil)
	if len(raw) != 34+len("payload") {
		t.Fatalf("a 2019 video packet is %d bytes", len(raw))
	}
	if raw[18] != 1 || raw[19] != stream.FrameI<<4 {
		t.Fatalf("channel and type at %x", raw[18:20])
	}
	got, used, err := stream.ParseVersion(raw, jt808.V2019)
	if err != nil || used != len(raw) {
		t.Fatalf("parse: %d, %v", used, err)
	}
	if got.Camera() != "12345678901234567890" || got.Channel != 1 || string(got.Payload) != "payload" {
		t.Fatalf("packet: %+v", got)
	}

	// A 2013 packet is the same bytes it always was: the number in SIM[4:].
	old := packet(stream.FrameI, stream.Atomic, 7, "payload").AppendTo(nil)
	if string(old[8:14]) != "\x95\x10\x30\x00\x00\x01" {
		t.Fatalf("2013 SIM written as %x", old[8:14])
	}
}

func TestTheEditionIsToldFromTheFirstPackets(t *testing.T) {
	two := func(v jt808.Version) []byte {
		a := packet(stream.FrameI, stream.Atomic, 1, "first")
		b := packet(stream.FrameP, stream.Atomic, 2, "second")
		a.Version, b.Version = v, v
		return b.AppendTo(a.AppendTo(nil))
	}
	for _, v := range []jt808.Version{jt808.V2013, jt808.V2019} {
		wire := two(v)
		if got, err := stream.Detect(wire); err != nil || got != v {
			t.Fatalf("%s read as %s, %v", v, got, err)
		}
		one, _, _ := stream.ParseVersion(wire, v)
		if got, err := stream.Detect(wire[:len(one.AppendTo(nil))]); err != nil || got != v {
			t.Fatalf("one %s packet read as %s, %v", v, got, err)
		}
	}
	if _, err := stream.Detect(two(jt808.V2013)[:20]); !errors.Is(err, stream.ErrShort) {
		t.Fatalf("twenty bytes decided the edition: %v", err)
	}
}

func TestAPacketCutInHalfWaitsForItsRest(t *testing.T) {
	raw := packet(stream.FrameI, stream.Atomic, 1, "0123456789").AppendTo(nil)
	if _, _, err := stream.Parse(raw[:len(raw)-4]); !errors.Is(err, stream.ErrShort) {
		t.Fatalf("a short buffer gave %v", err)
	}
	if _, _, err := stream.Parse([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}); !errors.Is(err, stream.ErrMagic) {
		t.Fatalf("garbage gave %v", err)
	}
}

func TestAFrameSplitAcrossPacketsComesBackWhole(t *testing.T) {
	var j stream.Joiner
	if f := j.Push(packet(stream.FrameI, stream.First, 1, "hello ")); f != nil {
		t.Fatal("the first packet of a frame is not a frame")
	}
	if f := j.Push(packet(stream.FrameI, stream.Middle, 2, "there ")); f != nil {
		t.Fatal("a middle packet is not a frame either")
	}
	f := j.Push(packet(stream.FrameI, stream.Last, 3, "camera"))
	if f == nil {
		t.Fatal("the last packet did not finish the frame")
	}
	if string(f.Data) != "hello there camera" {
		t.Fatalf("frame is %q", f.Data)
	}
	if !f.Key || f.Channel != 1 || f.Timestamp != 1700000000000 || f.Codec != stream.CodecH264 {
		t.Fatalf("frame: %+v", f)
	}
}

// A camera that reconnects mid-frame starts sending Middle packets into a joiner that
// never saw the First. Gluing them to the next frame produces a picture of garbage.
func TestFragmentsWithoutTheirStartAreDropped(t *testing.T) {
	var j stream.Joiner
	if f := j.Push(packet(stream.FrameP, stream.Middle, 9, "tail")); f != nil {
		t.Fatal("a fragment with no start became a frame")
	}
	if f := j.Push(packet(stream.FrameP, stream.Last, 10, "end")); f != nil {
		t.Fatal("the end of a lost frame became a frame")
	}
	if j.Dropped() != 2 {
		t.Fatalf("dropped %d fragments, want 2", j.Dropped())
	}
	whole := j.Push(packet(stream.FrameI, stream.Atomic, 11, "clean"))
	if whole == nil || string(whole.Data) != "clean" {
		t.Fatalf("the next whole frame did not survive: %+v", whole)
	}
}

// Channels share a connection, and the standard allows them to interleave.
func TestTwoChannelsOnOneConnectionDoNotMix(t *testing.T) {
	var j stream.Joiner
	road := packet(stream.FrameI, stream.First, 1, "road-")
	cabin := packet(stream.FrameI, stream.First, 2, "cabin-")
	cabin.Channel = 2
	j.Push(road)
	j.Push(cabin)

	roadEnd := packet(stream.FrameI, stream.Last, 3, "one")
	cabinEnd := packet(stream.FrameI, stream.Last, 4, "two")
	cabinEnd.Channel = 2

	if f := j.Push(cabinEnd); f == nil || string(f.Data) != "cabin-two" {
		t.Fatalf("cabin frame: %+v", f)
	}
	if f := j.Push(roadEnd); f == nil || string(f.Data) != "road-one" {
		t.Fatalf("road frame: %+v", f)
	}
}

// kept is what a consumer is allowed to hold on to: its own copy. A frame handed to
// OnFrame belongs to the joiner and is refilled by the next packet on that channel.
type kept struct {
	channel uint8
	key     bool
	data    string
}

type recorder struct {
	mu     sync.Mutex
	opened []*stream.Stream
	frames []kept
	closed error
	done   bool
}

func (r *recorder) config() stream.Config {
	return stream.Config{
		IdleTimeout: 2 * time.Second,
		OnOpen: func(s *stream.Stream) {
			r.mu.Lock()
			r.opened = append(r.opened, s)
			r.mu.Unlock()
		},
		OnFrame: func(_ *stream.Stream, f *stream.Frame) {
			r.mu.Lock()
			r.frames = append(r.frames, kept{f.Channel, f.Key, string(f.Data)})
			r.mu.Unlock()
		},
		OnClose: func(_ *stream.Stream, err error) {
			r.mu.Lock()
			r.closed, r.done = err, true
			r.mu.Unlock()
		},
	}
}

func (r *recorder) wait(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		ok := cond()
		r.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the stream")
}

func serve(t *testing.T, cfg stream.Config) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := stream.New(cfg)
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return l.Addr().String()
}

// Packets do not arrive on read boundaries: one read can hold three of them and half
// of a fourth. The server is only correct if it keeps the half until the rest lands.
func TestTheServerAssemblesWhatArrivesInTheWrongSizedPieces(t *testing.T) {
	var r recorder
	addr := serve(t, r.config())

	var wire []byte
	wire = packet(stream.FrameI, stream.First, 1, "first-").AppendTo(wire)
	wire = packet(stream.FrameI, stream.Last, 2, "second").AppendTo(wire)
	wire = packet(stream.FrameP, stream.Atomic, 3, "alone").AppendTo(wire)

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	// Three writes that cut packets in the middle on purpose.
	for _, cut := range [][]byte{wire[:20], wire[20 : len(wire)-7], wire[len(wire)-7:]} {
		if _, err := conn.Write(cut); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.wait(t, func() bool { return len(r.frames) == 2 })

	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.opened) != 1 || r.opened[0].SIM != "951030000001" || r.opened[0].Channel != 1 {
		t.Fatalf("stream opened as %d: %+v", len(r.opened), r.opened[0])
	}
	if r.frames[0].data != "first-second" || r.frames[1].data != "alone" {
		t.Fatalf("frames: %q, %q", r.frames[0].data, r.frames[1].data)
	}
	packets, bytes, frames := r.opened[0].Counts()
	if packets != 3 || frames != 2 || bytes != int64(len(wire)) {
		t.Fatalf("counts: %d packets, %d bytes, %d frames", packets, bytes, frames)
	}
	_ = conn.Close()
}

func TestTheServerReadsA2019Camera(t *testing.T) {
	var r recorder
	addr := serve(t, r.config())
	var wire []byte
	for i, sub := range []uint8{stream.First, stream.Last} {
		p := packet(stream.FrameI, sub, uint16(i), []string{"twenty-", "digits"}[i])
		p.Version, p.SIM = jt808.V2019, stream.Number("86995103000000100001")
		wire = p.AppendTo(wire)
	}
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for _, cut := range [][]byte{wire[:25], wire[25:]} {
		if _, err := conn.Write(cut); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.wait(t, func() bool { return len(r.frames) == 1 })
	r.mu.Lock()
	defer r.mu.Unlock()
	if st := r.opened[0]; st.Version != jt808.V2019 || st.SIM != "86995103000000100001" {
		t.Fatalf("opened as %s %q", st.Version, st.SIM)
	}
	if r.frames[0].data != "twenty-digits" {
		t.Fatalf("frame %q", r.frames[0].data)
	}
}

func TestGarbageOnTheWireEndsTheConnection(t *testing.T) {
	var r recorder
	addr := serve(t, r.config())
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	wire := packet(stream.FrameI, stream.Atomic, 1, "good").AppendTo(nil)
	wire = append(wire, []byte("this is not a media packet at all, not even close")...)
	if _, err := conn.Write(wire); err != nil {
		t.Fatal(err)
	}

	r.wait(t, func() bool { return r.done })
	r.mu.Lock()
	defer r.mu.Unlock()
	if !errors.Is(r.closed, stream.ErrMagic) {
		t.Fatalf("closed with %v, want the header error", r.closed)
	}
	if len(r.frames) != 1 {
		t.Fatalf("the good frame before the garbage was lost: %d frames", len(r.frames))
	}
}

// The two hot paths: a packet arrives a hundred times a second per channel, and a
// frame every fifteenth of a second. Neither may allocate once the buffers have grown.
func BenchmarkParse(b *testing.B) {
	raw := packet(stream.FrameP, stream.Atomic, 1, strings.Repeat("x", 950)).AppendTo(nil)
	b.ReportAllocs()
	b.SetBytes(int64(len(raw)))
	for b.Loop() {
		if _, _, err := stream.Parse(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkJoinFragmented(b *testing.B) {
	body := strings.Repeat("x", 950)
	parts := []stream.Packet{
		packet(stream.FrameI, stream.First, 1, body),
		packet(stream.FrameI, stream.Middle, 2, body),
		packet(stream.FrameI, stream.Last, 3, body),
	}
	var j stream.Joiner
	b.ReportAllocs()
	b.SetBytes(int64(3 * len(body)))
	for b.Loop() {
		for _, p := range parts {
			j.Push(p)
		}
	}
}
