// ABOUTME: A media connection that sends what no camera does: every channel number, a callback that panics.
// ABOUTME: Memory is bounded by the configuration, not by the sender, and a panic ends one connection.
package stream_test

import (
	"net"
	"testing"
	"time"

	"github.com/assettrackhq/jt808/stream"
)

func TestChannelsPastTheLimitAreDroppedNotBuffered(t *testing.T) {
	j := stream.Joiner{MaxChannels: 2}
	for ch := uint8(1); ch <= 5; ch++ {
		p := packet(stream.FrameI, stream.First, uint16(ch), "start")
		p.Channel = ch
		j.Push(p)
	}
	if j.Dropped() != 3 {
		t.Fatalf("dropped %d packets, want the 3 on channels past the limit", j.Dropped())
	}
	end := packet(stream.FrameI, stream.Last, 9, "-end")
	end.Channel = 2
	if f := j.Push(end); f == nil || string(f.Data) != "start-end" {
		t.Fatalf("a channel inside the limit lost its frame: %+v", f)
	}
}

func TestAPanickingCallbackEndsOnlyItsOwnConnection(t *testing.T) {
	var r recorder
	cfg := r.config()
	onFrame := cfg.OnFrame
	cfg.OnFrame = func(s *stream.Stream, f *stream.Frame) {
		if string(f.Data) == "boom" {
			panic("handler bug")
		}
		onFrame(s, f)
	}
	addr := serve(t, cfg)

	bad, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer bad.Close()
	if _, err := bad.Write(packet(stream.FrameI, stream.Atomic, 1, "boom").AppendTo(nil)); err != nil {
		t.Fatal(err)
	}
	_ = bad.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := bad.Read(make([]byte, 1)); err == nil || isTimeout(err) {
		t.Fatalf("the connection was not closed after the panic: %v", err)
	}

	good, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer good.Close()
	if _, err := good.Write(packet(stream.FrameI, stream.Atomic, 1, "fine").AppendTo(nil)); err != nil {
		t.Fatal(err)
	}
	r.wait(t, func() bool { return len(r.frames) == 1 && r.frames[0].data == "fine" })
}

func isTimeout(err error) bool {
	ne, ok := err.(net.Error)
	return ok && ne.Timeout()
}
