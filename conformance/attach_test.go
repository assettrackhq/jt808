// ABOUTME: The same captured upload replayed into both attachment servers, and the files compared.
// ABOUTME: Assembly by offset is where a clip quietly comes out as noise, so it is checked against theirs.
package conformance

import (
	"bytes"
	"encoding/hex"
	"net"
	"sync"
	"testing"
	"time"

	ourattach "github.com/assettrackhq/jt808/attach"
	refattach "github.com/cuteLittleDevil/go-jt808/attachment"
)

// session is a capture of one upload: the alarm's file list, the file header, three
// data packets out of order, and the completion message.
var session = []string{
	"7e1210005a00000000100100013132333463642e3132333463642e250219204100010100323032342d31312d32325f" +
		"31305f30305f30305f00000000000000000000000000011c323032342d31312d32325f31305f30305f30305f6461" +
		"74612e7478740000000c407e",
	"7e1211002200000000100100021c323032342d31312d32325f31305f30305f30305f646174612e747874040000000c657e",
	"30316364323032342d31312d32325f31305f30305f30305f646174612e74787400000000000000000000000000000000" +
		"00000000000000000004000000046f776f72",
	"30316364323032342d31312d32325f31305f30305f30305f646174612e74787400000000000000000000000000000000" +
		"000000000000000000080000000464313233",
	"30316364323032342d31312d32325f31305f30305f30305f646174612e74787400000000000000000000000000000000" +
		"0000000000000000000000000004" + "68656c6c",
	"7e1212002200000000100100041c323032342d31312d32325f31305f30305f30305f646174612e747874040000000c607e",
}

func replay(t *testing.T, addr string) {
	t.Helper()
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
		time.Sleep(15 * time.Millisecond)
	}
	time.Sleep(150 * time.Millisecond)
}

func TestBothAttachmentServersAssembleTheSameFile(t *testing.T) {
	type result struct {
		mu    sync.Mutex
		ident string
		alarm string
		name  string
		data  []byte
	}

	var mine result
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ours := ourattach.New(ourattach.Config{
		OnFile: func(u *ourattach.Upload, f *ourattach.File) {
			mine.mu.Lock()
			defer mine.mu.Unlock()
			mine.ident, mine.alarm = u.Ident, u.AlarmID
			mine.name, mine.data = f.Name, bytes.Clone(f.Data)
		},
	})
	go func() { _ = ours.Serve(l) }()
	defer ours.Close()
	replay(t, l.Addr().String())

	var ref result
	refAddr := freeAddr(t)
	refSrv := refattach.New(
		refattach.WithHostPorts(refAddr),
		refattach.WithNetwork("tcp"),
		refattach.WithFileEventerFunc(func() refattach.FileEventer {
			return &collector{onDone: func(p *refattach.PackageProgress) {
				ref.mu.Lock()
				defer ref.mu.Unlock()
				ref.ident = p.ExtensionFields.TerminalPhoneNo
				for name, pack := range p.Record {
					if len(pack.StreamBody) > 0 {
						ref.name, ref.data = name, bytes.Clone(pack.StreamBody)
					}
				}
			}}
		}),
	)
	go refSrv.Run()
	waitFor(t, refAddr)
	replay(t, refAddr)

	mine.mu.Lock()
	defer mine.mu.Unlock()
	ref.mu.Lock()
	defer ref.mu.Unlock()

	if mine.name != ref.name {
		t.Errorf("file name: ours %q, theirs %q", mine.name, ref.name)
	}
	if !bytes.Equal(mine.data, ref.data) {
		t.Errorf("assembled file differs\n ours %q\ntheirs %q", mine.data, ref.data)
	}
	if string(mine.data) != "helloword123" {
		t.Errorf("neither assembled the capture correctly: %q", mine.data)
	}
	if mine.ident != ref.ident {
		t.Errorf("terminal number: ours %q, theirs %q", mine.ident, ref.ident)
	}
	if mine.alarm != "2024-11-22_10_00_00_" {
		t.Errorf("alarm id: %q", mine.alarm)
	}
}

// collector is their FileEventer, reporting whenever a session reaches a stage that
// means the files are whole.
type collector struct {
	onDone func(*refattach.PackageProgress)
}

func (c *collector) OnEvent(p *refattach.PackageProgress) {
	switch p.ProgressStage {
	case refattach.ProgressStageComplete, refattach.ProgressStageSuccessQuit:
		c.onDone(p)
	}
}
