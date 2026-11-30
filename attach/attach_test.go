// ABOUTME: The attachment channel replayed from a capture of a real upload, packets out of order and all.
// ABOUTME: Also the case no capture covers: a camera that hangs up halfway, which must still yield evidence.
package attach_test

import (
	"encoding/hex"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/assettrackhq/jt808/attach"
	"github.com/assettrackhq/jt808/jsatl"
)

// session is a capture of one upload: the alarm's file list, the file header, three
// data packets out of order, and the completion message.
var session = []string{
	"7e1210005a00000000100100013132333463642e3132333463642e250219204100010100323032342d31312d32325f31" +
		"305f30305f30305f00000000000000000000000000011c323032342d31312d32325f31305f30305f30305f646174612e" +
		"7478740000000c407e",
	"7e1211002200000000100100021c323032342d31312d32325f31305f30305f30305f646174612e747874040000000c65" +
		"7e",
	"30316364323032342d31312d32325f31305f30305f30305f646174612e74787400000000000000000000000000000000" +
		"00000000000000000004000000046f776f72",
	"30316364323032342d31312d32325f31305f30305f30305f646174612e74787400000000000000000000000000000000" +
		"000000000000000000080000000464313233",
	"30316364323032342d31312d32325f31305f30305f30305f646174612e74787400000000000000000000000000000000" +
		"000000000000000000000000000468656c6c",
	"7e1212002200000000100100041c323032342d31312d32325f31305f30305f30305f646174612e747874040000000c60" +
		"7e",
}

type record struct {
	mu      sync.Mutex
	started []*attach.Upload
	files   []*attach.File
	done    int
}

func (r *record) config(addr string) attach.Config {
	return attach.Config{
		Addr: addr,
		OnStart: func(u *attach.Upload) {
			r.mu.Lock()
			r.started = append(r.started, u)
			r.mu.Unlock()
		},
		OnFile: func(_ *attach.Upload, f *attach.File) {
			r.mu.Lock()
			r.files = append(r.files, f)
			r.mu.Unlock()
		},
		OnDone: func(_ *attach.Upload, _ error) {
			r.mu.Lock()
			r.done++
			r.mu.Unlock()
		},
	}
}

func listen(t *testing.T, cfg attach.Config) (*attach.Server, string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := attach.New(cfg)
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return srv, l.Addr().String()
}

func (r *record) wait(t *testing.T, cond func() bool) {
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
	t.Fatal("timed out waiting for the upload")
}

func TestARealUploadIsAssembledInOrderItArrivedOutOf(t *testing.T) {
	var r record
	_, addr := listen(t, r.config(""))

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	for _, frame := range session {
		raw, err := hex.DecodeString(frame)
		if err != nil {
			t.Fatalf("frame: %v", err)
		}
		if _, err := conn.Write(raw); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	r.wait(t, func() bool { return len(r.files) == 1 })
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.started) != 1 {
		t.Fatalf("upload sessions started: %d", len(r.started))
	}
	up := r.started[0]
	if up.Ident != "1001" || up.AlarmID != "2024-11-22_10_00_00_" {
		t.Fatalf("upload: %+v", up)
	}
	if up.Sign.Serial != 1 || up.Sign.Count != 1 {
		t.Fatalf("alarm number: %+v", up.Sign)
	}

	f := r.files[0]
	if f.Name != "2024-11-22_10_00_00_data.txt" || f.Size != 12 {
		t.Fatalf("file: %+v", f)
	}
	// The packets arrived at offsets 4, 8 and 0. The file is only right if each was
	// written where it belongs rather than where it turned up.
	if string(f.Data) != "helloword123" {
		t.Fatalf("assembled file is %q", f.Data)
	}
	if !f.Complete() || f.Missing() != nil {
		t.Fatalf("a whole file was reported incomplete: %v", f.Missing())
	}
}

func TestAHalfUploadedClipIsStillHandedOver(t *testing.T) {
	var r record
	_, addr := listen(t, r.config(""))

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	for _, frame := range session[:3] { // list, file info, one packet — then silence
		raw, _ := hex.DecodeString(frame)
		if _, err := conn.Write(raw); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = conn.Close()

	r.wait(t, func() bool { return r.done == 1 })
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.files) != 0 {
		t.Fatal("an unfinished file was announced as finished")
	}
	f := r.started[0].Files()[0]
	if f.Complete() {
		t.Fatal("four bytes of twelve is not a whole file")
	}
	// What is missing is what a 0x9212 would ask for again: the head and the tail.
	missing := f.Missing()
	if len(missing) != 2 || missing[0] != (jsatl.Segment{Offset: 0, Length: 4}) ||
		missing[1] != (jsatl.Segment{Offset: 8, Length: 4}) {
		t.Fatalf("missing runs: %+v", missing)
	}
	if string(f.Data[4:8]) != "owor" {
		t.Fatalf("the packet that did arrive landed as %q", f.Data)
	}
}

func TestAPacketSentTwiceIsNotCountedTwice(t *testing.T) {
	var r record
	_, addr := listen(t, r.config(""))

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	order := []int{0, 1, 4, 4, 2, 3, 5} // the first data packet, sent twice
	for _, i := range order {
		raw, _ := hex.DecodeString(session[i])
		if _, err := conn.Write(raw); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}

	r.wait(t, func() bool { return len(r.files) == 1 })
	r.mu.Lock()
	defer r.mu.Unlock()
	if string(r.files[0].Data) != "helloword123" {
		t.Fatalf("assembled file is %q", r.files[0].Data)
	}
}
