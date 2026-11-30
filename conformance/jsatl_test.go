// ABOUTME: T/JSATL12 both ways: our extensions through their parser, their attachment messages through ours.
// ABOUTME: This is where an off-by-one costs a clip, because the camera matches its files by these bytes.
package conformance

import (
	"testing"

	ours "github.com/assettrackhq/jt808"
	"github.com/assettrackhq/jt808/jsatl"
	ref "github.com/cuteLittleDevil/go-jt808/protocol/jt808"
	theirs "github.com/cuteLittleDevil/go-jt808/protocol/model"
	"github.com/cuteLittleDevil/go-jt808/shared/consts"
)

func alarm(ext, kind uint8) jsatl.Alarm {
	return jsatl.Alarm{
		Ext: ext, ID: 42, Flag: jsatl.FlagStart, Type: kind, Level: jsatl.LevelSevere,
		Speed: 62, Altitude: 120, Lat: 59329300, Lon: 18068600, Time: clock, Status: 0b11,
		Sign: jsatl.Sign{
			Terminal: [7]byte{'0', '0', '0', '0', '0', '0', '1'},
			Time:     clock, Serial: 7, Count: 2,
		},
	}
}

// checkBase compares the tail every extension shares.
func checkBase(t *testing.T, want jsatl.Alarm, got theirs.T0x0200ExtensionSBBase) {
	t.Helper()
	if got.VehicleSpeed != want.Speed || got.Altitude != want.Altitude {
		t.Errorf("speed and altitude: %d %d", got.VehicleSpeed, got.Altitude)
	}
	if got.Latitude != want.Lat || got.Longitude != want.Lon {
		t.Errorf("position: %d %d", got.Latitude, got.Longitude)
	}
	if got.DateTime != clockText {
		t.Errorf("clock: %q", got.DateTime)
	}
	if got.VehicleStatus.OriginalValue != want.Status {
		t.Errorf("vehicle status: %d", got.VehicleStatus.OriginalValue)
	}
	if got.P9208AlarmSign.TerminalID != "0000001" {
		t.Errorf("terminal id inside the alarm number: %q", got.P9208AlarmSign.TerminalID)
	}
	if got.P9208AlarmSign.Time != clockText {
		t.Errorf("alarm clock: %q", got.P9208AlarmSign.Time)
	}
	if got.P9208AlarmSign.SerialNumber != want.Sign.Serial ||
		got.P9208AlarmSign.AttachNumber != want.Sign.Count {
		t.Errorf("serial and attachment count: %+v", got.P9208AlarmSign)
	}
}

func TestTheAdasExtensionReadsTheSameInBoth(t *testing.T) {
	want := alarm(jsatl.ExtADAS, jsatl.ADASForwardCollision)
	want.FrontSpeed, want.Headway, want.Deviation = 40, 8, jsatl.DeviationLeft
	want.SignType, want.SignData = 1, 90

	var got theirs.T0x0200AdditionExtension0x64
	if _, ok := got.Parse(jsatl.ExtADAS, want.AppendData(nil)); !ok {
		t.Fatal("their parser refused an ADAS alarm we built")
	}
	if got.AlarmID != want.ID || got.FlagStatus != want.Flag {
		t.Errorf("id and flag: %d %d", got.AlarmID, got.FlagStatus)
	}
	if got.AlarmEventType != want.Type || got.AlarmLevel != want.Level {
		t.Errorf("type and level: %d %d", got.AlarmEventType, got.AlarmLevel)
	}
	if got.PreVehicleSpeed != want.FrontSpeed || got.PreVehicleOrPedestrianDistance != want.Headway {
		t.Errorf("front vehicle: %d %d", got.PreVehicleSpeed, got.PreVehicleOrPedestrianDistance)
	}
	if got.DeviationType != want.Deviation {
		t.Errorf("deviation: %d", got.DeviationType)
	}
	if got.RoadSignRecognitionType != want.SignType || got.RoadSignRecognitionData != want.SignData {
		t.Errorf("road sign: %d %d", got.RoadSignRecognitionType, got.RoadSignRecognitionData)
	}
	checkBase(t, want, got.T0x0200ExtensionSBBase)
}

func TestTheDriverExtensionReadsTheSameInBoth(t *testing.T) {
	want := alarm(jsatl.ExtDMS, jsatl.DMSFatigue)
	want.Fatigue = 7

	var got theirs.T0x0200AdditionExtension0x65
	if _, ok := got.Parse(jsatl.ExtDMS, want.AppendData(nil)); !ok {
		t.Fatal("their parser refused a driver-monitoring alarm we built")
	}
	if got.AlarmEventType != want.Type || got.AlarmLevel != want.Level || got.FatigueLevel != 7 {
		t.Errorf("type, level, fatigue: %d %d %d", got.AlarmEventType, got.AlarmLevel, got.FatigueLevel)
	}
	checkBase(t, want, got.T0x0200ExtensionSBBase)
}

func TestTheBlindSpotExtensionReadsTheSameInBoth(t *testing.T) {
	want := alarm(jsatl.ExtBSD, jsatl.BSDRearLeft)
	want.Level = 0 // the standard gives this one no level

	var got theirs.T0x0200AdditionExtension0x67
	if _, ok := got.Parse(jsatl.ExtBSD, want.AppendData(nil)); !ok {
		t.Fatal("their parser refused a blind-spot alarm we built")
	}
	if got.AlarmEventType != want.Type {
		t.Errorf("approach: %d", got.AlarmEventType)
	}
	checkBase(t, want, got.T0x0200ExtensionSBBase)
}

func TestTheHarshDrivingExtensionReadsTheSameInBoth(t *testing.T) {
	want := alarm(jsatl.ExtHarsh, jsatl.HarshBrake)
	want.Level, want.Seconds, want.Threshold, want.Threshold2 = 0, 3, 45, 1800

	data := want.AppendData(nil)
	if len(data) != 47 {
		t.Fatalf("the standard fixes this at 47 bytes, we wrote %d", len(data))
	}

	// Their parser slices the shared tail as content[12:48] of a 47-byte extension —
	// one past the end. The standard puts it at 12:47 and that extra byte is never
	// read, so no field comes out wrong; but when the slice has no spare capacity,
	// which is what a 0x70 at the end of a report looks like, it panics. Ours reads
	// 12:47. The check is here so the difference is on the record, not a surprise.
	exact := data[:47:47]
	panicked := func() (p bool) {
		defer func() { p = recover() != nil }()
		var got theirs.T0x0200AdditionExtension0x70
		_, _ = got.Parse(jsatl.ExtHarsh, exact)
		return
	}()
	if !panicked {
		t.Log("their 0x70 parser no longer overruns the extension")
	}
	var mineExact jsatl.Alarm
	if !mineExact.Decode(jsatl.ExtHarsh, exact) {
		t.Fatal("we refused the extension their parser overruns")
	}

	// Given the spare byte their parser assumes, every field has to agree.
	var got theirs.T0x0200AdditionExtension0x70
	if _, ok := got.Parse(jsatl.ExtHarsh, append(data, 0x00)[:47]); !ok {
		t.Fatal("their parser refused a harsh-driving alarm we built")
	}
	if got.AlarmEventType != want.Type {
		t.Errorf("type: %d", got.AlarmEventType)
	}
	if got.AlarmTimeThreshold != want.Seconds || got.AlarmThreshold1 != want.Threshold ||
		got.AlarmThreshold2 != want.Threshold2 {
		t.Errorf("thresholds: %d %d %d",
			got.AlarmTimeThreshold, got.AlarmThreshold1, got.AlarmThreshold2)
	}

	var mine jsatl.Alarm
	if !mine.Decode(jsatl.ExtHarsh, data) || mine != want {
		t.Fatalf("our own round trip: %+v", mine)
	}
}

func TestAnAlarmInsideAWholeReportReadsTheSameInBoth(t *testing.T) {
	// The path that matters: the extension as an addition of a 0x0200, parsed by their
	// stack the way it parses a message off a real camera.
	a := alarm(jsatl.ExtDMS, jsatl.DMSFatigue)
	a.Fatigue = 7
	l := ours.Location{
		Status: 0b11, Lat: 59329300, Lon: 18068600, Altitude: 120, Speed: 624, Time: clock,
		Additions: []ours.Addition{{ID: jsatl.ExtDMS, Data: a.AppendData(nil)}},
	}

	var got theirs.T0x0200
	got.T0x0200AdditionDetails.CustomAdditionContentFunc = func(id uint8, content []byte) (theirs.AdditionContent, bool) {
		if id != jsatl.ExtDMS {
			return theirs.AdditionContent{}, false
		}
		return (&theirs.T0x0200AdditionExtension0x65{}).Parse(id, content)
	}
	if err := got.Parse(&ref.JTMessage{Body: l.AppendBody(nil)}); err != nil {
		t.Fatalf("their parser refused the report: %v", err)
	}

	add, ok := got.Additions[consts.JT808LocationAdditionType(jsatl.ExtDMS)]
	if !ok {
		t.Fatal("their parser lost the alarm extension")
	}
	ext, ok := add.Content.CustomValue.(*theirs.T0x0200AdditionExtension0x65)
	if !ok {
		t.Fatalf("their parser read the extension as %T", add.Content.CustomValue)
	}
	if ext.AlarmEventType != jsatl.DMSFatigue || ext.FatigueLevel != 7 {
		t.Fatalf("alarm: %+v", ext)
	}
	if ext.P9208AlarmSign.TerminalID != "0000001" || ext.P9208AlarmSign.AttachNumber != 2 {
		t.Fatalf("alarm number: %+v", ext.P9208AlarmSign)
	}
}

func TestTheAttachmentRequestEncodesIdentically(t *testing.T) {
	mine := jsatl.Request{
		Host: "10.0.0.1", TCPPort: 8809,
		Sign: jsatl.Sign{
			Terminal: [7]byte{'0', '0', '0', '0', '0', '0', '1'}, Time: clock, Serial: 7, Count: 2,
		},
		AlarmID: "0000001-20260919203015-07",
	}.AppendBody(nil)

	ref := (&theirs.P0x9208{
		ServerIPLen: 8, ServerAddr: "10.0.0.1", TcpPort: 8809,
		P9208AlarmSign: theirs.P9208AlarmSign{
			TerminalID: "0000001", Time: clockText, SerialNumber: 7, AttachNumber: 2,
			ActiveSafetyType: consts.ActiveSafetyJS,
		},
		AlarmID: "0000001-20260919203015-07",
		Reserve: make([]byte, 16),
	}).Encode()

	same(t, "0x9208 attachment request", mine, ref)
}

func TestTheUploadMessagesEncodeIdentically(t *testing.T) {
	sign := jsatl.Sign{
		Terminal: [7]byte{'1', '2', '3', '4', 'c', 'd', '.'}, Time: clock, Serial: 1, Count: 1,
	}
	same(t, "0x1210 file list",
		jsatl.FileList{
			Terminal: "1234cd.", Sign: sign, AlarmID: "2024-11-22_10_00_00_",
			Files: []jsatl.FileEntry{{Name: "clip.mp4", Size: 12}},
		}.AppendBody(nil),
		(&theirs.T0x1210{
			TerminalID: "1234cd.",
			P9208AlarmSign: theirs.P9208AlarmSign{
				TerminalID: "1234cd.", Time: clockText, SerialNumber: 1, AttachNumber: 1,
				ActiveSafetyType: consts.ActiveSafetyJS,
			},
			AlarmID: "2024-11-22_10_00_00_", InfoType: 0, AttachCount: 1,
			T0x1210AlarmItemList: []theirs.T0x1210AlarmItem{{
				FileNameLen: 8, FileName: "clip.mp4", FileSize: 12,
			}},
		}).Encode())

	same(t, "0x1211 file info",
		jsatl.FileInfo{Name: "clip.mp4", Type: jsatl.FileVideo, Size: 4096}.AppendBody(nil),
		(&theirs.T0x1211{FileNameLen: 8, FileName: "clip.mp4", FileType: 2, FileSize: 4096}).Encode())

	same(t, "0x9212 file done reply",
		jsatl.FileReply{
			Name: "clip.mp4", Type: jsatl.FileVideo, Result: 1,
			Missing: []jsatl.Segment{{Offset: 0, Length: 64}},
		}.AppendBody(nil),
		(&theirs.P0x9212{
			FileNameLen: 8, FileName: "clip.mp4", FileType: 2, UploadResult: 1,
			RetransmitPacketNumber:      1,
			P0x9212RetransmitPacketList: []theirs.P0x9212RetransmitPacket{{DataOffset: 0, DataLength: 64}},
		}).Encode())
}

func TestARealFileListReadsTheSameInBoth(t *testing.T) {
	m := decodeRef(t, "7e1210005a00000000100100013132333463642e3132333463642e250219204100"+
		"010100323032342d31312d32325f31305f30305f30305f00000000000000000000000000011c"+
		"323032342d31312d32325f31305f30305f30305f646174612e7478740000000c407e")

	var mine jsatl.FileList
	if err := mine.Decode(m.Body); err != nil {
		t.Fatalf("we refused a real 0x1210: %v", err)
	}
	var ref theirs.T0x1210
	ref.P9208AlarmSign.ActiveSafetyType = consts.ActiveSafetyJS
	if err := ref.Parse(m); err != nil {
		t.Fatalf("their parser refused it: %v", err)
	}

	if mine.Terminal != ref.TerminalID || mine.AlarmID != ref.AlarmID {
		t.Errorf("terminal and alarm: ours %q %q, theirs %q %q",
			mine.Terminal, mine.AlarmID, ref.TerminalID, ref.AlarmID)
	}
	if mine.Sign.Serial != ref.P9208AlarmSign.SerialNumber ||
		mine.Sign.Count != ref.P9208AlarmSign.AttachNumber {
		t.Errorf("alarm number: ours %+v, theirs %+v", mine.Sign, ref.P9208AlarmSign)
	}
	if got := mine.Sign.Time.In(nil); got.IsZero() {
		t.Error("we read no clock out of the alarm number")
	}
	if len(mine.Files) != len(ref.T0x1210AlarmItemList) {
		t.Fatalf("files: ours %d, theirs %d", len(mine.Files), len(ref.T0x1210AlarmItemList))
	}
	if mine.Files[0].Name != ref.T0x1210AlarmItemList[0].FileName ||
		mine.Files[0].Size != ref.T0x1210AlarmItemList[0].FileSize {
		t.Errorf("file: ours %+v, theirs %+v", mine.Files[0], ref.T0x1210AlarmItemList[0])
	}
}

func decodeRef(t *testing.T, hexFrame string) *ref.JTMessage {
	t.Helper()
	raw := make([]byte, len(hexFrame)/2)
	for i := range raw {
		raw[i] = hexValue(hexFrame[2*i])<<4 | hexValue(hexFrame[2*i+1])
	}
	m := ref.NewJTMessage()
	if err := m.Decode(raw); err != nil {
		t.Fatalf("their decoder refused the capture: %v", err)
	}
	return m
}

func hexValue(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	}
	return 0
}
