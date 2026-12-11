// ABOUTME: An upload channel fed by a camera that lies about offsets and sizes, or by a handler that panics.
// ABOUTME: Nothing here may crash the process or allocate what the camera merely claims.
package attach_test

import (
	"encoding/hex"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/attach"
	"github.com/assettrackhq/jt808/jsatl"
)

const clip = "2024-11-22_10_00_00_data.txt"

func send(t *testing.T, conn net.Conn, raw ...[]byte) {
	t.Helper()
	for _, b := range raw {
		if _, err := conn.Write(b); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func opening(t *testing.T) [][]byte {
	t.Helper()
	var out [][]byte
	for _, frame := range session[:2] {
		raw, err := hex.DecodeString(frame)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, raw)
	}
	return out
}

// closedByServer reports whether the server hung up, which is how a refused packet
// ends a connection.
func closedByServer(t *testing.T, conn net.Conn) bool {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 512)
	for {
		if _, err := conn.Read(buf); err != nil {
			return err == io.EOF || !isTimeout(err)
		}
	}
}

func isTimeout(err error) bool {
	ne, ok := err.(net.Error)
	return ok && ne.Timeout()
}

// 0xFFFFFFFF plus one byte wraps to zero in 32 bits, which used to slip past the
// limit and then slice a buffer at an offset it does not have.
func TestAnOffsetThatWrapsTheEndIsRefusedAndTheConnectionDropped(t *testing.T) {
	var r record
	_, addr := listen(t, r.config(""))
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	send(t, conn, opening(t)...)
	send(t, conn, jsatl.AppendPacket(nil, clip, 0xFFFFFFFF, []byte{1}))
	if !closedByServer(t, conn) {
		t.Fatal("the connection survived a packet past the end of any file")
	}
	r.wait(t, func() bool { return r.done == 1 })

	// The server is still serving.
	again, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	for _, frame := range session {
		raw, _ := hex.DecodeString(frame)
		send(t, again, raw)
	}
	r.wait(t, func() bool { return len(r.files) == 1 })
}

func TestAPacketPastWhatTheCameraDeclaredIsRefused(t *testing.T) {
	var r record
	_, addr := listen(t, r.config(""))
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	send(t, conn, opening(t)...)
	send(t, conn, jsatl.AppendPacket(nil, clip, 8, []byte("12345")))
	if !closedByServer(t, conn) {
		t.Fatal("a packet that ends past the declared size was accepted")
	}
}

// The size in a 0x1210 list is the camera's word, and the buffer is allocated up
// front: believing a four-gigabyte claim would allocate four gigabytes.
func TestADeclaredSizePastTheLimitIsNeverAllocated(t *testing.T) {
	var r record
	cfg := r.config("")
	cfg.MaxFile = 1 << 20
	_, addr := listen(t, cfg)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	list := jsatl.FileList{Terminal: "1234cd", AlarmID: "alarm", Files: []jsatl.FileEntry{{Name: "big", Size: 0xFFFFFFFF}}}
	frame, err := jt808.AppendPacket(nil, jt808.Header{
		ID: jt808.MsgAlarmFiles, Version: jt808.V2013, Phone: jt808.AppendPhone(nil, "1001", 6), Serial: 1,
	}, list.AppendBody(nil))
	if err != nil {
		t.Fatal(err)
	}
	send(t, conn, frame)
	send(t, conn, jsatl.AppendPacket(nil, "big", 0, []byte{1}))
	if !closedByServer(t, conn) {
		t.Fatal("a packet for a file declared past the limit was accepted")
	}
	r.wait(t, func() bool { return r.done == 1 })
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := len(r.started[0].Files()); n != 0 {
		t.Fatalf("%d files were created from a refused declaration", n)
	}
}

func TestFilesPastTheLimitAreRefused(t *testing.T) {
	var r record
	cfg := r.config("")
	cfg.MaxFiles = 3
	_, addr := listen(t, cfg)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	send(t, conn, opening(t)...)
	for i := range 5 {
		_, _ = conn.Write(jsatl.AppendPacket(nil, "f"+strconv.Itoa(i), 0, []byte{1}))
	}
	if !closedByServer(t, conn) {
		t.Fatal("the connection kept opening files past the limit")
	}
	r.wait(t, func() bool { return r.done == 1 })
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := len(r.started[0].Files()); n > 3 {
		t.Fatalf("%d files kept, limit is 3", n)
	}
}

func TestManyDisjointRunsInOneFileAreRefused(t *testing.T) {
	var r record
	cfg := r.config("")
	cfg.MaxRuns = 8
	_, addr := listen(t, cfg)
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	send(t, conn, opening(t)...)
	for i := uint32(0); i < 40; i += 2 { // every other byte: no run touches the next
		_, _ = conn.Write(jsatl.AppendPacket(nil, "undeclared", i, []byte{1}))
	}
	if !closedByServer(t, conn) {
		t.Fatal("a file in hundreds of pieces was accepted")
	}
}

func TestAPanickingCallbackEndsOnlyItsOwnConnection(t *testing.T) {
	var r record
	cfg := r.config("")
	onFile := cfg.OnFile
	cfg.OnFile = func(u *attach.Upload, f *attach.File) {
		onFile(u, f)
		panic("handler bug")
	}
	_, addr := listen(t, cfg)

	for round := range 2 {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatalf("round %d: the server stopped listening: %v", round, err)
		}
		for _, frame := range session {
			raw, _ := hex.DecodeString(frame)
			_, _ = conn.Write(raw)
			time.Sleep(10 * time.Millisecond)
		}
		if !closedByServer(t, conn) {
			t.Fatalf("round %d: the connection outlived the panic", round)
		}
		_ = conn.Close()
		want := round + 1
		r.wait(t, func() bool { return len(r.files) == want && r.done == want })
	}
}
