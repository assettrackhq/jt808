// ABOUTME: Both servers driven by the other's terminal over a real socket, which is the check that counts.
// ABOUTME: Byte comparisons can agree on a shape neither device accepts; a session that completes cannot.
package conformance

import (
	"net"
	"sync"
	"testing"
	"time"

	ours "github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/jsatl"
	ourserver "github.com/assettrackhq/jt808/server"
	ourterminal "github.com/assettrackhq/jt808/terminal"
	refproto "github.com/cuteLittleDevil/go-jt808/protocol/jt808"
	refmodel "github.com/cuteLittleDevil/go-jt808/protocol/model"
	refservice "github.com/cuteLittleDevil/go-jt808/service"
	"github.com/cuteLittleDevil/go-jt808/shared/consts"
	refterminal "github.com/cuteLittleDevil/go-jt808/terminal"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

func waitFor(t *testing.T, addr string) {
	t.Helper()
	for range 100 {
		if c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("nothing came up on %s", addr)
}

// TestTheirTerminalTalksToOurServer is the direction that matters most: their terminal
// is the code that has been run against real cameras, so what it sends is what a camera
// sends.
func TestTheirTerminalTalksToOurServer(t *testing.T) {
	var (
		mu       sync.Mutex
		seen     []ours.MsgID
		reported ours.Location
		alarmNo  string
	)

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := ourserver.New(ourserver.Config{
		Register: func(*ourserver.Session, *ours.Register) (string, uint8) {
			return "letmein", ours.RegisterOK
		},
		OnMessage: func(_ *ourserver.Session, m *ours.Message) {
			mu.Lock()
			defer mu.Unlock()
			seen = append(seen, m.Header.ID)
			if m.Header.ID != ours.MsgLocation {
				return
			}
			if err := reported.Decode(m.Body); err != nil {
				t.Errorf("we could not read their location report: %v", err)
				return
			}
			if data, ok := reported.Addition(jsatl.ExtDMS); ok {
				var a jsatl.Alarm
				if a.Decode(jsatl.ExtDMS, data) {
					alarmNo = a.Sign.No()
				}
			}
		},
	})
	go func() { _ = srv.Serve(l) }()
	defer srv.Close()

	conn, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	device := refterminal.New(refterminal.WithHeader(consts.JT808Protocol2019, ident))
	write := func(data []byte) {
		if _, err := conn.Write(data); err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Millisecond)
	}

	write(device.CreateDefaultCommandData(consts.T0100Register))
	// Their terminal only accepts a registration answer it can parse, which is the
	// point of reading what comes back rather than throwing it away.
	buf := make([]byte, 512)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("their terminal got no answer to its registration: %v", err)
	}
	reply := refproto.NewJTMessage()
	if err := reply.Decode(buf[:n]); err != nil {
		t.Fatalf("their decoder refused our registration answer: %v", err)
	}
	if reply.Header.ID != uint16(ours.MsgRegisterReply) {
		t.Fatalf("we answered a registration with 0x%04x", reply.Header.ID)
	}
	var got refmodel.P0x8100
	if err := got.Parse(reply); err != nil {
		t.Fatalf("their parser refused our 0x8100: %v", err)
	}
	if got.Result != 0 || got.AuthCode != "letmein" {
		t.Fatalf("registration answer: %+v", got)
	}
	_ = conn.SetReadDeadline(time.Time{})

	write(device.CreateDefaultCommandData(consts.T0102RegisterAuth))
	write(device.CreateDefaultCommandData(consts.T0002HeartBeat))

	a := alarm(jsatl.ExtDMS, jsatl.DMSFatigue)
	a.Fatigue = 7
	report := ours.Location{
		Status: 0b11, Lat: 59329300, Lon: 18068600, Altitude: 120, Speed: 624, Time: clock,
		Additions: []ours.Addition{{ID: jsatl.ExtDMS, Data: a.AppendData(nil)}},
	}
	write(device.CreateCommandData(consts.T0200LocationReport, report.AppendBody(nil)))

	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 4 {
		t.Fatalf("messages we read: %v", seen)
	}
	if reported.Lat != 59329300 || reported.Speed != 624 || reported.Time != clock {
		t.Fatalf("their report came out as %+v", reported)
	}
	if alarmNo != "0000001-20260919203015-07" {
		t.Fatalf("alarm number out of their frame: %q", alarmNo)
	}
	if s := srv.Session(ident); s == nil || s.Version() != ours.V2019 {
		t.Fatalf("session: %+v", s)
	}
}

// TestOurTerminalTalksToTheirServer is the other direction: their service has to accept
// everything we put on the wire, including a command it answers with a message of its own.
func TestOurTerminalTalksToTheirServer(t *testing.T) {
	// Their server reads the next frame into the same buffer its writer goroutine is
	// still encoding the previous reply from — connection.go:119 against jt808.go:208.
	// The test passes; the detector is reporting their defect, not ours.
	if raceEnabled {
		t.Skip("go-jt808 races inside its own connection, see the comment above")
	}
	var (
		mu    sync.Mutex
		seen  []consts.JT808CommandType
		alarm refmodel.T0x0200AdditionExtension0x65
	)

	addr := freeAddr(t)
	jt := refservice.New(
		refservice.WithHostPorts(addr),
		refservice.WithNetwork("tcp"),
		refservice.WithCustomHandleFunc(func() map[consts.JT808CommandType]refservice.Handler {
			return map[consts.JT808CommandType]refservice.Handler{
				consts.T0200LocationReport: &watcher{
					onRead: func(m *refservice.Message) {
						var loc refmodel.T0x0200
						loc.T0x0200AdditionDetails.CustomAdditionContentFunc = func(id uint8, c []byte) (refmodel.AdditionContent, bool) {
							if id != jsatl.ExtDMS {
								return refmodel.AdditionContent{}, false
							}
							return (&refmodel.T0x0200AdditionExtension0x65{}).Parse(id, c)
						}
						if err := loc.Parse(m.JTMessage); err != nil {
							t.Errorf("their parser refused our report: %v", err)
							return
						}
						mu.Lock()
						defer mu.Unlock()
						seen = append(seen, consts.T0200LocationReport)
						add := loc.Additions[consts.JT808LocationAdditionType(jsatl.ExtDMS)]
						if ext, ok := add.Content.CustomValue.(*refmodel.T0x0200AdditionExtension0x65); ok {
							alarm = *ext
						}
					},
					model: &refmodel.T0x0200{},
				},
			}
		}),
	)
	go jt.Run()
	waitFor(t, addr)

	dev, err := ourterminal.Dial(addr, ident, ours.V2019)
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()

	// Their service answers a registration with a 0x8100 of its own, so this also
	// checks that we read theirs.
	code, err := dev.Register(ours.Register{
		Manufacturer: "BSJ", Model: "JC400", TerminalID: ident, PlateColour: 1,
	}, 3*time.Second)
	if err != nil {
		t.Fatalf("their server refused our registration: %v", err)
	}
	if code == "" {
		t.Fatal("their server gave us no authentication code")
	}
	if err := dev.Auth(code); err != nil {
		t.Fatal(err)
	}

	a := alarm0x65()
	report := ours.Location{
		Status: 0b11, Lat: 59329300, Lon: 18068600, Altitude: 120, Speed: 624, Time: clock,
		Additions: []ours.Addition{{ID: jsatl.ExtDMS, Data: a.AppendData(nil)}},
	}
	if _, err := dev.Send(ours.MsgLocation, report.AppendBody(nil)); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := len(seen) > 0
		mu.Unlock()
		if done {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("their server never read our location report")
	}
	if alarm.AlarmEventType != jsatl.DMSFatigue || alarm.FatigueLevel != 7 {
		t.Fatalf("their reading of our alarm: %+v", alarm)
	}
	if alarm.P9208AlarmSign.TerminalID != "0000001" || alarm.P9208AlarmSign.AttachNumber != 2 {
		t.Fatalf("their reading of our alarm number: %+v", alarm.P9208AlarmSign)
	}
}

func alarm0x65() jsatl.Alarm {
	a := alarm(jsatl.ExtDMS, jsatl.DMSFatigue)
	a.Fatigue = 7
	return a
}

// watcher is their Handler interface with the one method we care about.
type watcher struct {
	model  *refmodel.T0x0200
	onRead func(*refservice.Message)
}

func (w *watcher) Parse(jtMsg *refproto.JTMessage) error { return w.model.Parse(jtMsg) }
func (w *watcher) OnReadExecutionEvent(m *refservice.Message) {
	if w.onRead != nil {
		w.onRead(m)
	}
}
func (w *watcher) OnWriteExecutionEvent(refservice.Message) {}
func (w *watcher) ReplyBody(jtMsg *refproto.JTMessage) ([]byte, error) {
	return w.model.ReplyBody(jtMsg)
}
func (w *watcher) ReplyProtocol() consts.JT808CommandType { return w.model.ReplyProtocol() }
func (w *watcher) Protocol() consts.JT808CommandType      { return w.model.Protocol() }
func (w *watcher) HasReply() bool                         { return w.model.HasReply() }
func (w *watcher) Encode() []byte                         { return w.model.Encode() }
func (w *watcher) String() string                         { return w.model.String() }
